package bench

import (
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/graph"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/model"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/slice"
)

// CaseResult holds measured metrics for one focal symbol benchmark case.
type CaseResult struct {
	Symbol         string  `json:"symbol"`
	File           string  `json:"file"`
	CallersTotal   int     `json:"callers_total"`
	CallersHit     int     `json:"callers_hit"`
	FullFileTokens int     `json:"full_file_tokens"`
	SliceTokens    int     `json:"slice_tokens"`
	SavedPct       float64 `json:"saved_pct"`
	LatencyMs      float64 `json:"latency_ms"`
}

// Report aggregates deterministic measurements across a repository.
type Report struct {
	Repo            string       `json:"repo"`
	TotalFiles      int          `json:"total_files"`
	TotalSymbols    int          `json:"total_symbols"`
	TotalTokens     int          `json:"total_tokens"`
	IndexMs         float64      `json:"index_ms"`
	WarmIndexMs     float64      `json:"warm_index_ms"`
	CasesRun        int          `json:"cases_run"`
	Budget          int          `json:"budget"`
	MedianFullToks  int          `json:"median_full_tokens"`
	MedianSliceToks int          `json:"median_slice_tokens"`
	MedianSavedPct  float64      `json:"median_saved_pct"`
	GeoMeanRatio    float64      `json:"geomean_slice_ratio"`
	CallerRecallPct float64      `json:"caller_recall_pct"`
	MedianSliceMs   float64      `json:"median_slice_ms"`
	Cases           []CaseResult `json:"cases,omitempty"`
}

// Run benchmarks briefmap slice against full-file reading on real symbols with callers.
func Run(root string, budget, maxCases int) (*Report, error) {
	if budget <= 0 {
		budget = 4000
	}
	if maxCases <= 0 {
		maxCases = 25
	}
	t0 := time.Now()
	g, err := graph.BuildWithOptions(root, false)
	if err != nil {
		return nil, err
	}
	indexMs := float64(time.Since(t0).Microseconds()) / 1000.0

	// Populate incremental cache then time a warm indexed pass.
	_, _ = graph.BuildWithOptions(root, true)
	tw := time.Now()
	_, _ = graph.BuildWithOptions(root, true)
	warmMs := float64(time.Since(tw).Microseconds()) / 1000.0

	// Pick non-test functions/methods with at least 1 non-test caller, ordered by caller fan-in.
	var cands []model.Symbol
	for i := range g.Index.Symbols {
		s := g.Index.Symbols[i]
		if s.IsTest || (s.Kind != model.KindFunc && s.Kind != model.KindMethod) {
			continue
		}
		if nonTestCallerCount(g, s.ID) > 0 {
			cands = append(cands, s)
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		ci := nonTestCallerCount(g, cands[i].ID)
		cj := nonTestCallerCount(g, cands[j].ID)
		if ci != cj {
			return ci > cj
		}
		return cands[i].ID < cands[j].ID
	})
	if len(cands) > maxCases {
		cands = cands[:maxCases]
	}

	absRoot, _ := filepath.Abs(root)
	rep := &Report{
		Repo:         filepath.Base(absRoot),
		TotalFiles:   g.Index.TotalFiles,
		TotalSymbols: len(g.Index.Symbols),
		TotalTokens:  g.Index.TotalTokens,
		IndexMs:      round2(indexMs),
		WarmIndexMs:  round2(warmMs),
		Budget:       budget,
	}

	var fullList, sliceList []int
	var savedList, latList []float64
	logRatioSum := 0.0
	ratioCount := 0
	totalCallers := 0
	hitCallers := 0

	for _, sym := range cands {
		q := sym.Name
		if sym.Receiver != "" {
			q = sym.Receiver + "." + sym.Name
		}
		ts := time.Now()
		ranked := g.QueryRank(q, 24)
		pkt := slice.BuildSlice(g, q, ranked, budget)
		latMs := float64(time.Since(ts).Microseconds()) / 1000.0

		// Measure 1-hop non-test caller representation in the packed slice.
		included := make(map[string]bool)
		for _, f := range pkt.Focal {
			included[f.Symbol.ID] = true
		}
		for _, n := range pkt.Neighbors {
			included[n.Symbol.ID] = true
		}
		cTotal := 0
		cHit := 0
		for _, cid := range g.Callers[sym.ID] {
			if cs := g.Index.SymbolByID[cid]; cs != nil && !cs.IsTest {
				cTotal++
				if included[cid] {
					cHit++
				}
			}
		}
		totalCallers += cTotal
		hitCallers += cHit

		fullList = append(fullList, pkt.FullFileTokens)
		sliceList = append(sliceList, pkt.SliceTokens)
		savedList = append(savedList, pkt.SavedPct)
		latList = append(latList, latMs)
		if pkt.FullFileTokens > 0 && pkt.SliceTokens > 0 {
			logRatioSum += math.Log(float64(pkt.SliceTokens) / float64(pkt.FullFileTokens))
			ratioCount++
		}

		rep.Cases = append(rep.Cases, CaseResult{
			Symbol:         q,
			File:           sym.File,
			CallersTotal:   cTotal,
			CallersHit:     cHit,
			FullFileTokens: pkt.FullFileTokens,
			SliceTokens:    pkt.SliceTokens,
			SavedPct:       round2(pkt.SavedPct),
			LatencyMs:      round2(latMs),
		})
	}

	rep.CasesRun = len(rep.Cases)
	if rep.CasesRun > 0 {
		rep.MedianFullToks = medianInt(fullList)
		rep.MedianSliceToks = medianInt(sliceList)
		rep.MedianSavedPct = round2(medianFloat(savedList))
		rep.MedianSliceMs = round2(medianFloat(latList))
		if ratioCount > 0 {
			rep.GeoMeanRatio = round2(math.Exp(logRatioSum / float64(ratioCount)))
		}
		if totalCallers > 0 {
			rep.CallerRecallPct = round2((float64(hitCallers) / float64(totalCallers)) * 100.0)
		}
	}
	return rep, nil
}

// RenderScoreboard prints a compact plain-ASCII empirical benchmark summary.
func RenderScoreboard(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  briefmap bench          %s · %d files · %d symbols · %d tokens\n\n",
		r.Repo, r.TotalFiles, r.TotalSymbols, r.TotalTokens)
	if r.CasesRun == 0 {
		b.WriteString("  No multi-caller symbols found to benchmark.\n")
		return b.String()
	}
	slicePct := 100.0 - r.MedianSavedPct
	if slicePct < 0 {
		slicePct = 0
	}
	filled := int(math.Round(slicePct / 5.0))
	if filled > 20 {
		filled = 20
	}
	if filled < 1 {
		filled = 1
	}
	bar := strings.Repeat("█", filled) + strings.Repeat("·", 20-filled)
	fmt.Fprintf(&b, "  Full touched files      ████████████████████  100%%  (%d tok median)\n", r.MedianFullToks)
	fmt.Fprintf(&b, "  briefmap slice          %s  %3.0f%%  (%d tok median, -%.1f%%)\n",
		bar, slicePct, r.MedianSliceToks, r.MedianSavedPct)
	fmt.Fprintf(&b, "  1-hop caller recall     %.1f%%  (%d focal cases @ budget %d)\n",
		r.CallerRecallPct, r.CasesRun, r.Budget)
	fmt.Fprintf(&b, "  Index / slice latency   %.1f ms cold · %.1f ms warm · %.2f ms median slice\n",
		r.IndexMs, r.WarmIndexMs, r.MedianSliceMs)
	return b.String()
}

func nonTestCallerCount(g *graph.Graph, id string) int {
	n := 0
	for _, cid := range g.Callers[id] {
		if s := g.Index.SymbolByID[cid]; s != nil && !s.IsTest {
			n++
		}
	}
	return n
}

func medianInt(v []int) int {
	cp := append([]int(nil), v...)
	sort.Ints(cp)
	return cp[len(cp)/2]
}

func medianFloat(v []float64) float64 {
	cp := append([]float64(nil), v...)
	sort.Float64s(cp)
	return cp[len(cp)/2]
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
