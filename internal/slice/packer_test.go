package slice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/graph"
)

func TestBuildSliceRespectsBudgetAndFormats(t *testing.T) {
	dir := t.TempDir()
	var big strings.Builder
	big.WriteString("package big\n\nfunc Target(x int) int {\n\tif x > 0 {\n\t\treturn helper(x)\n\t}\n\treturn 0\n}\n\nfunc helper(x int) int { return x + 1 }\n\n")
	for i := 0; i < 60; i++ {
		big.WriteString("// filler padding line to inflate full-file token baseline\n")
	}
	big.WriteString("func Unrelated() int { return 42 }\n")
	if err := os.WriteFile(filepath.Join(dir, "big.go"), []byte(big.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	caller := "package big\n\nfunc Entry(v int) int { return Target(v) }\n"
	if err := os.WriteFile(filepath.Join(dir, "entry.go"), []byte(caller), 0o644); err != nil {
		t.Fatal(err)
	}

	g, err := graph.Build(dir)
	if err != nil {
		t.Fatal(err)
	}
	ranked := g.QueryRank("Target", 10)
	pkt := BuildSlice(g, "Target", ranked, 600)
	if len(pkt.Focal) == 0 || pkt.Focal[0].Symbol.Name != "Target" {
		t.Fatalf("expected Target focal symbol, got %+v", pkt.Focal)
	}
	if pkt.SavedPct <= 0 {
		t.Fatalf("expected positive token savings, got full=%d slice=%d", pkt.FullFileTokens, pkt.SliceTokens)
	}
	if !strings.Contains(RenderXML(pkt), "<briefmap_slice") {
		t.Fatal("XML output missing root tag")
	}
	if !strings.Contains(RenderJSON(pkt), `"saved_pct"`) {
		t.Fatal("JSON output missing saved_pct")
	}
	skeleton, entries, toks := BuildRepoMap(g, 500)
	if len(entries) == 0 || toks == 0 || !strings.Contains(skeleton, "Target") {
		t.Fatalf("BuildRepoMap missing expected skeleton: %s", skeleton)
	}
}
