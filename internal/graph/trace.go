package graph

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// TraceFrame represents one parsed stack-trace frame resolved against the repository.
type TraceFrame struct {
	RawFile  string `json:"raw_file"`
	RepoFile string `json:"repo_file,omitempty"`
	Line     int    `json:"line"`
	FuncHint string `json:"func_hint,omitempty"`
	SymbolID string `json:"symbol_id,omitempty"`
}

var (
	// Go: "\t/abs/path/file.go:142 +0x2c" or "internal/foo/bar.go:88"
	reGoFrame = regexp.MustCompile(`([A-Za-z0-9_./\\-]+\.go):(\d+)`)
	// Rust: "at src/main.rs:123:14" or "src/lib.rs:42"
	reRustFrame = regexp.MustCompile(`([A-Za-z0-9_./\\-]+\.rs):(\d+)`)
	// Python: File "/app/auth/token.py", line 88, in verify_token
	rePyFrame = regexp.MustCompile(`File "([^"]+\.py)", line (\d+)(?:, in ([A-Za-z0-9_<>]+))?`)
	// Node / V8 / TS: "at verifyToken (/app/src/auth.ts:33:9)" or "src/auth.js:12:4"
	reJSFrame = regexp.MustCompile(`(?:at\s+([A-Za-z0-9_.$<>]+)\s+\()?([A-Za-z0-9_./\\-]+\.(?:ts|tsx|js|jsx|mjs|cjs)):(\d+)`)
	// C/C++: "src/parser.c:91"
	reCFrame = regexp.MustCompile(`([A-Za-z0-9_./\\-]+\.(?:c|h|cc|cpp|hpp)):(\d+)`)
	// JVM (Java / Kotlin): "at com.app.Auth.verify(Auth.java:42)"
	reJVMFrame = regexp.MustCompile(`(?:at\s+([A-Za-z0-9_.$]+)\s*)?\(([A-Za-z0-9_./\\-]+\.(?:java|kt|kts)):(\d+)\)`)
	// C#: "in /src/Auth.cs:line 88"
	reCSFrame = regexp.MustCompile(`([A-Za-z0-9_./\\-]+\.cs):line\s+(\d+)`)
	// Swift / Ruby / PHP / Elixir / Zig: "app/auth.rb:12:in", "Auth.php(45)", "lib/app.ex:42:", "src/parser.zig:88:13:"
	reOtherFrame = regexp.MustCompile(`([A-Za-z0-9_./\\-]+\.(?:swift|rb|php|ex|exs|zig))(?::|\()(\d+)`)
)

// ParseTrace extracts repository-matching stack frames from Go, Rust, Python, JS/TS, or C/C++ traces.
func (g *Graph) ParseTrace(traceText string) []TraceFrame {
	var frames []TraceFrame
	seen := make(map[string]bool)

	addFrame := func(rawFile string, line int, fnHint string) {
		norm := filepath.ToSlash(strings.TrimSpace(rawFile))
		repoPath := g.matchRepoFile(norm)
		if repoPath == "" {
			return
		}
		key := repoPath + ":" + strconv.Itoa(line)
		if seen[key] {
			return
		}
		seen[key] = true
		tf := TraceFrame{
			RawFile:  rawFile,
			RepoFile: repoPath,
			Line:     line,
			FuncHint: fnHint,
		}
		if sym := g.SymbolAtLine(repoPath, line); sym != nil {
			tf.SymbolID = sym.ID
		}
		frames = append(frames, tf)
	}

	for _, line := range strings.Split(traceText, "\n") {
		if m := rePyFrame.FindStringSubmatch(line); m != nil {
			ln, _ := strconv.Atoi(m[2])
			addFrame(m[1], ln, m[3])
			continue
		}
		if m := reGoFrame.FindStringSubmatch(line); m != nil {
			ln, _ := strconv.Atoi(m[2])
			addFrame(m[1], ln, "")
			continue
		}
		if m := reRustFrame.FindStringSubmatch(line); m != nil {
			ln, _ := strconv.Atoi(m[2])
			addFrame(m[1], ln, "")
			continue
		}
		if m := reJSFrame.FindStringSubmatch(line); m != nil {
			ln, _ := strconv.Atoi(m[3])
			addFrame(m[2], ln, m[1])
			continue
		}
		if m := reCFrame.FindStringSubmatch(line); m != nil {
			ln, _ := strconv.Atoi(m[2])
			addFrame(m[1], ln, "")
			continue
		}
		if m := reJVMFrame.FindStringSubmatch(line); m != nil {
			ln, _ := strconv.Atoi(m[3])
			addFrame(m[2], ln, m[1])
			continue
		}
		if m := reCSFrame.FindStringSubmatch(line); m != nil {
			ln, _ := strconv.Atoi(m[2])
			addFrame(m[1], ln, "")
			continue
		}
		if m := reOtherFrame.FindStringSubmatch(line); m != nil {
			ln, _ := strconv.Atoi(m[2])
			addFrame(m[1], ln, "")
			continue
		}
	}
	return frames
}

func (g *Graph) matchRepoFile(norm string) string {
	norm = strings.TrimPrefix(norm, "./")
	if _, ok := g.Index.FileByPath[norm]; ok {
		return norm
	}
	best := ""
	for p := range g.Index.FileByPath {
		if strings.HasSuffix(norm, "/"+p) || norm == p || filepath.Base(p) == norm {
			if len(p) > len(best) {
				best = p
			}
		}
	}
	return best
}
