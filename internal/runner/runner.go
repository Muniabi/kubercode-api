package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TestCase struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Code  string `json:"code"`
}

type TestResult struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Passed    bool   `json:"passed"`
	Hint      string `json:"hint,omitempty"`
	Technical string `json:"technical,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Output    string `json:"output,omitempty"`
}

type RunError struct {
	Hint      string `json:"hint"`
	Technical string `json:"technical,omitempty"`
	Kind      string `json:"kind,omitempty"`
}

type Result struct {
	AllPassed  bool         `json:"allPassed"`
	DurationMs int64        `json:"durationMs"`
	Tests      []TestResult `json:"tests"`
	RunError   *RunError    `json:"runError,omitempty"`
}

type job struct {
	language string
	code     string
	tests    []TestCase
	result   chan Result
}

type Pool struct {
	jobs chan job
	wg   sync.WaitGroup
}

func NewPool(workers int) *Pool {
	if workers < 1 {
		workers = 2
	}
	p := &Pool{jobs: make(chan job, 64)}
	for i := 0; i < workers; i++ {
		p.wg.Add(1)
		go p.worker()
	}
	return p
}

func (p *Pool) worker() {
	defer p.wg.Done()
	for j := range p.jobs {
		j.result <- execute(j.language, j.code, j.tests)
	}
}

func (p *Pool) Submit(ctx context.Context, language, code string, tests []TestCase) Result {
	ch := make(chan Result, 1)
	select {
	case p.jobs <- job{language: language, code: code, tests: tests, result: ch}:
	case <-ctx.Done():
		return Result{
			AllPassed: false,
			RunError: &RunError{
				Hint:      "Сервер сейчас перегружен. Попробуй ещё раз через несколько секунд.",
				Technical: "queue full or cancelled",
				Kind:      "queue",
			},
		}
	}

	select {
	case res := <-ch:
		return res
	case <-ctx.Done():
		return Result{
			AllPassed: false,
			RunError: &RunError{
				Hint:      "Проверка заняла слишком много времени. Упрости решение и попробуй снова.",
				Technical: "client wait timeout",
				Kind:      "timeout",
			},
		}
	}
}

func execute(language, code string, tests []TestCase) Result {
	start := time.Now()
	lang := strings.ToLower(language)
	if lang == "" || lang == "typescript" {
		lang = "javascript"
	}

	var res Result
	switch lang {
	case "javascript":
		res = runJavaScript(code, tests)
	case "go":
		res = runGo(code, tests)
	default:
		res = Result{
			AllPassed: false,
			RunError: &RunError{
				Hint:      "Этот язык пока нельзя проверить на сервере.",
				Technical: "unsupported language: " + language,
				Kind:      "runtime",
			},
		}
	}
	res.DurationMs = time.Since(start).Milliseconds()
	return res
}

func runJavaScript(code string, tests []TestCase) Result {
	dir, err := os.MkdirTemp("", "kc-js-*")
	if err != nil {
		return fatal("runtime", "Не удалось подготовить среду выполнения.", err.Error())
	}
	defer os.RemoveAll(dir)

	payload := map[string]any{"code": code, "tests": tests}
	raw, _ := json.Marshal(payload)
	_ = os.WriteFile(filepath.Join(dir, "payload.json"), raw, 0o600)

	script := `
const fs = require('fs');
const path = require('path');
const payload = JSON.parse(fs.readFileSync(path.join(__dirname, 'payload.json'), 'utf8'));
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
  const text = String(msg || '');
  switch (kind) {
    case 'syntax_error':
      return 'В коде есть синтаксическая ошибка — проверь скобки, кавычки и точки с запятой.';
    case 'reference_error':
      return 'Используется имя, которого нет. Проверь, что функция объявлена и называется так же, как в задании.';
    case 'type_error':
      return 'Код обратился к значению, которого нет. Возможно, функция ничего не вернула.';
    case 'timeout':
      return 'Программа слишком долго работает. Часто так бывает из‑за бесконечного цикла.';
    default:
      if (/ожидалось|получил/i.test(text)) return text;
      return text
        ? 'Проверка не прошла: ' + text
        : 'Проверка не прошла. Посмотри подробности ниже.';
  }
}

try {
  if (!payload.tests || payload.tests.length === 0) {
    new Function(payload.code)();
  } else {
    for (const t of payload.tests) {
      const logs = [];
      const originalLog = console.log;
      console.log = (...args) => {
        logs.push(args.map((a) => (typeof a === 'object' ? JSON.stringify(a) : String(a))).join(' '));
        originalLog(...args);
      };
      try {
        new Function('"use strict";\n' + payload.code + '\n' + t.code)();
        results.push({ id: t.id, label: t.label, passed: true, output: logs.join('\n') });
      } catch (e) {
        allPassed = false;
        const technical = e && e.message ? e.message : String(e);
        const kind = classify(technical);
        results.push({
          id: t.id, label: t.label, passed: false,
          hint: hintFor(kind, technical), technical, kind,
          output: logs.join('\n'),
        });
      } finally {
        console.log = originalLog;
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
`
	scriptPath := filepath.Join(dir, "run.js")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return fatal("runtime", "Не удалось подготовить среду выполнения.", err.Error())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", scriptPath)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return fatal("timeout", "Программа слишком долго работает. Часто так бывает из‑за бесконечного цикла — проверь условие выхода.", "Execution timed out after 3000ms")
	}
	if err != nil && stdout.Len() == 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fatal("runtime", "Во время выполнения произошла ошибка.", msg)
	}

	var parsed struct {
		AllPassed bool `json:"allPassed"`
		Tests     []struct {
			ID        string `json:"id"`
			Label     string `json:"label"`
			Passed    bool   `json:"passed"`
			Hint      string `json:"hint"`
			Technical string `json:"technical"`
			Kind      string `json:"kind"`
			Output    string `json:"output"`
		} `json:"tests"`
		RunError *struct {
			Hint      string `json:"hint"`
			Technical string `json:"technical"`
			Kind      string `json:"kind"`
		} `json:"runError"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return fatal("runtime", "Не удалось разобрать результат проверки.", err.Error())
	}

	out := Result{AllPassed: parsed.AllPassed, Tests: make([]TestResult, 0, len(parsed.Tests))}
	for _, t := range parsed.Tests {
		out.Tests = append(out.Tests, TestResult{
			ID: t.ID, Label: t.Label, Passed: t.Passed,
			Hint: t.Hint, Technical: t.Technical, Kind: t.Kind, Output: t.Output,
		})
	}
	if parsed.RunError != nil {
		out.RunError = &RunError{
			Hint: parsed.RunError.Hint, Technical: parsed.RunError.Technical, Kind: parsed.RunError.Kind,
		}
	}
	return out
}

func runGo(code string, tests []TestCase) Result {
	dir, err := os.MkdirTemp("", "kc-go-*")
	if err != nil {
		return fatal("runtime", "Не удалось подготовить среду выполнения.", err.Error())
	}
	defer os.RemoveAll(dir)

	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module kubercode.tmp\n\ngo 1.22\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "solution.go"), []byte(ensureGoPackage(code)), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "harness_test.go"), []byte(buildGoHarness(tests)), 0o600)

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	// -v is required: otherwise fmt.Printf from tests is swallowed and PASS markers never appear.
	cmd := exec.CommandContext(ctx, "go", "test", "-v", "-count=1", "-timeout", "5s", ".")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	if ctx.Err() == context.DeadlineExceeded {
		return fatal("timeout", "Программа слишком долго работает. Проверь циклы и рекурсию.", "go test timed out")
	}

	outText := stdout.String() + "\n" + stderr.String()
	if len(tests) == 0 {
		if runErr != nil || strings.Contains(outText, "FAIL") || strings.Contains(stderr.String(), "error:") {
			return fatal("syntax_error", "В коде есть ошибка компиляции. Проверь синтаксис Go.", strings.TrimSpace(outText))
		}
		return Result{AllPassed: true, Tests: []TestResult{}}
	}

	// Prefer JSON written by harness (most reliable).
	if raw, err := os.ReadFile(filepath.Join(dir, "kc_results.json")); err == nil {
		var parsed struct {
			AllPassed bool `json:"allPassed"`
			Tests     []struct {
				ID        string `json:"id"`
				Label     string `json:"label"`
				Passed    bool   `json:"passed"`
				Hint      string `json:"hint"`
				Technical string `json:"technical"`
				Kind      string `json:"kind"`
				Output    string `json:"output"`
			} `json:"tests"`
		}
		if json.Unmarshal(raw, &parsed) == nil && len(parsed.Tests) > 0 {
			out := Result{AllPassed: parsed.AllPassed, Tests: make([]TestResult, 0, len(parsed.Tests))}
			for _, t := range parsed.Tests {
				out.Tests = append(out.Tests, TestResult{
					ID: t.ID, Label: t.Label, Passed: t.Passed,
					Hint: t.Hint, Technical: t.Technical, Kind: t.Kind, Output: t.Output,
				})
			}
			return out
		}
	}

	results := make([]TestResult, 0, len(tests))
	allPassed := true
	for _, t := range tests {
		markerPass := "PASS:" + t.ID
		markerFail := "FAIL:" + t.ID
		hasFail := strings.Contains(outText, markerFail)
		hasPass := strings.Contains(outText, markerPass)
		if hasPass && !hasFail {
			results = append(results, TestResult{ID: t.ID, Label: t.Label, Passed: true})
			continue
		}
		// go test succeeded overall and no explicit FAIL marker → treat as pass
		if runErr == nil && !hasFail && (hasPass || strings.Contains(outText, "--- PASS: Test_"+sanitizeID(t.ID))) {
			results = append(results, TestResult{ID: t.ID, Label: t.Label, Passed: true})
			continue
		}
		allPassed = false
		tech := extractMarker(outText, markerFail)
		if tech == "" {
			tech = strings.TrimSpace(outText)
			if len(tech) > 400 {
				tech = tech[:400]
			}
		}
		results = append(results, TestResult{
			ID: t.ID, Label: t.Label, Passed: false,
			Hint:      goFailureHint(tech),
			Technical: tech,
			Kind:      "assertion_failed",
			Output:    truncateOutput(outText, 800),
		})
	}
	// If go test exited 0 and we somehow have no FAIL markers at all, trust the suite.
	if runErr == nil && allFailedOnlyBecauseMissingMarkers(results, outText) {
		for i := range results {
			results[i].Passed = true
			results[i].Hint = ""
			results[i].Technical = ""
			results[i].Kind = ""
		}
		return Result{AllPassed: true, Tests: results}
	}
	return Result{AllPassed: allPassed, Tests: results}
}

func allFailedOnlyBecauseMissingMarkers(results []TestResult, outText string) bool {
	if !strings.Contains(outText, "\nok ") && !strings.Contains(outText, "ok\t") {
		return false
	}
	for _, r := range results {
		if r.Passed {
			return false
		}
		if strings.Contains(outText, "FAIL:"+r.ID) {
			return false
		}
	}
	return len(results) > 0
}

func buildGoHarness(tests []TestCase) string {
	var b strings.Builder
	b.WriteString("package main\n\nimport (\n\t\"encoding/json\"\n\t\"fmt\"\n\t\"os\"\n\t\"strings\"\n\t\"testing\"\n)\n\n")
	b.WriteString("type kcResult struct {\n\tID string `json:\"id\"`\n\tLabel string `json:\"label\"`\n\tPassed bool `json:\"passed\"`\n\tHint string `json:\"hint,omitempty\"`\n\tTechnical string `json:\"technical,omitempty\"`\n\tKind string `json:\"kind,omitempty\"`\n\tOutput string `json:\"output,omitempty\"`\n}\n")
	b.WriteString("func kcHint(tech string) string {\n\tlow := strings.ToLower(tech)\n\tif strings.Contains(low, \"ожидалось\") || strings.Contains(low, \"получил\") {\n\t\treturn tech\n\t}\n\tif tech != \"\" {\n\t\treturn \"Проверка не прошла: \" + tech\n\t}\n\treturn \"Проверка не прошла: результат отличается от ожидаемого.\"\n}\n")
	b.WriteString("var kcResults []kcResult\n\n")
	for _, t := range tests {
		fn := "Test_" + sanitizeID(t.ID)
		b.WriteString(fmt.Sprintf("func %s(t *testing.T) {\n", fn))
		b.WriteString("\tpassed := true\n\tvar tech string\n")
		b.WriteString("\tdefer func() {\n\t\tif r := recover(); r != nil {\n\t\t\tpassed = false\n\t\t\ttech = fmt.Sprint(r)\n")
		b.WriteString(fmt.Sprintf("\t\t\tfmt.Printf(\"FAIL:%s: %%v\\n\", r)\n", t.ID))
		b.WriteString("\t\t\tt.Fail()\n\t\t}\n")
		b.WriteString(fmt.Sprintf("\t\thint := \"\"\n\t\tkind := \"\"\n\t\tif !passed {\n\t\t\thint = kcHint(tech)\n\t\t\tkind = \"assertion_failed\"\n\t\t} else {\n\t\t\tfmt.Printf(\"PASS:%s\\n\")\n\t\t}\n", t.ID))
		b.WriteString(fmt.Sprintf("\t\tkcResults = append(kcResults, kcResult{ID: %s, Label: %s, Passed: passed, Hint: hint, Technical: tech, Kind: kind, Output: tech})\n", strconv.Quote(t.ID), strconv.Quote(t.Label)))
		b.WriteString("\t}()\n")
		b.WriteString("\t" + strings.ReplaceAll(t.Code, "\n", "\n\t") + "\n")
		b.WriteString("}\n\n")
	}
	b.WriteString("func TestMain(m *testing.M) {\n\tcode := m.Run()\n\tallPassed := true\n\tfor _, r := range kcResults {\n\t\tif !r.Passed { allPassed = false; break }\n\t}\n\traw, _ := json.Marshal(map[string]any{\"allPassed\": allPassed, \"tests\": kcResults})\n\t_ = os.WriteFile(\"kc_results.json\", raw, 0600)\n\tos.Exit(code)\n}\n")
	return b.String()
}

func goFailureHint(tech string) string {
	low := strings.ToLower(tech)
	if strings.Contains(low, "ожидалось") || strings.Contains(low, "получил") {
		return tech
	}
	if tech != "" {
		return "Проверка не прошла: " + tech
	}
	return "Проверка не прошла: результат отличается от ожидаемого."
}

func truncateOutput(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func extractMarker(text, marker string) string {
	idx := strings.Index(text, marker)
	if idx < 0 {
		return ""
	}
	line := strings.SplitN(text[idx:], "\n", 2)[0]
	return strings.TrimSpace(strings.TrimPrefix(line, marker+":"))
}

func ensureGoPackage(code string) string {
	if strings.Contains(code, "package ") {
		return code
	}
	return "package main\n\n" + code
}

func sanitizeID(id string) string {
	out := make([]rune, 0, len(id))
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			out = append(out, r)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "x"
	}
	if out[0] >= '0' && out[0] <= '9' {
		return "T_" + string(out)
	}
	return string(out)
}

func fatal(kind, hint, technical string) Result {
	return Result{
		AllPassed: false,
		RunError:  &RunError{Hint: hint, Technical: technical, Kind: kind},
		Tests:     []TestResult{},
	}
}
