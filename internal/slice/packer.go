package slice

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/graph"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/model"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/scanner"
)

// Packet is a token-budgeted context slice with exact savings telemetry.
type Packet struct {
	Query           string          `json:"query"`
	Budget          int             `json:"budget"`
	SliceTokens     int             `json:"slice_tokens"`
	FullFileTokens  int             `json:"full_file_tokens"`
	SavedTokens     int             `json:"saved_tokens"`
	SavedPct        float64         `json:"saved_pct"`
	Focal           []FocalBlock    `json:"focal"`
	Neighbors       []NeighborEntry `json:"neighbors"`
	Tests           []NeighborEntry `json:"tests"`
	RunHints        []string        `json:"run_hints,omitempty"`
	TouchedFiles    []string        `json:"touched_files"`
}

// FocalBlock carries full numbered source lines for a primary symbol.
type FocalBlock struct {
	Symbol model.Symbol `json:"symbol"`
	Reason string       `json:"reason"`
	Code   string       `json:"code"`
	Tokens int          `json:"tokens"`
}

// NeighborEntry carries a compact signature + call-site preview for a caller, callee, or test.
type NeighborEntry struct {
	Symbol   model.Symbol `json:"symbol"`
	Relation string       `json:"relation"`
	CallLine string       `json:"call_line,omitempty"`
	Tokens   int          `json:"tokens"`
}

// MapEntry is one ranked skeleton entry produced by briefmap map.
type MapEntry struct {
	File    string         `json:"file"`
	Tokens  int            `json:"tokens"`
	Symbols []model.Symbol `json:"symbols"`
}

// BuildSlice packs focal symbols, 1-hop callers/callees, and covering tests inside budget tokens.
func BuildSlice(g *graph.Graph, query string, ranked []graph.RankedSymbol, budget int) Packet {
	if budget <= 0 {
		budget = 4000
	}
	pkt := Packet{
		Query:  query,
		Budget: budget,
	}
	if len(ranked) == 0 {
		return pkt
	}

	focalBudget := int(float64(budget) * 0.65)
	neighborBudget := int(float64(budget) * 0.25)
	used := 60 // header overhead

	focalSet := make(map[string]bool)
	touchedFiles := make(map[string]bool)

	// 1. Pack focal symbol bodies within focalBudget.
	for _, r := range ranked {
		if len(pkt.Focal) >= 6 {
			break
		}
		if r.Symbol.IsTest && len(pkt.Focal) > 0 {
			continue
		}
		if len(pkt.Focal) > 0 && (strings.HasPrefix(r.Reason, "caller of ") || strings.HasPrefix(r.Reason, "called by ")) {
			continue
		}
		if len(pkt.Focal) > 0 && (pkt.Focal[0].Reason == "exact symbol match" || pkt.Focal[0].Reason == "file:line anchor") && r.Reason != "exact symbol match" && r.Reason != "file:line anchor" {
			continue
		}
		code := formatNumberedSource(g.Index.FileByPath[r.Symbol.File], r.Symbol.StartLine, r.Symbol.EndLine, 120)
		toks := scanner.EstimateTokens(code) + 18
		if len(pkt.Focal) > 0 && used+toks > focalBudget {
			continue
		}
		if len(pkt.Focal) == 0 && used+toks > budget-150 {
			// Truncate very large single symbol cleanly to stay within budget.
			maxLines := (budget - 200) / 12
			if maxLines < 20 {
				maxLines = 20
			}
			code = formatNumberedSource(g.Index.FileByPath[r.Symbol.File], r.Symbol.StartLine, r.Symbol.EndLine, maxLines)
			toks = scanner.EstimateTokens(code) + 18
		}
		pkt.Focal = append(pkt.Focal, FocalBlock{
			Symbol: r.Symbol,
			Reason: r.Reason,
			Code:   code,
			Tokens: toks,
		})
		focalSet[r.Symbol.ID] = true
		touchedFiles[r.Symbol.File] = true
		used += toks
	}

	// 2. Pack direct callers & callees as compact signature + call-site ring.
	neighborSeen := make(map[string]bool)
	testSeen := make(map[string]bool)
	testFiles := make(map[string]bool)
	neighborUsed := 0

	addNeighbor := func(sym *model.Symbol, rel, targetName string) {
		if sym == nil || focalSet[sym.ID] {
			return
		}
		if sym.IsTest {
			if testSeen[sym.ID] {
				return
			}
			testSeen[sym.ID] = true
			testFiles[sym.File] = true
			toks := scanner.EstimateTokens(sym.Signature) + 14
			if used+toks <= budget {
				pkt.Tests = append(pkt.Tests, NeighborEntry{
					Symbol:   *sym,
					Relation: rel,
					Tokens:   toks,
				})
				used += toks
			}
			return
		}
		if neighborSeen[sym.ID] {
			return
		}
		neighborSeen[sym.ID] = true
		touchedFiles[sym.File] = true
		callLine := findCallLine(g.Index.FileByPath[sym.File], sym.StartLine, sym.EndLine, targetName)
		toks := scanner.EstimateTokens(sym.Signature+" "+callLine) + 16
		if neighborUsed+toks > neighborBudget && used+toks > budget-120 {
			return
		}
		if used+toks > budget-80 {
			return
		}
		pkt.Neighbors = append(pkt.Neighbors, NeighborEntry{
			Symbol:   *sym,
			Relation: rel,
			CallLine: callLine,
			Tokens:   toks,
		})
		neighborUsed += toks
		used += toks
	}

	for _, fb := range pkt.Focal {
		for _, cid := range g.Callers[fb.Symbol.ID] {
			addNeighbor(g.Index.SymbolByID[cid], "caller of "+fb.Symbol.Name, fb.Symbol.Name)
		}
		for _, kid := range g.Callees[fb.Symbol.ID] {
			addNeighbor(g.Index.SymbolByID[kid], "called by "+fb.Symbol.Name, "")
		}
		if fn := g.Index.FileByPath[fb.Symbol.File]; fn != nil {
			for _, tf := range fn.PairedTests {
				testFiles[tf] = true
				if tnode := g.Index.FileByPath[tf]; tnode != nil {
					for i := range tnode.Symbols {
						if tnode.Symbols[i].IsTest && len(pkt.Tests) < 8 {
							addNeighbor(&tnode.Symbols[i], "paired test", "")
						}
					}
				}
			}
		}
	}

	// Naive baseline: reading every file containing focal + 1-hop caller/callee symbols in full.
	fullTokens := 0
	for p := range touchedFiles {
		pkt.TouchedFiles = append(pkt.TouchedFiles, p)
		if fn := g.Index.FileByPath[p]; fn != nil {
			fullTokens += fn.Tokens
		}
	}
	sort.Strings(pkt.TouchedFiles)

	tfList := make([]string, 0, len(testFiles))
	for tf := range testFiles {
		tfList = append(tfList, tf)
	}
	sort.Strings(tfList)
	pkt.RunHints = graph.BuildTestHints(tfList)

	rendered := RenderMarkdown(pkt)
	pkt.SliceTokens = scanner.EstimateTokens(rendered)
	pkt.FullFileTokens = fullTokens
	if fullTokens > 0 {
		pkt.SavedTokens = fullTokens - pkt.SliceTokens
		if pkt.SavedTokens < 0 {
			pkt.SavedTokens = 0
		}
		pkt.SavedPct = (float64(pkt.SavedTokens) / float64(fullTokens)) * 100.0
	}
	return pkt
}

// RenderMarkdown formats a slice packet for humans and LLM agents.
func RenderMarkdown(pkt Packet) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# briefmap slice: %s\n", pkt.Query)
	fmt.Fprintf(&b, "> %d slice tokens vs %d full-file tokens across %d files (-%.1f%% context) · %d focal, %d neighbors, %d tests\n\n",
		pkt.SliceTokens, pkt.FullFileTokens, len(pkt.TouchedFiles), pkt.SavedPct,
		len(pkt.Focal), len(pkt.Neighbors), len(pkt.Tests))

	if len(pkt.Focal) > 0 {
		b.WriteString("## Focal Symbols\n\n")
		for _, f := range pkt.Focal {
			fmt.Fprintf(&b, "### `%s` (`%s:%d-%d`) — %s\n",
				qualName(f.Symbol), f.Symbol.File, f.Symbol.StartLine, f.Symbol.EndLine, f.Reason)
			if f.Symbol.Doc != "" {
				fmt.Fprintf(&b, "// %s\n", f.Symbol.Doc)
			}
			fmt.Fprintf(&b, "```%s\n%s\n```\n\n", f.Symbol.Lang, f.Code)
		}
	}

	if len(pkt.Neighbors) > 0 {
		b.WriteString("## Direct Callers & Callees (Signatures)\n\n")
		for _, n := range pkt.Neighbors {
			fmt.Fprintf(&b, "- `%s:%d` `%s` (%s)", n.Symbol.File, n.Symbol.StartLine, n.Symbol.Signature, n.Relation)
			if n.CallLine != "" {
				fmt.Fprintf(&b, " -> `%s`", n.CallLine)
			}
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}

	if len(pkt.Tests) > 0 || len(pkt.RunHints) > 0 {
		b.WriteString("## Covering Tests\n\n")
		for _, t := range pkt.Tests {
			fmt.Fprintf(&b, "- `%s:%d` `%s`\n", t.Symbol.File, t.Symbol.StartLine, t.Symbol.Name)
		}
		for _, hint := range pkt.RunHints {
			fmt.Fprintf(&b, "- Run: `%s`\n", hint)
		}
	}
	return b.String()
}

// RenderXML formats a slice packet in structured XML tags suited to Claude/Codex prompts.
func RenderXML(pkt Packet) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<briefmap_slice query=%q slice_tokens=\"%d\" full_file_tokens=\"%d\" saved_pct=\"%.1f\">\n",
		pkt.Query, pkt.SliceTokens, pkt.FullFileTokens, pkt.SavedPct)
	for _, f := range pkt.Focal {
		fmt.Fprintf(&b, "  <focal symbol=%q file=%q lines=\"%d-%d\" reason=%q>\n%s\n  </focal>\n",
			qualName(f.Symbol), f.Symbol.File, f.Symbol.StartLine, f.Symbol.EndLine, f.Reason, f.Code)
	}
	for _, n := range pkt.Neighbors {
		fmt.Fprintf(&b, "  <neighbor file=%q line=\"%d\" relation=%q signature=%q call_site=%q />\n",
			n.Symbol.File, n.Symbol.StartLine, n.Relation, n.Symbol.Signature, n.CallLine)
	}
	for _, h := range pkt.RunHints {
		fmt.Fprintf(&b, "  <verify_cmd>%s</verify_cmd>\n", h)
	}
	b.WriteString("</briefmap_slice>\n")
	return b.String()
}

// RenderJSON serializes a slice packet cleanly.
func RenderJSON(pkt Packet) string {
	data, _ := json.MarshalIndent(pkt, "", "  ")
	return string(data) + "\n"
}

// BuildRepoMap creates a PageRank-weighted architectural skeleton inside budget tokens.
func BuildRepoMap(g *graph.Graph, budget int) (string, []MapEntry, int) {
	if budget <= 0 {
		budget = 2000
	}
	ranked := g.TopByPageRank(0)
	byFile := make(map[string][]model.Symbol)
	fileScore := make(map[string]float64)

	used := 40
	for _, r := range ranked {
		lineEst := scanner.EstimateTokens(r.Symbol.Signature) + 10
		if used+lineEst > budget {
			continue
		}
		byFile[r.Symbol.File] = append(byFile[r.Symbol.File], r.Symbol)
		if r.Score > fileScore[r.Symbol.File] {
			fileScore[r.Symbol.File] = r.Score
		}
		used += lineEst
	}

	entries := make([]MapEntry, 0, len(byFile))
	for file, syms := range byFile {
		sort.Slice(syms, func(i, j int) bool {
			return syms[i].StartLine < syms[j].StartLine
		})
		toks := 0
		if fn := g.Index.FileByPath[file]; fn != nil {
			toks = fn.Tokens
		}
		entries = append(entries, MapEntry{File: file, Tokens: toks, Symbols: syms})
	}
	sort.Slice(entries, func(i, j int) bool {
		if fileScore[entries[i].File] != fileScore[entries[j].File] {
			return fileScore[entries[i].File] > fileScore[entries[j].File]
		}
		return entries[i].File < entries[j].File
	})

	var b strings.Builder
	fmt.Fprintf(&b, "# briefmap repo skeleton (%d files, %d total tokens -> budget %d)\n\n",
		g.Index.TotalFiles, g.Index.TotalTokens, budget)
	for _, e := range entries {
		fmt.Fprintf(&b, "## %s (%d tokens)\n", e.File, e.Tokens)
		for _, s := range e.Symbols {
			fmt.Fprintf(&b, "  L%d: %s\n", s.StartLine, s.Signature)
		}
	}
	text := b.String()
	return text, entries, scanner.EstimateTokens(text)
}

func formatNumberedSource(fn *model.FileNode, start, end, maxLines int) string {
	if fn == nil || len(fn.RawLines) == 0 {
		return ""
	}
	if start < 1 {
		start = 1
	}
	if end > len(fn.RawLines) {
		end = len(fn.RawLines)
	}
	truncated := false
	if maxLines > 0 && end-start+1 > maxLines {
		end = start + maxLines - 1
		truncated = true
	}
	var b strings.Builder
	for ln := start; ln <= end; ln++ {
		fmt.Fprintf(&b, "%4d | %s\n", ln, fn.RawLines[ln-1])
	}
	if truncated {
		fmt.Fprintf(&b, "     | ... (truncated to stay within token budget)\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func findCallLine(fn *model.FileNode, start, end int, target string) string {
	if fn == nil || target == "" {
		return ""
	}
	if start < 1 {
		start = 1
	}
	if end > len(fn.RawLines) {
		end = len(fn.RawLines)
	}
	needle := target + "("
	for ln := start; ln <= end; ln++ {
		line := strings.TrimSpace(fn.RawLines[ln-1])
		if strings.Contains(line, needle) {
			if len(line) > 96 {
				line = line[:93] + "..."
			}
			return fmt.Sprintf("L%d: %s", ln, line)
		}
	}
	return ""
}

func qualName(s model.Symbol) string {
	if s.Receiver != "" {
		return s.Receiver + "." + s.Name
	}
	return s.Name
}
