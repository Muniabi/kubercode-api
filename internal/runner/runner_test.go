package runner_test

import (
	"strings"
	"testing"

	"github.com/Muniabi/kubercode-api/internal/runner"
)

func TestGoGreetPasses(t *testing.T) {
	engine := &runner.Engine{Local: runner.NewPool(1)}
	code := "package main\n\nfunc Greet(name string) string {\n\treturn \"Hello, \" + name + \"!\"\n}\n"
	tests := []runner.TestCase{
		{ID: "t1", Label: "Greet(Ada)", Code: "if Greet(\"Ada\") != \"Hello, Ada!\" { panic(\"ожидалось Hello, Ada!\") }"},
		{ID: "t2", Label: "Greet(Go)", Code: "if Greet(\"Go\") != \"Hello, Go!\" { panic(\"ожидалось Hello, Go!\") }"},
	}
	res := engine.Execute(t.Context(), "go", code, tests)
	if !res.AllPassed {
		t.Fatalf("expected all passed, got %#v runError=%#v", res.Tests, res.RunError)
	}
	for _, tr := range res.Tests {
		if !tr.Passed {
			t.Fatalf("test %s failed: %s", tr.ID, tr.Technical)
		}
	}
}

func TestGoGreetFailsWrongReturn(t *testing.T) {
	engine := &runner.Engine{Local: runner.NewPool(1)}
	code := "package main\n\nfunc Greet(name string) string {\n\treturn name\n}\n"
	tests := []runner.TestCase{
		{ID: "t1", Label: "Greet(Ada)", Code: "if Greet(\"Ada\") != \"Hello, Ada!\" { panic(\"ожидалось Hello, Ada!\") }"},
	}
	res := engine.Execute(t.Context(), "go", code, tests)
	if res.AllPassed {
		t.Fatal("expected failure")
	}
	if len(res.Tests) != 1 || res.Tests[0].Passed {
		t.Fatalf("unexpected results: %#v", res.Tests)
	}
}

func TestJSSmartSum(t *testing.T) {
	engine := &runner.Engine{Local: runner.NewPool(1)}
	code := "function smartSum(a, b) {\n  if (typeof a !== 'number' || typeof b !== 'number') return 0;\n  return a + b;\n}\n"
	tests := []runner.TestCase{
		{ID: "t1", Label: "2+3", Code: "if (smartSum(2, 3) !== 5) throw new Error('Ожидалось 5, получили ' + smartSum(2, 3));"},
		{ID: "t3", Label: "bad", Code: "if (smartSum(2, 'x') !== 0) throw new Error('Ожидалось 0');"},
	}
	res := engine.Execute(t.Context(), "javascript", code, tests)
	if !res.AllPassed {
		t.Fatalf("expected pass: %#v %#v", res.Tests, res.RunError)
	}
}

func TestGoAddRichHint(t *testing.T) {
	engine := &runner.Engine{Local: runner.NewPool(1)}
	code := "package main\n\nfunc Add(a, b int) int {\n\treturn 0\n}\n"
	tests := []runner.TestCase{
		{ID: "t1", Label: "Add(2, 3) = 5", Code: "if got := Add(2, 3); got != 5 { panic(fmt.Sprintf(\"ожидалось 5, получили %v\", got)) }"},
	}
	res := engine.Execute(t.Context(), "go", code, tests)
	if res.AllPassed {
		t.Fatal("expected failure")
	}
	if len(res.Tests) != 1 || res.Tests[0].Passed {
		t.Fatalf("unexpected: %#v", res.Tests)
	}
	if !strings.Contains(res.Tests[0].Hint, "получили") && !strings.Contains(res.Tests[0].Hint, "ожидалось") {
		t.Fatalf("expected rich hint, got %q tech=%q", res.Tests[0].Hint, res.Tests[0].Technical)
	}
}

func TestGoAddPasses(t *testing.T) {
	engine := &runner.Engine{Local: runner.NewPool(1)}
	code := "package main\n\nfunc Add(a, b int) int { return a + b }\n"
	tests := []runner.TestCase{
		{ID: "t1", Label: "Add(2, 3) = 5", Code: "if got := Add(2, 3); got != 5 { panic(fmt.Sprintf(\"ожидалось 5, получили %v\", got)) }"},
		{ID: "t2", Label: "Add(-1, 1) = 0", Code: "if got := Add(-1, 1); got != 0 { panic(fmt.Sprintf(\"ожидалось 0, получили %v\", got)) }"},
	}
	res := engine.Execute(t.Context(), "go", code, tests)
	if !res.AllPassed {
		t.Fatalf("expected pass: %#v %#v", res.Tests, res.RunError)
	}
}
