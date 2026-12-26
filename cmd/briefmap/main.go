package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/bench"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/graph"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/mcp"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/slice"
)

var (
	version = "v1.0.0"
	commit  = "dev"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	sub := os.Args[1]
	args := os.Args[2:]

	var err error
	switch sub {
	case "slice":
		err = runSlice(args)
	case "trace":
		err = runTrace(args)
	case "impact":
		err = runImpact(args)
	case "map":
		err = runMap(args)
	case "bench":
		err = runBench(args)
	case "mcp":
		err = runMCP(args)
	case "test":
		err = runSelfTest()
	case "version", "--version", "-v":
		fmt.Printf("briefmap %s (%s)\n", version, commit)
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "briefmap: unknown command %q\n\n", sub)
		printUsage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "briefmap: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`briefmap — surgical call-graph context slicer and blast-radius engine

Usage:
  briefmap slice <query|symbol|file:line> [--dir .] [--budget 4000] [--format md|xml|json]
  briefmap trace [file|-]                 [--dir .] [--budget 4000] [--format md|xml|json]
  briefmap impact [git-ref]               [--dir .] [--staged] [--symbol NAME] [--depth 2] [--fail-on-uncovered] [--json]
  briefmap map                            [--dir .] [--budget 2000] [--json]
  briefmap bench                          [--dir .] [--budget 4000] [--max-cases 25] [--json]
  briefmap mcp                            [--dir .]
  briefmap test
  briefmap version`)
}

func runSlice(args []string) error {
	fs := flag.NewFlagSet("slice", flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	budget := fs.Int("budget", 4000, "token budget")
	format := fs.String("format", "md", "output format: md, xml, json")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "budget": true, "format": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		return fmt.Errorf("slice requires a query, symbol name, or file:line anchor")
	}
	g, err := graph.Build(*dir)
	if err != nil {
		return err
	}
	ranked := g.QueryRank(query, 24)
	pkt := slice.BuildSlice(g, query, ranked, *budget)
	switch *format {
	case "xml":
		fmt.Print(slice.RenderXML(pkt))
	case "json":
		fmt.Print(slice.RenderJSON(pkt))
	default:
		fmt.Print(slice.RenderMarkdown(pkt))
	}
	return nil
}

func runTrace(args []string) error {
	fs := flag.NewFlagSet("trace", flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	budget := fs.Int("budget", 4000, "token budget")
	format := fs.String("format", "md", "output format: md, xml, json")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "budget": true, "format": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}

	var data []byte
	var err error
	if fs.NArg() == 0 || fs.Arg(0) == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(fs.Arg(0))
	}
	if err != nil {
		return err
	}

	g, err := graph.Build(*dir)
	if err != nil {
		return err
	}
	frames := g.ParseTrace(string(data))
	var ranked []graph.RankedSymbol
	seen := make(map[string]bool)
	for i, fr := range frames {
		if fr.SymbolID == "" || seen[fr.SymbolID] {
			continue
		}
		if sym := g.Index.SymbolByID[fr.SymbolID]; sym != nil {
			seen[fr.SymbolID] = true
			ranked = append(ranked, graph.RankedSymbol{
				Symbol: *sym,
				Score:  float64(100 - i*5),
				Reason: fmt.Sprintf("stack frame %s:%d", fr.RepoFile, fr.Line),
			})
		}
	}
	pkt := slice.BuildSlice(g, "stack-trace", ranked, *budget)
	switch *format {
	case "xml":
		fmt.Print(slice.RenderXML(pkt))
	case "json":
		fmt.Print(slice.RenderJSON(pkt))
	default:
		fmt.Print(slice.RenderMarkdown(pkt))
	}
	return nil
}

func runImpact(args []string) error {
	fs := flag.NewFlagSet("impact", flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	staged := fs.Bool("staged", false, "analyze staged git diff")
	symbol := fs.String("symbol", "", "analyze a specific symbol name")
	depth := fs.Int("depth", 2, "caller traversal depth")
	failUncov := fs.Bool("fail-on-uncovered", false, "exit 1 if changed complex logic has no test coverage")
	asJSON := fs.Bool("json", false, "output JSON")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "symbol": true, "depth": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}

	g, err := graph.Build(*dir)
	if err != nil {
		return err
	}

	var seedIDs []string
	if strings.TrimSpace(*symbol) != "" {
		seedIDs = g.SymbolsByNm[*symbol]
		if len(seedIDs) == 0 {
			for _, r := range g.QueryRank(*symbol, 3) {
				seedIDs = append(seedIDs, r.Symbol.ID)
			}
		}
	} else {
		gitRef := ""
		if fs.NArg() > 0 {
			gitRef = fs.Arg(0)
		}
		seedIDs, err = symbolsFromGitDiff(*dir, g, *staged, gitRef)
		if err != nil {
			return err
		}
	}

	rep := g.Impact(seedIDs, *depth)
	if *asJSON {
		raw, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(raw))
	} else {
		printImpactText(rep)
	}
	if *failUncov && len(rep.Uncovered) > 0 {
		return fmt.Errorf("%d changed complex symbol(s) have no covering test", len(rep.Uncovered))
	}
	return nil
}

func runMap(args []string) error {
	fs := flag.NewFlagSet("map", flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	budget := fs.Int("budget", 2000, "token budget")
	asJSON := fs.Bool("json", false, "output JSON")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "budget": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	g, err := graph.Build(*dir)
	if err != nil {
		return err
	}
	text, entries, toks := slice.BuildRepoMap(g, *budget)
	if *asJSON {
		payload := map[string]any{
			"total_files":  g.Index.TotalFiles,
			"total_tokens": g.Index.TotalTokens,
			"map_tokens":   toks,
			"entries":      entries,
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		fmt.Println(string(raw))
		return nil
	}
	fmt.Print(text)
	return nil
}

func runBench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	budget := fs.Int("budget", 4000, "slice token budget")
	maxCases := fs.Int("max-cases", 25, "maximum focal symbols to evaluate")
	asJSON := fs.Bool("json", false, "output JSON")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "budget": true, "max-cases": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	if fs.NArg() > 0 && *dir == "." {
		*dir = fs.Arg(0)
	}
	rep, err := bench.Run(*dir, *budget, *maxCases)
	if err != nil {
		return err
	}
	if *asJSON {
		raw, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(raw))
		return nil
	}
	fmt.Print(bench.RenderScoreboard(rep))
	return nil
}

func runMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	dir := fs.String("dir", ".", "default repository root")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return mcp.Serve(*dir, version, os.Stdin, os.Stdout)
}

var reDiffFile = regexp.MustCompile(`^\+\+\+ b/(.+)$`)
var reDiffHunk = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func symbolsFromGitDiff(dir string, g *graph.Graph, staged bool, ref string) ([]string, error) {
	gitArgs := []string{"-C", dir, "diff", "--unified=0"}
	if staged {
		gitArgs = append(gitArgs, "--cached")
	} else if ref != "" {
		gitArgs = append(gitArgs, ref)
	}
	cmd := exec.Command("git", gitArgs...)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff failed: %w", err)
	}

	curFile := ""
	seen := make(map[string]bool)
	var ids []string
	for _, line := range strings.Split(string(out), "\n") {
		if m := reDiffFile.FindStringSubmatch(line); m != nil {
			curFile = filepath.ToSlash(m[1])
			continue
		}
		if curFile == "" {
			continue
		}
		if m := reDiffHunk.FindStringSubmatch(line); m != nil {
			start, _ := strconv.Atoi(m[1])
			count := 1
			if m[2] != "" {
				count, _ = strconv.Atoi(m[2])
			}
			if count == 0 {
				count = 1
			}
			for ln := start; ln < start+count; ln++ {
				if sym := g.SymbolAtLine(curFile, ln); sym != nil && !seen[sym.ID] {
					seen[sym.ID] = true
					ids = append(ids, sym.ID)
				}
			}
		}
	}
	return ids, nil
}

func printImpactText(rep graph.ImpactReport) {
	fmt.Printf("briefmap impact: %d changed, %d affected callers, %d covering tests, %d uncovered complex symbols\n\n",
		len(rep.Changed), len(rep.Callers), len(rep.Tests), len(rep.Uncovered))
	if len(rep.Changed) > 0 {
		fmt.Println("Changed symbols:")
		for _, s := range rep.Changed {
			fmt.Printf("  - %s:%d %s (branches=%d)\n", s.File, s.StartLine, s.Signature, s.Branches)
		}
		fmt.Println()
	}
	if len(rep.Callers) > 0 {
		fmt.Println("Blast radius (callers):")
		for _, c := range rep.Callers {
			fmt.Printf("  - [hop %d via %s] %s:%d %s\n", c.Depth, c.Via, c.Symbol.File, c.Symbol.StartLine, c.Symbol.Signature)
		}
		fmt.Println()
	}
	if len(rep.Uncovered) > 0 {
		fmt.Println("UNCOVERED_CHANGE (risky logic without covering test):")
		for _, u := range rep.Uncovered {
			fmt.Printf("  ! %s:%d %s (branches=%d)\n", u.File, u.StartLine, u.Signature, u.Branches)
		}
		fmt.Println()
	}
	if len(rep.RunHints) > 0 {
		fmt.Println("Recommended verification:")
		for _, h := range rep.RunHints {
			fmt.Printf("  $ %s\n", h)
		}
	}
}

func reorderFlags(args []string, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, a)
		}
	}
	return append(flags, pos...)
}

func runSelfTest() error {
	tmp, err := os.MkdirTemp("", "briefmap-selftest-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	files := map[string]string{
		"auth/token.go": `package auth

// VerifyToken checks signature and expiry.
func VerifyToken(raw string) bool {
	if len(raw) < 8 {
		return false
	}
	if raw[0] == 'x' && raw[1] == 'y' {
		return checkExpiry(raw)
	}
	return false
}

func checkExpiry(raw string) bool {
	if len(raw) > 16 {
		return true
	}
	return false
}
`,
		"auth/token_test.go": `package auth

import "testing"

func TestVerifyToken(t *testing.T) {
	if !VerifyToken("xy0123456789abcdef") {
		t.Fatal("expected valid")
	}
}
`,
		"api/handler.go": `package api

import "example.com/app/auth"

func HandleRequest(tok string) int {
	if !auth.VerifyToken(tok) {
		return 401
	}
	return 200
}
`,
		"worker/billing.rs": `pub fn charge_invoice(cents: i64) -> bool {
    if cents <= 0 || cents > 1_000_000 {
        return false;
    }
    true
}
`,
		"web/session.ts": `export function refreshSession(id: string): boolean {
  if (!id || id.length < 4) {
    return false;
  }
  return true;
}
`,
		"jobs/sync.py": `def sync_batch(items):
    if not items:
        return 0
    return len(items)
`,
	}

	for rel, content := range files {
		full := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			return err
		}
	}

	g, err := graph.Build(tmp)
	if err != nil {
		return err
	}
	if g.Index.TotalFiles != 6 {
		return fmt.Errorf("expected 6 files, got %d", g.Index.TotalFiles)
	}

	ranked := g.QueryRank("VerifyToken", 10)
	pkt := slice.BuildSlice(g, "VerifyToken", ranked, 1200)
	if len(pkt.Focal) == 0 || pkt.Focal[0].Symbol.Name != "VerifyToken" {
		return fmt.Errorf("expected VerifyToken as top focal symbol")
	}
	if len(pkt.Neighbors) == 0 {
		return fmt.Errorf("expected caller/callee neighbors for VerifyToken")
	}

	frames := g.ParseTrace("panic: bad token\n\t/srv/app/auth/token.go:9 +0x1a\n")
	if len(frames) != 1 || frames[0].RepoFile != "auth/token.go" {
		return fmt.Errorf("trace parser failed to resolve auth/token.go")
	}

	chargeIDs := g.SymbolsByNm["charge_invoice"]
	imp := g.Impact(chargeIDs, 2)
	if len(imp.Uncovered) != 1 {
		return fmt.Errorf("expected charge_invoice flagged as uncovered complex symbol, got %d", len(imp.Uncovered))
	}

	// Verify MCP JSON-RPC round-trip.
	var out bytes.Buffer
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"briefmap_map","arguments":{"budget":600}}}` + "\n")
	if err := mcp.Serve(tmp, version, in, &out); err != nil {
		return fmt.Errorf("mcp self-test failed: %w", err)
	}
	if !strings.Contains(out.String(), "briefmap_slice") || !strings.Contains(out.String(), "VerifyToken") {
		return fmt.Errorf("mcp output missing expected tools/symbols")
	}

	fmt.Printf("briefmap test: PASS (6 polyglot files, call-graph slice, trace localize, impact uncovered-branch, MCP round-trip)\n")
	return nil
}
