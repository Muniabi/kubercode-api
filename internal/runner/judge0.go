package runner

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Judge0Client struct {
	BaseURL    string
	AuthToken  string
	HTTPClient *http.Client
}

func NewJudge0Client(baseURL, authToken string) *Judge0Client {
	return &Judge0Client{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		AuthToken: authToken,
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Judge0Client) Enabled() bool {
	return c != nil && c.BaseURL != ""
}

type judge0Submission struct {
	SourceCode     string `json:"source_code"`
	LanguageID     int    `json:"language_id"`
	Stdin          string `json:"stdin,omitempty"`
	CPUTimeLimit   float64 `json:"cpu_time_limit,omitempty"`
	WallTimeLimit  float64 `json:"wall_time_limit,omitempty"`
	MemoryLimit    int    `json:"memory_limit,omitempty"`
}

type judge0Response struct {
	Stdout        string `json:"stdout"`
	Stderr        string `json:"stderr"`
	CompileOutput string `json:"compile_output"`
	Message       string `json:"message"`
	Status        struct {
		ID          int    `json:"id"`
		Description string `json:"description"`
	} `json:"status"`
	Time   string `json:"time"`
	Memory int    `json:"memory"`
	Token  string `json:"token"`
}

// ExecuteHarness submits a pre-built harness source that prints JSON results on stdout.
func (c *Judge0Client) ExecuteHarness(ctx context.Context, language, source string) (Result, error) {
	langID, ok := LanguageID(language)
	if !ok {
		return Result{}, fmt.Errorf("unsupported language for Judge0: %s", language)
	}

	body := judge0Submission{
		SourceCode:    source,
		LanguageID:    langID,
		CPUTimeLimit:  3,
		WallTimeLimit: 8,
		MemoryLimit:   256000,
	}
	raw, _ := json.Marshal(body)

	endpoint := c.BaseURL + "/submissions?base64_encoded=false&wait=true"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.AuthToken != "" {
		req.Header.Set("X-Auth-Token", c.AuthToken)
	}

	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer res.Body.Close()
	payload, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return Result{}, fmt.Errorf("judge0 status %d: %s", res.StatusCode, string(payload))
	}

	var out judge0Response
	if err := json.Unmarshal(payload, &out); err != nil {
		// sometimes wait returns token-only then need poll — try parse token
		var tok struct {
			Token string `json:"token"`
		}
		if json.Unmarshal(payload, &tok) == nil && tok.Token != "" {
			out, err = c.poll(ctx, tok.Token)
			if err != nil {
				return Result{}, err
			}
		} else {
			return Result{}, fmt.Errorf("judge0 decode: %w", err)
		}
	}

	return mapJudge0Result(out), nil
}

func (c *Judge0Client) poll(ctx context.Context, token string) (judge0Response, error) {
	u := c.BaseURL + "/submissions/" + url.PathEscape(token) + "?base64_encoded=false"
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return judge0Response{}, err
		}
		if c.AuthToken != "" {
			req.Header.Set("X-Auth-Token", c.AuthToken)
		}
		res, err := c.HTTPClient.Do(req)
		if err != nil {
			return judge0Response{}, err
		}
		payload, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		var out judge0Response
		if err := json.Unmarshal(payload, &out); err != nil {
			return judge0Response{}, err
		}
		// 1 In Queue, 2 Processing
		if out.Status.ID != 1 && out.Status.ID != 2 {
			return out, nil
		}
		select {
		case <-ctx.Done():
			return judge0Response{}, ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
	}
	return judge0Response{}, fmt.Errorf("judge0 poll timeout")
}

func mapJudge0Result(out judge0Response) Result {
	stdout := decodeMaybeBase64(out.Stdout)
	stderr := decodeMaybeBase64(out.Stderr)
	compile := decodeMaybeBase64(out.CompileOutput)

	// Expected harness stdout is JSON: {allPassed,tests,runError}
	var parsed struct {
		AllPassed bool `json:"allPassed"`
		Tests     []struct {
			ID        string `json:"id"`
			Label     string `json:"label"`
			Passed    bool   `json:"passed"`
			Hint      string `json:"hint"`
			Technical string `json:"technical"`
			Kind      string `json:"kind"`
		} `json:"tests"`
		RunError *struct {
			Hint      string `json:"hint"`
			Technical string `json:"technical"`
			Kind      string `json:"kind"`
		} `json:"runError"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &parsed); err == nil && (len(parsed.Tests) > 0 || parsed.RunError != nil || parsed.AllPassed) {
		res := Result{AllPassed: parsed.AllPassed, Tests: make([]TestResult, 0, len(parsed.Tests))}
		for _, t := range parsed.Tests {
			res.Tests = append(res.Tests, TestResult{
				ID: t.ID, Label: t.Label, Passed: t.Passed,
				Hint: t.Hint, Technical: t.Technical, Kind: t.Kind,
			})
		}
		if parsed.RunError != nil {
			res.RunError = &RunError{
				Hint: parsed.RunError.Hint, Technical: parsed.RunError.Technical, Kind: parsed.RunError.Kind,
			}
		}
		return res
	}

	// Non-JSON / compile / runtime failure
	tech := strings.TrimSpace(compile + "\n" + stderr + "\n" + out.Message + "\n" + stdout)
	tech = strings.TrimSpace(tech)
	kind := "runtime"
	hint := "Во время выполнения произошла ошибка. Открой подробности ниже."
	switch out.Status.ID {
	case 6: // Compilation Error
		kind = "syntax_error"
		hint = "В коде есть ошибка компиляции — проверь синтаксис."
	case 5: // Time Limit
		kind = "timeout"
		hint = "Программа слишком долго работает. Часто так бывает из‑за бесконечного цикла."
	case 4: // Wrong Answer — treat as assertion if harness failed to print
		kind = "assertion_failed"
		hint = "Проверка не прошла: результат отличается от ожидаемого."
	}
	if tech == "" {
		tech = out.Status.Description
	}
	return fatal(kind, hint, tech)
}

func decodeMaybeBase64(s string) string {
	if s == "" {
		return ""
	}
	// Judge0 sometimes still base64-encodes
	if decoded, err := base64.StdEncoding.DecodeString(s); err == nil {
		// heuristic: printable
		str := string(decoded)
		if strings.Contains(str, "{") || strings.Contains(str, "error") || len(str) > 0 {
			// only accept if original looked like base64
			if len(s)%4 == 0 && !strings.Contains(s, "{") {
				return str
			}
		}
	}
	return s
}

// BuildJSHarness returns Node source that evaluates user code + tests and prints JSON.
func BuildJSHarness(code string, tests []TestCase) string {
	payload, _ := json.Marshal(map[string]any{"code": code, "tests": tests})
	// embed as JSON string literal
	return fmt.Sprintf(`
const payload = %s;
const results = [];
let allPassed = true;
let runError = null;
function classify(msg) {
  const m = String(msg || '').toLowerCase();
  if (m.includes('syntax') || m.includes('unexpected token')) return 'syntax_error';
  if (m.includes('is not defined') || m.includes('referenceerror')) return 'reference_error';
  if (m.includes('typeerror')) return 'type_error';
  if (m.includes('timeout')) return 'timeout';
  return 'assertion_failed';
}
function hintFor(kind, msg) {
  switch (kind) {
    case 'syntax_error': return 'В коде есть синтаксическая ошибка — проверь скобки, кавычки и точки с запятой.';
    case 'reference_error': return 'Используется имя, которого нет. Проверь, что функция объявлена и называется так же, как в задании.';
    case 'type_error': return 'Код обратился к значению, которого нет. Возможно, функция ничего не вернула.';
    case 'timeout': return 'Программа слишком долго работает. Часто так бывает из‑за бесконечного цикла.';
    default: return String(msg || '').includes('Ожидалось')
      ? 'Проверка не прошла: результат отличается от ожидаемого.'
      : 'Проверка не прошла. Посмотри подробности ниже.';
  }
}
try {
  if (!payload.tests || payload.tests.length === 0) {
    new Function(payload.code)();
  } else {
    for (const t of payload.tests) {
      try {
        new Function('"use strict";\\n' + payload.code + '\\n' + t.code)();
        results.push({ id: t.id, label: t.label, passed: true });
      } catch (e) {
        allPassed = false;
        const technical = e && e.message ? e.message : String(e);
        const kind = classify(technical);
        results.push({ id: t.id, label: t.label, passed: false, hint: hintFor(kind, technical), technical, kind });
      }
    }
  }
} catch (e) {
  allPassed = false;
  const technical = e && e.message ? e.message : String(e);
  const kind = classify(technical);
  runError = { hint: hintFor(kind, technical), technical, kind };
  for (const t of payload.tests || []) {
    results.push({ id: t.id, label: t.label, passed: false, hint: hintFor(kind, technical), technical, kind });
  }
}
process.stdout.write(JSON.stringify({ allPassed, tests: results, runError }));
`, string(payload))
}

// BuildGoHarnessFilePair returns solution.go content and harness_test.go content conceptually as one multi-file —
// Judge0 single-file Go: embed tests via init printing. For Judge0 we send package main with Test-like main.
func BuildGoSingleFile(code string, tests []TestCase) string {
	var b strings.Builder
	src := ensureGoPackage(code)
	// strip package line and reuse functions
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "package ") {
		if i := strings.Index(src, "\n"); i >= 0 {
			src = src[i+1:]
		}
	}
	b.WriteString("package main\n\nimport (\n\t\"encoding/json\"\n\t\"fmt\"\n\t\"os\"\n)\n\n")
	b.WriteString(src)
	b.WriteString("\n\ntype testOut struct {\n\tID string `json:\"id\"`\n\tLabel string `json:\"label\"`\n\tPassed bool `json:\"passed\"`\n\tHint string `json:\"hint,omitempty\"`\n\tTechnical string `json:\"technical,omitempty\"`\n\tKind string `json:\"kind,omitempty\"`\n}\n")
	b.WriteString("func main() {\n\tresults := []testOut{}\n\tallPassed := true\n")
	for _, t := range tests {
		b.WriteString("\tfunc() {\n\t\tdefer func() {\n\t\t\tif r := recover(); r != nil {\n\t\t\t\tallPassed = false\n")
		b.WriteString(fmt.Sprintf("\t\t\t\tresults = append(results, testOut{ID: %s, Label: %s, Passed: false, Hint: \"Проверка не прошла: результат отличается от ожидаемого.\", Technical: fmt.Sprint(r), Kind: \"assertion_failed\"})\n", strconv.Quote(t.ID), strconv.Quote(t.Label)))
		b.WriteString("\t\t\t}\n\t\t}()\n")
		b.WriteString("\t\t" + strings.ReplaceAll(t.Code, "\n", "\n\t\t") + "\n")
		b.WriteString(fmt.Sprintf("\t\tresults = append(results, testOut{ID: %s, Label: %s, Passed: true})\n", strconv.Quote(t.ID), strconv.Quote(t.Label)))
		b.WriteString("\t}()\n")
	}
	b.WriteString("\tenc := json.NewEncoder(os.Stdout)\n\t_ = enc.Encode(map[string]any{\"allPassed\": allPassed, \"tests\": results, \"runError\": nil})\n}\n")
	return b.String()
}
