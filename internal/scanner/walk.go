package scanner

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

const maxFileBytes = 1 << 20 // 1 MiB cap per source file

var skipDirs = map[string]bool{
	".git":          true,
	"node_modules":  true,
	"vendor":        true,
	"target":        true,
	"dist":          true,
	"build":         true,
	".next":         true,
	".nuxt":         true,
	"__pycache__":   true,
	".venv":         true,
	"venv":          true,
	".idea":         true,
	".vscode":       true,
	".cache":        true,
	"coverage":      true,
	"third_party":   true,
	".terraform":    true,
	"pkg/mod":       true,
}

// ScannedFile represents one discovered source file before AST/lexical parsing.
type ScannedFile struct {
	RelPath     string
	AbsPath     string
	Lang        string
	IsTest      bool
	ModTimeNano int64
	Data        []byte
	Lines       []string
	Tokens      int
}

// DetectLang maps a filename to a supported language identifier, or "" if unsupported.
func DetectLang(relPath string) string {
	lower := strings.ToLower(relPath)
	if strings.HasSuffix(lower, ".min.js") || strings.HasSuffix(lower, ".min.css") || strings.HasSuffix(lower, ".d.ts") {
		return ""
	}
	switch filepath.Ext(lower) {
	case ".go":
		return "go"
	case ".rs":
		return "rust"
	case ".ts", ".tsx":
		return "ts"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "js"
	case ".py":
		return "python"
	case ".c", ".h":
		return "c"
	case ".cc", ".cpp", ".cxx", ".hpp", ".hh":
		return "cpp"
	case ".java":
		return "java"
	case ".kt", ".kts":
		return "kotlin"
	case ".swift":
		return "swift"
	case ".cs":
		return "csharp"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".ex", ".exs":
		return "elixir"
	case ".zig":
		return "zig"
	default:
		return ""
	}
}

// IsTestFile reports whether a repo-relative path looks like a test file.
func IsTestFile(relPath, lang string) bool {
	base := strings.ToLower(filepath.Base(relPath))
	slash := "/" + strings.ToLower(filepath.ToSlash(relPath)) + "/"
	if strings.Contains(slash, "/__tests__/") || strings.Contains(slash, "/tests/") || strings.Contains(slash, "/testdata/") || strings.Contains(slash, "/src/test/") || strings.Contains(slash, "/spec/") {
		return true
	}
	switch lang {
	case "go":
		return strings.HasSuffix(base, "_test.go")
	case "ts", "js":
		return strings.Contains(base, ".test.") || strings.Contains(base, ".spec.")
	case "python":
		return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py")
	case "rust":
		return strings.HasSuffix(base, "_test.rs") || strings.HasPrefix(base, "test_")
	case "c", "cpp":
		return strings.HasPrefix(base, "test_") || strings.Contains(base, "_test.")
	case "java":
		return strings.HasSuffix(base, "test.java") || strings.HasSuffix(base, "tests.java")
	case "kotlin":
		return strings.HasSuffix(base, "test.kt") || strings.HasSuffix(base, "tests.kt")
	case "swift":
		return strings.HasSuffix(base, "tests.swift") || strings.HasSuffix(base, "test.swift")
	case "csharp":
		return strings.HasSuffix(base, "tests.cs") || strings.HasSuffix(base, "test.cs")
	case "ruby":
		return strings.HasSuffix(base, "_spec.rb") || strings.HasSuffix(base, "_test.rb")
	case "php":
		return strings.HasSuffix(base, "test.php")
	case "elixir":
		return strings.HasSuffix(base, "_test.exs")
	case "zig":
		return strings.HasSuffix(base, "_test.zig") || strings.HasPrefix(base, "test_")
	default:
		return false
	}
}

// EstimateTokens computes a deterministic subword token count calibrated to
// modern BPE tokenizers (identifiers split by subwords, numbers, operators).
func EstimateTokens(s string) int {
	if len(s) == 0 {
		return 0
	}
	tokens := 0
	inWord := false
	wordLen := 0
	prevLower := false

	flushWord := func() {
		if wordLen == 0 {
			return
		}
		// Short identifiers are 1 token; longer words average ~4.5 chars/token.
		if wordLen <= 6 {
			tokens++
		} else {
			tokens += (wordLen + 4) / 5
		}
		wordLen = 0
		inWord = false
		prevLower = false
	}

	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if inWord && prevLower && unicode.IsUpper(r) && wordLen >= 2 {
				// CamelCase boundary frequently starts a new BPE piece.
				flushWord()
			}
			inWord = true
			wordLen++
			prevLower = unicode.IsLower(r)
		case r == '_':
			if inWord {
				flushWord()
			}
			tokens++
		case unicode.IsSpace(r):
			if inWord {
				flushWord()
			}
			if r == '\n' {
				tokens++
			}
		default:
			if inWord {
				flushWord()
			}
			tokens++
		}
	}
	flushWord()
	if tokens == 0 {
		return 1
	}
	return tokens
}

// loadIgnorePatterns reads root .gitignore rules for basic fast filtering.
func loadIgnorePatterns(root string) []string {
	raw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		return nil
	}
	var pats []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		pats = append(pats, line)
	}
	return pats
}

func matchesIgnore(rel string, isDir bool, pats []string) bool {
	rel = filepath.ToSlash(rel)
	base := filepath.Base(rel)
	for _, p := range pats {
		dirOnly := strings.HasSuffix(p, "/")
		clean := strings.TrimSuffix(p, "/")
		if dirOnly && !isDir {
			// Also skip files underneath ignored directory prefixes.
			anchored := strings.TrimPrefix(clean, "/")
			if strings.HasPrefix(rel, anchored+"/") {
				return true
			}
			continue
		}
		if strings.HasPrefix(clean, "/") {
			trimmed := strings.TrimPrefix(clean, "/")
			if ok, _ := filepath.Match(trimmed, rel); ok {
				return true
			}
			if isDir && rel == trimmed {
				return true
			}
			continue
		}
		if strings.Contains(clean, "/") {
			if ok, _ := filepath.Match(clean, rel); ok {
				return true
			}
			continue
		}
		if ok, _ := filepath.Match(clean, base); ok {
			return true
		}
	}
	return false
}

// Walk discovers all parseable source files under root in deterministic order.
func Walk(root string) ([]ScannedFile, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	pats := loadIgnorePatterns(absRoot)
	var out []ScannedFile

	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == absRoot {
			return nil
		}
		rel, err := filepath.Rel(absRoot, path)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		name := d.Name()

		if d.IsDir() {
			if skipDirs[name] || (strings.HasPrefix(name, ".") && name != ".github") {
				return filepath.SkipDir
			}
			if matchesIgnore(relSlash, true, pats) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if matchesIgnore(relSlash, false, pats) {
			return nil
		}
		lang := DetectLang(relSlash)
		if lang == "" {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() <= 0 || info.Size() > maxFileBytes {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		out = append(out, ScannedFile{
			RelPath:     relSlash,
			AbsPath:     path,
			Lang:        lang,
			IsTest:      IsTestFile(relSlash, lang),
			ModTimeNano: info.ModTime().UnixNano(),
			Data:        data,
			Lines:       lines,
			Tokens:      EstimateTokens(text),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RelPath < out[j].RelPath
	})
	return out, nil
}

// PairTests maps implementation files to their sibling/convention test files.
func PairTests(paths []string) map[string][]string {
	byLower := make(map[string]string, len(paths))
	testPaths := make([]string, 0)
	for _, p := range paths {
		byLower[strings.ToLower(p)] = p
		lang := DetectLang(p)
		if IsTestFile(p, lang) {
			testPaths = append(testPaths, p)
		}
	}
	pairs := make(map[string][]string)
	for _, p := range paths {
		lang := DetectLang(p)
		if IsTestFile(p, lang) {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(p))
		ext := filepath.Ext(p)
		stem := strings.TrimSuffix(filepath.Base(p), ext)

		var candidates []string
		switch lang {
		case "go":
			candidates = append(candidates, joinSlash(dir, stem+"_test.go"))
		case "ts", "js":
			for _, e := range []string{ext, ".ts", ".tsx", ".js", ".jsx"} {
				candidates = append(candidates,
					joinSlash(dir, stem+".test"+e),
					joinSlash(dir, stem+".spec"+e),
					joinSlash(dir, "__tests__/"+stem+".test"+e),
				)
			}
		case "python":
			candidates = append(candidates,
				joinSlash(dir, "test_"+stem+".py"),
				joinSlash(dir, stem+"_test.py"),
				"tests/test_"+stem+".py",
			)
		case "rust":
			candidates = append(candidates,
				"tests/"+stem+".rs",
				"tests/"+stem+"_test.rs",
			)
		case "java", "kotlin":
			testDir := strings.Replace(dir, "src/main/", "src/test/", 1)
			candidates = append(candidates,
				joinSlash(testDir, stem+"Test"+ext),
				joinSlash(testDir, stem+"Tests"+ext),
				joinSlash(dir, stem+"Test"+ext),
			)
		case "swift":
			candidates = append(candidates,
				joinSlash(dir, stem+"Tests.swift"),
				"Tests/"+stem+"Tests.swift",
			)
		case "csharp":
			candidates = append(candidates,
				joinSlash(dir, stem+"Tests.cs"),
				joinSlash(dir, stem+"Test.cs"),
			)
		case "ruby":
			candidates = append(candidates,
				"spec/"+stem+"_spec.rb",
				joinSlash(dir, stem+"_spec.rb"),
				"test/"+stem+"_test.rb",
			)
		case "php":
			candidates = append(candidates,
				"tests/"+stem+"Test.php",
				joinSlash(dir, stem+"Test.php"),
			)
		case "elixir":
			testDir := strings.Replace(dir, "lib/", "test/", 1)
			if dir == "lib" {
				testDir = "test"
			}
			candidates = append(candidates,
				joinSlash(testDir, stem+"_test.exs"),
				"test/"+stem+"_test.exs",
				joinSlash(dir, stem+"_test.exs"),
			)
		case "zig":
			candidates = append(candidates,
				joinSlash(dir, stem+"_test.zig"),
				"tests/"+stem+"_test.zig",
			)
		}
		seen := make(map[string]bool)
		for _, c := range candidates {
			if actual, ok := byLower[strings.ToLower(c)]; ok && !seen[actual] {
				pairs[p] = append(pairs[p], actual)
				seen[actual] = true
			}
		}
		// Fallback for Go/Rust: any test file in the same package directory.
		if len(pairs[p]) == 0 && (lang == "go") {
			for _, tp := range testPaths {
				if filepath.ToSlash(filepath.Dir(tp)) == dir && !seen[tp] {
					pairs[p] = append(pairs[p], tp)
					seen[tp] = true
				}
			}
		}
	}
	return pairs
}

func joinSlash(dir, name string) string {
	if dir == "." || dir == "" {
		return name
	}
	return dir + "/" + name
}
