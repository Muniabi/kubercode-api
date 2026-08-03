package runner

import (
	"context"
	"strings"
)

// Engine picks Judge0 when configured, otherwise local Phase A sandbox.
type Engine struct {
	Judge0 *Judge0Client
	Local  *Pool
}

func (e *Engine) Execute(ctx context.Context, language, code string, tests []TestCase) Result {
	lang := NormalizeLanguage(language)
	start := ctx

	if e.Judge0 != nil && e.Judge0.Enabled() {
		var source string
		switch lang {
		case "javascript", "typescript":
			source = BuildJSHarness(code, tests)
		case "go":
			source = BuildGoSingleFile(code, tests)
		default:
			// For other languages without custom harness yet, send starter as-is (compile/run smoke).
			source = code
		}
		res, err := e.Judge0.ExecuteHarness(start, lang, source)
		if err == nil {
			res.DurationMs = res.DurationMs
			return tagEngine(res, "judge0")
		}
		// fall through to local for js/go if Judge0 unreachable
		if lang != "javascript" && lang != "typescript" && lang != "go" {
			return fatal("runtime", "Judge0 недоступен для этого языка. Проверь JUDGE0_URL.", err.Error())
		}
	}

	if e.Local != nil {
		res := e.Local.Submit(ctx, lang, code, tests)
		return tagEngine(res, "local")
	}

	return fatal("runtime", "Runner не настроен.", "no judge0 and no local pool")
}

func tagEngine(res Result, engine string) Result {
	if res.RunError != nil && res.RunError.Technical != "" && !strings.Contains(res.RunError.Technical, "engine=") {
		res.RunError.Technical = res.RunError.Technical + " | engine=" + engine
	}
	return res
}
