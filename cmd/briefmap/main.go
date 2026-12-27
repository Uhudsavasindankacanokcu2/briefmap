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
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/cache"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/graph"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/mcp"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/slice"
)

var (
	version = "v1.2.0"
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
	case "diff":
		err = runDiff(args)
	case "trace":
		err = runTrace(args)
	case "impact":
		err = runImpact(args)
	case "map":
		err = runMap(args)
	case "hook":
		err = runHook(args)
	case "cache":
		err = runCache(args)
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
  briefmap slice <query|symbol|file:line> [--dir .] [--budget 4000] [--format md|xml|json] [--no-cache]
  briefmap diff [git-ref]                 [--dir .] [--staged] [--budget 4000] [--format md|xml|json]
  briefmap trace [file|-]                 [--dir .] [--budget 4000] [--format md|xml|json]
  briefmap impact [git-ref]               [--dir .] [--staged] [--symbol NAME] [--depth 2] [--fail-on-uncovered] [--mermaid] [--json]
  briefmap map                            [--dir .] [--budget 2000] [--json] [--no-cache]
  briefmap hook [session-start]           [--dir .] [--budget 1500] [--json-hook]
  briefmap cache [stats|clear]            [--dir .]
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
	noCache := fs.Bool("no-cache", false, "bypass incremental index cache")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "budget": true, "format": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		return fmt.Errorf("slice requires a query, symbol name, or file:line anchor")
	}
	g, err := graph.BuildWithOptions(*dir, !*noCache && os.Getenv("BRIEFMAP_NO_CACHE") != "1")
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

func runDiff(args []string) error {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	staged := fs.Bool("staged", false, "slice staged git diff")
	budget := fs.Int("budget", 4000, "token budget")
	format := fs.String("format", "md", "output format: md, xml, json")
	noCache := fs.Bool("no-cache", false, "bypass incremental index cache")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "budget": true, "format": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	g, err := graph.BuildWithOptions(*dir, !*noCache && os.Getenv("BRIEFMAP_NO_CACHE") != "1")
	if err != nil {
		return err
	}
	gitArgs := []string{"-C", *dir, "diff", "--unified=2"}
	label := "working-tree diff"
	if *staged {
		gitArgs = append(gitArgs, "--cached")
		label = "staged diff"
	} else if fs.NArg() > 0 {
		gitArgs = append(gitArgs, fs.Arg(0))
		label = "diff " + fs.Arg(0)
	}
	out, err := exec.Command("git", gitArgs...).Output()
	if err != nil {
		return fmt.Errorf("git diff failed: %w", err)
	}
	dp := slice.BuildDiffPacket(g, label, string(out), *budget)
	switch *format {
	case "json":
		raw, _ := json.MarshalIndent(dp, "", "  ")
		fmt.Println(string(raw))
	case "xml":
		fmt.Print(slice.RenderXML(dp.Packet))
	default:
		fmt.Print(slice.RenderDiffMarkdown(dp))
	}
	return nil
}

func runHook(args []string) error {
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	budget := fs.Int("budget", 1500, "skeleton token budget")
	jsonHook := fs.Bool("json-hook", false, "force hookSpecificOutput JSON wrapper")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "budget": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	targetDir := *dir
	if targetDir == "." {
		if envDir := strings.TrimSpace(os.Getenv("CLAUDE_PROJECT_DIR")); envDir != "" {
			targetDir = envDir
		} else if envDir := strings.TrimSpace(os.Getenv("CURSOR_PROJECT_DIR")); envDir != "" {
			targetDir = envDir
		}
	}
	g, err := graph.Build(targetDir)
	if err != nil || g.Index.TotalFiles == 0 {
		// Fail open on non-code directories so agent session startup never breaks.
		return nil
	}
	text, _, _ := slice.BuildRepoMap(g, *budget)
	if os.Getenv("CURSOR_VERSION") != "" {
		raw, _ := json.Marshal(map[string]any{"additional_context": text})
		fmt.Println(string(raw))
		return nil
	}
	if *jsonHook || os.Getenv("PLUGIN_DATA") != "" || os.Getenv("COPILOT_PLUGIN_DATA") != "" || os.Getenv("CODEBUDDY_PLUGIN_ROOT") != "" {
		raw, _ := json.Marshal(map[string]any{
			"hookSpecificOutput": map[string]any{
				"hookEventName":     "SessionStart",
				"additionalContext": text,
			},
		})
		fmt.Println(string(raw))
		return nil
	}
	fmt.Print(text)
	return nil
}

func runCache(args []string) error {
	fs := flag.NewFlagSet("cache", flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	reordered := reorderFlags(args, map[string]bool{"dir": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	action := "stats"
	if fs.NArg() > 0 {
		action = fs.Arg(0)
	}
	switch action {
	case "clear":
		p, removed, err := cache.Clear(*dir)
		if err != nil {
			return err
		}
		if removed {
			fmt.Printf("briefmap cache: cleared %s\n", p)
		} else {
			fmt.Printf("briefmap cache: nothing to clear (%s)\n", p)
		}
		return nil
	default:
		st, err := cache.Inspect(*dir)
		if err != nil {
			return err
		}
		fmt.Printf("briefmap cache: exists=%v entries=%d size=%d bytes path=%s\n", st.Exists, st.Entries, st.SizeBytes, st.Path)
		return nil
	}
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
	asMermaid := fs.Bool("mermaid", false, "output Mermaid flowchart TD diagram")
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
	if *asMermaid {
		fmt.Print(slice.RenderImpactMermaid(rep))
	} else if *asJSON {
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
	noCache := fs.Bool("no-cache", false, "bypass incremental index cache")
	reordered := reorderFlags(args, map[string]bool{"dir": true, "budget": true})
	if err := fs.Parse(reordered); err != nil {
		return err
	}
	g, err := graph.BuildWithOptions(*dir, !*noCache && os.Getenv("BRIEFMAP_NO_CACHE") != "1")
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
		"src/main/java/AuthService.java": `package app;

public class AuthService {
    public boolean checkRole(String role) {
        if (role == null || role.isEmpty()) {
            return false;
        }
        return isAdmin(role);
    }

    private boolean isAdmin(String role) {
        return role.equals("admin");
    }
}
`,
		"src/main/kotlin/Router.kt": `package app

class Router {
    fun route(role: String): Int {
        if (checkRole(role)) {
            return 200
        }
        return 403
    }
}
`,
		"lib/ledger.rb": `class Ledger
  def post_entry(amount)
    if amount <= 0
      return false
    end
    true
  end
end
`,
		"lib/billing.ex": `defmodule Billing do
  def authorize(amount) do
    if amount <= 0 do
      false
    else
      settle(amount)
    end
  end

  defp settle(amount) do
    amount > 0
  end
end
`,
		"src/parser.zig": `const std = @import("std");

pub fn parseHeader(buf: []const u8) bool {
    if (buf.len < 4) {
        return false;
    }
    return checkMagic(buf);
}

fn checkMagic(buf: []const u8) bool {
    return buf[0] == 'Z';
}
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

	g, err := graph.BuildWithOptions(tmp, true)
	if err != nil {
		return err
	}
	if g.Index.TotalFiles != 11 {
		return fmt.Errorf("expected 11 files, got %d", g.Index.TotalFiles)
	}
	// Verify warm incremental cache reload preserves symbols and raw lines.
	gWarm, err := graph.BuildWithOptions(tmp, true)
	if err != nil || len(gWarm.Index.Symbols) != len(g.Index.Symbols) {
		return fmt.Errorf("warm cache reload mismatch")
	}
	_, _, _ = cache.Clear(tmp)

	ranked := g.QueryRank("VerifyToken", 10)
	pkt := slice.BuildSlice(g, "VerifyToken", ranked, 1200)
	if len(pkt.Focal) == 0 || pkt.Focal[0].Symbol.Name != "VerifyToken" {
		return fmt.Errorf("expected VerifyToken as top focal symbol")
	}
	if len(pkt.Neighbors) == 0 {
		return fmt.Errorf("expected caller/callee neighbors for VerifyToken")
	}

	// Verify Java/Kotlin call edge and JVM stack frame parsing.
	if len(g.SymbolsByNm["checkRole"]) == 0 || len(g.Callers[g.SymbolsByNm["checkRole"][0]]) == 0 {
		return fmt.Errorf("expected Kotlin Router.route calling Java AuthService.checkRole")
	}
	frames := g.ParseTrace("panic: bad token\n\t/srv/app/auth/token.go:9 +0x1a\n\tat app.AuthService.checkRole(AuthService.java:6)\n")
	if len(frames) != 2 {
		return fmt.Errorf("trace parser expected 2 frames (Go + JVM), got %d", len(frames))
	}

	// Verify diff review slicer.
	rawDiff := "--- a/auth/token.go\n+++ b/auth/token.go\n@@ -4,3 +4,4 @@ func VerifyToken\n func VerifyToken(raw string) bool {\n+\t// audit\n"
	dp := slice.BuildDiffPacket(g, "test-diff", rawDiff, 1600)
	if len(dp.Focal) == 0 || dp.Focal[0].Symbol.Name != "VerifyToken" {
		return fmt.Errorf("diff packet did not isolate VerifyToken")
	}

	chargeIDs := g.SymbolsByNm["charge_invoice"]
	imp := g.Impact(chargeIDs, 2)
	if len(imp.Uncovered) != 1 {
		return fmt.Errorf("expected charge_invoice flagged as uncovered complex symbol, got %d", len(imp.Uncovered))
	}
	mmd := slice.RenderImpactMermaid(imp)
	if !strings.Contains(mmd, "flowchart TD") || !strings.Contains(mmd, "charge_invoice") {
		return fmt.Errorf("mermaid impact output invalid: %s", mmd)
	}
	if len(g.SymbolsByNm["authorize"]) == 0 || len(g.SymbolsByNm["parseHeader"]) == 0 {
		return fmt.Errorf("expected Elixir authorize and Zig parseHeader symbols")
	}
	ezFrames := g.ParseTrace("lib/billing.ex:3: Billing.authorize/1\nsrc/parser.zig:5:9: 0x100 in parseHeader\n")
	if len(ezFrames) != 2 {
		return fmt.Errorf("expected 2 Elixir+Zig trace frames, got %d", len(ezFrames))
	}

	// Verify MCP JSON-RPC round-trip.
	var out bytes.Buffer
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"briefmap_map","arguments":{"budget":600}}}` + "\n")
	if err := mcp.Serve(tmp, version, in, &out); err != nil {
		return fmt.Errorf("mcp self-test failed: %w", err)
	}
	if !strings.Contains(out.String(), "briefmap_diff") || !strings.Contains(out.String(), "VerifyToken") {
		return fmt.Errorf("mcp output missing expected tools/symbols")
	}

	fmt.Printf("briefmap test: PASS (11 polyglot files incl. Elixir/Zig/Java/Kotlin/Ruby, incremental cache, diff slicer, Mermaid impact, trace, MCP round-trip)\n")
	return nil
}
