package runner

import "strings"

// Judge0 CE language IDs (common set). See GET /languages on Judge0.
var LanguageIDs = map[string]int{
	"javascript": 63, // Node.js
	"typescript": 74,
	"go":         60,
	"python":     71,
	"python3":    71,
	"cpp":        54,
	"c++":        54,
	"c":          50,
	"csharp":     51,
	"c#":         51,
	"rust":       73,
	"java":       62,
	"ruby":       72,
	"php":        68,
	"kotlin":     78,
	"swift":      83,
}

func NormalizeLanguage(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if l == "" {
		return "javascript"
	}
	switch l {
	case "js":
		return "javascript"
	case "ts":
		return "typescript"
	case "golang":
		return "go"
	case "py":
		return "python"
	case "c++":
		return "cpp"
	case "c#", "cs":
		return "csharp"
	default:
		return l
	}
}

func LanguageID(lang string) (int, bool) {
	id, ok := LanguageIDs[NormalizeLanguage(lang)]
	return id, ok
}
