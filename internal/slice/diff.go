package slice

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/graph"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/model"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/scanner"
)

// DiffPacket packages changed diff hunks, enclosing focal symbols, 1-hop callers,
// uncovered complex-branch alerts, and test commands inside a token budget.
type DiffPacket struct {
	Packet
	DiffHunks string         `json:"diff_hunks,omitempty"`
	Uncovered []model.Symbol `json:"uncovered,omitempty"`
}

var (
	reUnifiedFile = regexp.MustCompile(`^\+\+\+ b/(.+)$`)
	reUnifiedHunk = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)
)

// BuildDiffPacket turns raw `git diff --unified=2` output into a review-ready slice.
func BuildDiffPacket(g *graph.Graph, label, rawDiff string, budget int) DiffPacket {
	if budget <= 0 {
		budget = 4000
	}
	var seedIDs []string
	seen := make(map[string]bool)
	curFile := ""

	for _, line := range strings.Split(rawDiff, "\n") {
		if m := reUnifiedFile.FindStringSubmatch(line); m != nil {
			curFile = filepath.ToSlash(m[1])
			continue
		}
		if curFile == "" {
			continue
		}
		if m := reUnifiedHunk.FindStringSubmatch(line); m != nil {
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
					seedIDs = append(seedIDs, sym.ID)
				}
			}
		}
	}

	var ranked []graph.RankedSymbol
	for i, id := range seedIDs {
		if sym := g.Index.SymbolByID[id]; sym != nil {
			ranked = append(ranked, graph.RankedSymbol{
				Symbol: *sym,
				Score:  float64(100 - i),
				Reason: "modified in diff",
			})
		}
	}

	// Reserve up to 25% of budget for the raw diff hunks themselves.
	hunkBudget := budget / 4
	trimmedDiff := truncateDiffToTokens(rawDiff, hunkBudget)
	sliceBudget := budget - scanner.EstimateTokens(trimmedDiff)
	if sliceBudget < 600 {
		sliceBudget = 600
	}

	pkt := BuildSlice(g, label, ranked, sliceBudget)
	imp := g.Impact(seedIDs, 2)
	if len(imp.RunHints) > 0 && len(pkt.RunHints) == 0 {
		pkt.RunHints = imp.RunHints
	}
	return DiffPacket{
		Packet:    pkt,
		DiffHunks: trimmedDiff,
		Uncovered: imp.Uncovered,
	}
}

// RenderDiffMarkdown renders a diff review packet for humans and code-review agents.
func RenderDiffMarkdown(dp DiffPacket) string {
	var b strings.Builder
	b.WriteString(RenderMarkdown(dp.Packet))
	if len(dp.Uncovered) > 0 {
		b.WriteString("\n## Uncovered Complex Changes\n\n")
		for _, u := range dp.Uncovered {
			fmt.Fprintf(&b, "- `%s:%d` `%s` (branches=%d, no covering test found)\n",
				u.File, u.StartLine, u.Signature, u.Branches)
		}
	}
	if strings.TrimSpace(dp.DiffHunks) != "" {
		b.WriteString("\n## Diff Hunks\n\n```diff\n")
		b.WriteString(dp.DiffHunks)
		if !strings.HasSuffix(dp.DiffHunks, "\n") {
			b.WriteByte('\n')
		}
		b.WriteString("```\n")
	}
	return b.String()
}

func truncateDiffToTokens(raw string, maxTokens int) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	lines := strings.Split(raw, "\n")
	var b strings.Builder
	used := 0
	for _, l := range lines {
		t := scanner.EstimateTokens(l) + 1
		if used+t > maxTokens {
			b.WriteString("... (diff truncated to fit budget)\n")
			break
		}
		b.WriteString(l)
		b.WriteByte('\n')
		used += t
	}
	return strings.TrimRight(b.String(), "\n")
}
