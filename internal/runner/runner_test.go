package runner_test

import (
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
