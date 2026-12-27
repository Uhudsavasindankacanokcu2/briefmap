package slice

import (
	"fmt"
	"strings"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/graph"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/model"
)

// RenderImpactMermaid renders an ImpactReport as a compact, safely quoted Mermaid flowchart TD.
func RenderImpactMermaid(rep graph.ImpactReport) string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")

	nodeID := make(map[string]string)
	byName := make(map[string]string)
	uncovered := make(map[string]bool)
	for _, u := range rep.Uncovered {
		uncovered[u.ID] = true
	}

	ensureNode := func(sym model.Symbol, tag string) string {
		if id, ok := nodeID[sym.ID]; ok {
			return id
		}
		id := fmt.Sprintf("n%d", len(nodeID))
		nodeID[sym.ID] = id
		if _, exists := byName[sym.Name]; !exists {
			byName[sym.Name] = id
		}
		label := fmt.Sprintf("%s (%s:%d)", sym.Name, sym.File, sym.StartLine)
		if tag != "" {
			label = fmt.Sprintf("[%s] %s", tag, label)
		}
		label = sanitizeMermaidLabel(label)
		fmt.Fprintf(&b, "  %s[\"%s\"]\n", id, label)
		return id
	}

	changedIDs := make([]string, 0, len(rep.Changed))
	for _, s := range rep.Changed {
		tag := "CHANGED"
		if uncovered[s.ID] {
			tag = "UNCOVERED"
		}
		changedIDs = append(changedIDs, ensureNode(s, tag))
	}

	seenEdge := make(map[string]bool)
	addEdge := func(from, to string) {
		if from == "" || to == "" || from == to {
			return
		}
		key := from + "->" + to
		if seenEdge[key] {
			return
		}
		seenEdge[key] = true
		fmt.Fprintf(&b, "  %s --> %s\n", from, to)
	}

	for _, c := range rep.Callers {
		cid := ensureNode(c.Symbol, fmt.Sprintf("hop %d", c.Depth))
		target := byName[c.Via]
		if target == "" && len(changedIDs) > 0 {
			target = changedIDs[0]
		}
		addEdge(cid, target)
	}

	for _, t := range rep.Tests {
		tid := ensureNode(t, "test")
		if len(changedIDs) > 0 {
			addEdge(tid, changedIDs[0])
		}
	}

	if len(changedIDs) > 0 {
		for _, s := range rep.Changed {
			id := nodeID[s.ID]
			if uncovered[s.ID] {
				fmt.Fprintf(&b, "  style %s fill:#7f1d1d,stroke:#ef4444,color:#fff\n", id)
			} else {
				fmt.Fprintf(&b, "  style %s fill:#1e3a8a,stroke:#60a5fa,color:#fff\n", id)
			}
		}
	}
	return b.String()
}

func sanitizeMermaidLabel(s string) string {
	s = strings.ReplaceAll(s, "\"", "'")
	s = strings.ReplaceAll(s, "<", "")
	s = strings.ReplaceAll(s, ">", "")
	return s
}
