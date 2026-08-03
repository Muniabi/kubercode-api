package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
      return msg && String(msg).includes('Ожидалось')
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
        new Function('"use strict";\n' + payload.code + '\n' + t.code)();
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
			Hint: t.Hint, Technical: t.Technical, Kind: t.Kind,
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
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-timeout", "5s", ".")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	_ = cmd.Run()

	if ctx.Err() == context.DeadlineExceeded {
		return fatal("timeout", "Программа слишком долго работает. Проверь циклы и рекурсию.", "go test timed out")
	}

	outText := stdout.String() + "\n" + stderr.String()
	if len(tests) == 0 {
		if strings.Contains(outText, "FAIL") || strings.Contains(stderr.String(), "error:") {
			return fatal("syntax_error", "В коде есть ошибка компиляции. Проверь синтаксис Go.", strings.TrimSpace(outText))
		}
		return Result{AllPassed: true, Tests: []TestResult{}}
	}

	results := make([]TestResult, 0, len(tests))
	allPassed := true
	for _, t := range tests {
		markerPass := "PASS:" + t.ID
		markerFail := "FAIL:" + t.ID
		if strings.Contains(outText, markerPass) && !strings.Contains(outText, markerFail) {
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
			Hint:      "Проверка не прошла: результат отличается от ожидаемого.",
			Technical: tech,
			Kind:      "assertion_failed",
		})
	}
	return Result{AllPassed: allPassed, Tests: results}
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

func buildGoHarness(tests []TestCase) string {
	var b strings.Builder
	b.WriteString("package main\n\nimport (\n\t\"fmt\"\n\t\"testing\"\n)\n\n")
	for _, t := range tests {
		fn := "Test_" + sanitizeID(t.ID)
		b.WriteString(fmt.Sprintf("func %s(t *testing.T) {\n", fn))
		b.WriteString("\tdefer func() {\n\t\tif r := recover(); r != nil {\n")
		b.WriteString(fmt.Sprintf("\t\t\tfmt.Printf(\"FAIL:%s: %%v\\n\", r)\n", t.ID))
		b.WriteString("\t\t\tt.Fail()\n\t\t}\n\t}()\n")
		b.WriteString("\t" + strings.ReplaceAll(t.Code, "\n", "\n\t") + "\n")
		b.WriteString(fmt.Sprintf("\tfmt.Printf(\"PASS:%s\\n\")\n}\n\n", t.ID))
	}
	return b.String()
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
