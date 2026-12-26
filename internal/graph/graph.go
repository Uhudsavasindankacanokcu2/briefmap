package graph

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/cache"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/model"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/parser"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/scanner"
)

// Graph holds the indexed repository and resolved directed call edges.
type Graph struct {
	Index       *model.RepoIndex
	Callees     map[string][]string // symID -> callee symIDs
	Callers     map[string][]string // symID -> caller symIDs
	SymbolsByNm map[string][]string // symbol name -> symIDs
	PageRank    map[string]float64
}

// RankedSymbol pairs a symbol with its relevance score and match reason.
type RankedSymbol struct {
	Symbol model.Symbol `json:"symbol"`
	Score  float64      `json:"score"`
	Reason string       `json:"reason"`
}

// ImpactHop represents one impacted caller at a given call distance.
type ImpactHop struct {
	Symbol model.Symbol `json:"symbol"`
	Depth  int          `json:"depth"`
	Via    string       `json:"via"`
}

// ImpactReport summarizes blast radius and test coverage for a diff or symbol set.
type ImpactReport struct {
	Changed   []model.Symbol `json:"changed"`
	Callers   []ImpactHop    `json:"callers"`
	Tests     []model.Symbol `json:"tests"`
	TestFiles []string       `json:"test_files"`
	Uncovered []model.Symbol `json:"uncovered"`
	RunHints  []string       `json:"run_hints"`
}

// Build scans, parses, and links all supported source files under root (using
// the incremental mtime/size cache unless BRIEFMAP_NO_CACHE=1).
func Build(root string) (*Graph, error) {
	return BuildWithOptions(root, os.Getenv("BRIEFMAP_NO_CACHE") != "1")
}

// BuildWithOptions scans and indexes root with explicit incremental cache control.
func BuildWithOptions(root string, useCache bool) (*Graph, error) {
	scanned, err := scanner.Walk(root)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(scanned))
	for i, sf := range scanned {
		paths[i] = sf.RelPath
	}
	testPairs := scanner.PairTests(paths)

	var st *cache.Store
	var cachePath string
	cacheDirty := false
	newEntries := make(map[string]cache.Entry, len(scanned))
	if useCache {
		st, cachePath = cache.Load(root)
	}

	idx := &model.RepoIndex{
		Root:       root,
		Files:      make([]model.FileNode, 0, len(scanned)),
		FileByPath: make(map[string]*model.FileNode, len(scanned)),
		SymbolByID: make(map[string]*model.Symbol),
	}

	for _, sf := range scanned {
		var fn model.FileNode
		hit := false
		if useCache && st != nil {
			if ce, ok := st.Entries[sf.RelPath]; ok && ce.ModTimeNano == sf.ModTimeNano && ce.Bytes == len(sf.Data) && ce.Lang == sf.Lang {
				syms := make([]model.Symbol, len(ce.Symbols))
				copy(syms, ce.Symbols)
				fn = model.FileNode{
					Path:     sf.RelPath,
					Lang:     ce.Lang,
					Lines:    len(sf.Lines),
					Bytes:    ce.Bytes,
					Tokens:   ce.Tokens,
					Imports:  ce.Imports,
					IsTest:   ce.IsTest,
					Symbols:  syms,
					RawLines: sf.Lines,
				}
				hit = true
			}
		}
		if !hit {
			fn = parser.ParseFile(sf)
			cacheDirty = true
		}
		fn.PairedTests = testPairs[fn.Path]
		if useCache {
			newEntries[fn.Path] = cache.Entry{
				ModTimeNano: sf.ModTimeNano,
				Bytes:       fn.Bytes,
				Lang:        fn.Lang,
				IsTest:      fn.IsTest,
				Tokens:      fn.Tokens,
				Imports:     fn.Imports,
				Symbols:     fn.Symbols,
			}
		}
		idx.Files = append(idx.Files, fn)
		idx.TotalFiles++
		idx.TotalLines += fn.Lines
		idx.TotalTokens += fn.Tokens
	}
	if useCache && cachePath != "" && (cacheDirty || (st != nil && len(st.Entries) != len(newEntries))) {
		_ = cache.Save(cachePath, &cache.Store{Root: root, Entries: newEntries})
	}

	g := &Graph{
		Index:       idx,
		Callees:     make(map[string][]string),
		Callers:     make(map[string][]string),
		SymbolsByNm: make(map[string][]string),
		PageRank:    make(map[string]float64),
	}

	for i := range idx.Files {
		fn := &idx.Files[i]
		idx.FileByPath[fn.Path] = fn
		for j := range fn.Symbols {
			sym := &fn.Symbols[j]
			idx.Symbols = append(idx.Symbols, *sym)
		}
	}
	for i := range idx.Symbols {
		sym := &idx.Symbols[i]
		idx.SymbolByID[sym.ID] = sym
		g.SymbolsByNm[sym.Name] = append(g.SymbolsByNm[sym.Name], sym.ID)
	}

	g.resolveEdges()
	g.computePageRank()
	for i := range idx.Symbols {
		idx.Symbols[i].PageRank = g.PageRank[idx.Symbols[i].ID]
	}
	return g, nil
}

func (g *Graph) resolveEdges() {
	for i := range g.Index.Symbols {
		caller := &g.Index.Symbols[i]
		callerFile := g.Index.FileByPath[caller.File]
		seenTarget := make(map[string]bool)

		for _, callName := range caller.Calls {
			cands := g.SymbolsByNm[callName]
			if len(cands) == 0 {
				continue
			}
			targets := g.pickTargets(caller, callerFile, cands)
			for _, tid := range targets {
				if tid == caller.ID || seenTarget[tid] {
					continue
				}
				seenTarget[tid] = true
				g.Callees[caller.ID] = append(g.Callees[caller.ID], tid)
				g.Callers[tid] = append(g.Callers[tid], caller.ID)
			}
		}
	}
	for id := range g.Callees {
		sort.Strings(g.Callees[id])
	}
	for id := range g.Callers {
		sort.Strings(g.Callers[id])
	}
}

func (g *Graph) pickTargets(caller *model.Symbol, callerFile *model.FileNode, cands []string) []string {
	if len(cands) == 1 {
		return cands
	}
	// 1. Same file match wins first.
	var sameFile []string
	for _, cid := range cands {
		if sym := g.Index.SymbolByID[cid]; sym != nil && sym.File == caller.File {
			sameFile = append(sameFile, cid)
		}
	}
	if len(sameFile) > 0 {
		return sameFile
	}
	// 2. Same directory (same package) match.
	callerDir := filepath.ToSlash(filepath.Dir(caller.File))
	var sameDir []string
	for _, cid := range cands {
		if sym := g.Index.SymbolByID[cid]; sym != nil && filepath.ToSlash(filepath.Dir(sym.File)) == callerDir {
			sameDir = append(sameDir, cid)
		}
	}
	if len(sameDir) > 0 {
		return sameDir
	}
	// 3. Imported path suffix match.
	if callerFile != nil && len(callerFile.Imports) > 0 {
		var imported []string
		for _, cid := range cands {
			sym := g.Index.SymbolByID[cid]
			if sym == nil {
				continue
			}
			symDir := filepath.ToSlash(filepath.Dir(sym.File))
			symStem := strings.TrimSuffix(filepath.Base(sym.File), filepath.Ext(sym.File))
			for _, imp := range callerFile.Imports {
				norm := strings.ReplaceAll(imp, "::", "/")
				if (symDir != "." && strings.HasSuffix(norm, symDir)) || strings.HasSuffix(norm, "/"+symStem) || norm == symStem {
					imported = append(imported, cid)
					break
				}
			}
		}
		if len(imported) > 0 {
			return imported
		}
	}
	// 4. Exported non-test definitions (bounded to avoid generic name explosion like "String"/"Close").
	var exported []string
	for _, cid := range cands {
		if sym := g.Index.SymbolByID[cid]; sym != nil && sym.Exported && !sym.IsTest {
			exported = append(exported, cid)
		}
	}
	if len(exported) > 0 && len(exported) <= 3 {
		return exported
	}
	return nil
}

func (g *Graph) computePageRank() {
	n := len(g.Index.Symbols)
	if n == 0 {
		return
	}
	const damping = 0.85
	base := (1.0 - damping) / float64(n)
	pr := make(map[string]float64, n)
	next := make(map[string]float64, n)
	initVal := 1.0 / float64(n)
	for i := range g.Index.Symbols {
		pr[g.Index.Symbols[i].ID] = initVal
	}

	for iter := 0; iter < 20; iter++ {
		for i := range g.Index.Symbols {
			next[g.Index.Symbols[i].ID] = base
		}
		for i := range g.Index.Symbols {
			id := g.Index.Symbols[i].ID
			outs := g.Callees[id]
			if len(outs) == 0 {
				continue
			}
			share := damping * pr[id] / float64(len(outs))
			for _, dst := range outs {
				next[dst] += share
			}
		}
		for id, v := range next {
			pr[id] = v
		}
	}
	g.PageRank = pr
}

// SymbolAtLine returns the innermost symbol containing 1-based line in relPath.
func (g *Graph) SymbolAtLine(relPath string, line int) *model.Symbol {
	relPath = filepath.ToSlash(strings.TrimPrefix(relPath, "./"))
	fn := g.Index.FileByPath[relPath]
	if fn == nil {
		// Suffix fallback for absolute paths from stack traces.
		for p, node := range g.Index.FileByPath {
			if strings.HasSuffix(relPath, "/"+p) || relPath == p {
				fn = node
				break
			}
		}
	}
	if fn == nil {
		return nil
	}
	var best *model.Symbol
	bestSpan := math.MaxInt
	for i := range fn.Symbols {
		s := &fn.Symbols[i]
		if line >= s.StartLine && line <= s.EndLine {
			span := s.EndLine - s.StartLine
			if span < bestSpan {
				bestSpan = span
				best = g.Index.SymbolByID[s.ID]
			}
		}
	}
	return best
}

// QueryRank ranks symbols against a natural-language query, symbol name, or file:line anchor.
func (g *Graph) QueryRank(query string, limit int) []RankedSymbol {
	q := strings.TrimSpace(query)
	if q == "" {
		return g.TopByPageRank(limit)
	}

	// Check direct file:line anchor first.
	if filePart, linePart, ok := splitFileLine(q); ok {
		if ln, err := strconv.Atoi(linePart); err == nil {
			if sym := g.SymbolAtLine(filePart, ln); sym != nil {
				return g.expandFromSeeds([]RankedSymbol{{Symbol: *sym, Score: 100.0, Reason: "file:line anchor"}}, limit)
			}
		}
	}

	qTokens := TokenizeTerms(q)
	if len(qTokens) == 0 {
		return g.TopByPageRank(limit)
	}

	// Document frequency for BM25-style IDF weighting.
	df := make(map[string]int, len(qTokens))
	symTerms := make([]map[string]int, len(g.Index.Symbols))
	totalTerms := 0
	for i := range g.Index.Symbols {
		s := &g.Index.Symbols[i]
		bag := make(map[string]int)
		addTerms(bag, s.Name, 4)
		addTerms(bag, s.Receiver, 2)
		addTerms(bag, s.File, 2)
		addTerms(bag, s.Signature, 2)
		addTerms(bag, s.Doc, 1)
		symTerms[i] = bag
		for t := range bag {
			totalTerms += bag[t]
		}
		for _, qt := range qTokens {
			if bag[qt] > 0 {
				df[qt]++
			}
		}
	}
	avgLen := 1.0
	if len(g.Index.Symbols) > 0 {
		avgLen = math.Max(1.0, float64(totalTerms)/float64(len(g.Index.Symbols)))
	}
	numDocs := float64(len(g.Index.Symbols))

	scores := make(map[string]float64)
	reasons := make(map[string]string)
	qLower := strings.ToLower(q)

	for i := range g.Index.Symbols {
		s := &g.Index.Symbols[i]
		score := 0.0
		reason := ""

		nameLower := strings.ToLower(s.Name)
		qualLower := strings.ToLower(s.Receiver + "." + s.Name)
		switch {
		case nameLower == qLower || qualLower == qLower:
			score += 60.0
			reason = "exact symbol match"
		case strings.Contains(nameLower, qLower) && len(qLower) >= 3:
			score += 22.0
			reason = "symbol substring match"
		case strings.HasSuffix(strings.ToLower(s.File), qLower) && strings.Contains(qLower, "."):
			score += 25.0
			reason = "file match"
		}

		docLen := 0
		for _, c := range symTerms[i] {
			docLen += c
		}
		bm25 := 0.0
		matched := 0
		for _, qt := range qTokens {
			tf := float64(symTerms[i][qt])
			if tf == 0 {
				continue
			}
			matched++
			idf := math.Log(1.0 + (numDocs-float64(df[qt])+0.5)/(float64(df[qt])+0.5))
			k1 := 1.5
			b := 0.75
			bm25 += idf * ((tf * (k1 + 1.0)) / (tf + k1*(1.0-b+b*(float64(docLen)/avgLen))))
		}
		if matched > 0 {
			score += bm25 * 4.0
			if matched == len(qTokens) && len(qTokens) > 1 {
				score += 10.0
			}
			if reason == "" {
				reason = "term match"
			}
		}

		if score > 0 {
			// Mild centrality & non-test preference.
			score += g.PageRank[s.ID] * 40.0
			if s.IsTest {
				score *= 0.45
			}
			if s.Exported {
				score *= 1.08
			}
			scores[s.ID] = score
			reasons[s.ID] = reason
		}
	}

	var seeds []RankedSymbol
	for id, sc := range scores {
		seeds = append(seeds, RankedSymbol{
			Symbol: *g.Index.SymbolByID[id],
			Score:  sc,
			Reason: reasons[id],
		})
	}
	sort.Slice(seeds, func(i, j int) bool {
		if seeds[i].Score != seeds[j].Score {
			return seeds[i].Score > seeds[j].Score
		}
		return seeds[i].Symbol.ID < seeds[j].Symbol.ID
	})
	if len(seeds) == 0 {
		return g.TopByPageRank(limit)
	}
	return g.expandFromSeeds(seeds, limit)
}

func (g *Graph) expandFromSeeds(seeds []RankedSymbol, limit int) []RankedSymbol {
	combined := make(map[string]float64, len(seeds)*3)
	reasons := make(map[string]string, len(seeds)*3)

	topSeeds := seeds
	if len(topSeeds) > 10 {
		topSeeds = topSeeds[:10]
	}
	for _, s := range seeds {
		combined[s.Symbol.ID] = s.Score
		reasons[s.Symbol.ID] = s.Reason
	}
	// Personalized graph boost to 1-hop callers and callees of top seeds.
	for _, s := range topSeeds {
		for _, cid := range g.Callers[s.Symbol.ID] {
			boost := s.Score * 0.35
			if sym := g.Index.SymbolByID[cid]; sym != nil && sym.IsTest {
				boost *= 0.5
			}
			combined[cid] += boost
			if reasons[cid] == "" {
				reasons[cid] = "caller of " + s.Symbol.Name
			}
		}
		for _, kid := range g.Callees[s.Symbol.ID] {
			combined[kid] += s.Score * 0.30
			if reasons[kid] == "" {
				reasons[kid] = "called by " + s.Symbol.Name
			}
		}
	}

	out := make([]RankedSymbol, 0, len(combined))
	for id, sc := range combined {
		sym := g.Index.SymbolByID[id]
		if sym == nil {
			continue
		}
		out = append(out, RankedSymbol{
			Symbol: *sym,
			Score:  sc,
			Reason: reasons[id],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Symbol.ID < out[j].Symbol.ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// TopByPageRank returns the highest-centrality non-test symbols in the repository.
func (g *Graph) TopByPageRank(limit int) []RankedSymbol {
	var out []RankedSymbol
	for i := range g.Index.Symbols {
		s := g.Index.Symbols[i]
		if s.IsTest {
			continue
		}
		sc := g.PageRank[s.ID]*100.0 + float64(len(g.Callers[s.ID]))*2.0
		if s.Exported {
			sc += 1.0
		}
		out = append(out, RankedSymbol{Symbol: s, Score: sc, Reason: "structural hub"})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Symbol.ID < out[j].Symbol.ID
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Impact computes transitive reverse callers, covering tests, and uncovered branches
// for a set of seed symbol IDs up to maxDepth hops.
func (g *Graph) Impact(seedIDs []string, maxDepth int) ImpactReport {
	if maxDepth <= 0 {
		maxDepth = 2
	}
	report := ImpactReport{}
	seedSet := make(map[string]bool, len(seedIDs))
	type qItem struct {
		id    string
		depth int
		via   string
	}
	var queue []qItem
	visited := make(map[string]bool)

	for _, id := range seedIDs {
		sym := g.Index.SymbolByID[id]
		if sym == nil || seedSet[id] {
			continue
		}
		seedSet[id] = true
		visited[id] = true
		report.Changed = append(report.Changed, *sym)
		queue = append(queue, qItem{id: id, depth: 0, via: sym.Name})
	}

	testSet := make(map[string]bool)
	testFileSet := make(map[string]bool)
	coveredSeed := make(map[string]bool)

	// Mark any seed that already has a paired test file or direct test caller.
	for _, s := range report.Changed {
		if s.IsTest {
			coveredSeed[s.ID] = true
			continue
		}
		if fn := g.Index.FileByPath[s.File]; fn != nil {
			for _, tf := range fn.PairedTests {
				testFileSet[tf] = true
			}
			// Also check in-file tests (e.g. Rust #[cfg(test)]).
			for _, sibling := range fn.Symbols {
				if sibling.IsTest {
					testFileSet[fn.Path] = true
					for _, c := range sibling.Calls {
						if c == s.Name {
							coveredSeed[s.ID] = true
							if !testSet[sibling.ID] {
								testSet[sibling.ID] = true
								report.Tests = append(report.Tests, sibling)
							}
						}
					}
				}
			}
		}
	}

	// Track which seed each BFS path started from to attribute test coverage.
	type originItem struct {
		id     string
		origin string
		depth  int
		via    string
	}
	oQueue := make([]originItem, 0, len(queue))
	for _, q := range queue {
		oQueue = append(oQueue, originItem{id: q.id, origin: q.id, depth: 0, via: q.via})
	}

	hopAdded := make(map[string]bool)
	for len(oQueue) > 0 {
		cur := oQueue[0]
		oQueue = oQueue[1:]
		if cur.depth >= maxDepth {
			continue
		}
		for _, callerID := range g.Callers[cur.id] {
			caller := g.Index.SymbolByID[callerID]
			if caller == nil {
				continue
			}
			if caller.IsTest {
				coveredSeed[cur.origin] = true
				testFileSet[caller.File] = true
				if !testSet[caller.ID] {
					testSet[caller.ID] = true
					report.Tests = append(report.Tests, *caller)
				}
				continue
			}
			if !seedSet[callerID] && !hopAdded[callerID] {
				hopAdded[callerID] = true
				report.Callers = append(report.Callers, ImpactHop{
					Symbol: *caller,
					Depth:  cur.depth + 1,
					Via:    cur.via,
				})
				if fn := g.Index.FileByPath[caller.File]; fn != nil {
					for _, tf := range fn.PairedTests {
						testFileSet[tf] = true
					}
				}
			}
			if !visited[callerID] {
				visited[callerID] = true
				oQueue = append(oQueue, originItem{
					id:     callerID,
					origin: cur.origin,
					depth:  cur.depth + 1,
					via:    caller.Name,
				})
			}
		}
	}

	for _, s := range report.Changed {
		if s.IsTest || s.Branches < 2 {
			continue
		}
		if !coveredSeed[s.ID] {
			hasPaired := false
			if fn := g.Index.FileByPath[s.File]; fn != nil && len(fn.PairedTests) > 0 {
				hasPaired = true
			}
			if !hasPaired {
				report.Uncovered = append(report.Uncovered, s)
			}
		}
	}

	for tf := range testFileSet {
		report.TestFiles = append(report.TestFiles, tf)
	}
	sort.Strings(report.TestFiles)
	sort.Slice(report.Callers, func(i, j int) bool {
		if report.Callers[i].Depth != report.Callers[j].Depth {
			return report.Callers[i].Depth < report.Callers[j].Depth
		}
		return report.Callers[i].Symbol.ID < report.Callers[j].Symbol.ID
	})
	sort.Slice(report.Tests, func(i, j int) bool {
		return report.Tests[i].ID < report.Tests[j].ID
	})
	report.RunHints = BuildTestHints(report.TestFiles)
	return report
}

// BuildTestHints generates concrete test commands for discovered test files.
func BuildTestHints(testFiles []string) []string {
	var hints []string
	goPkgs := make(map[string]bool)
	hasRust := false
	hasTS := false
	hasJVM := false
	hasSwift := false
	hasCSharp := false
	hasRuby := false
	hasPHP := false
	var pyFiles []string

	for _, tf := range testFiles {
		switch scanner.DetectLang(tf) {
		case "go":
			dir := filepath.ToSlash(filepath.Dir(tf))
			if dir == "." {
				goPkgs["./..."] = true
			} else {
				goPkgs["./"+dir] = true
			}
		case "rust":
			hasRust = true
		case "ts", "js":
			hasTS = true
		case "python":
			pyFiles = append(pyFiles, tf)
		case "java", "kotlin":
			hasJVM = true
		case "swift":
			hasSwift = true
		case "csharp":
			hasCSharp = true
		case "ruby":
			hasRuby = true
		case "php":
			hasPHP = true
		}
	}
	if len(goPkgs) > 0 {
		pkgs := make([]string, 0, len(goPkgs))
		for p := range goPkgs {
			pkgs = append(pkgs, p)
		}
		sort.Strings(pkgs)
		hints = append(hints, "go test -race "+strings.Join(pkgs, " "))
	}
	if hasRust {
		hints = append(hints, "cargo test")
	}
	if hasTS {
		hints = append(hints, "npm test")
	}
	if len(pyFiles) > 0 {
		sort.Strings(pyFiles)
		hints = append(hints, "pytest "+strings.Join(pyFiles, " "))
	}
	if hasJVM {
		hints = append(hints, "./gradlew test")
	}
	if hasSwift {
		hints = append(hints, "swift test")
	}
	if hasCSharp {
		hints = append(hints, "dotnet test")
	}
	if hasRuby {
		hints = append(hints, "bundle exec rspec")
	}
	if hasPHP {
		hints = append(hints, "vendor/bin/phpunit")
	}
	return hints
}

// TokenizeTerms splits identifiers and prose into normalized lowercase search terms.
func TokenizeTerms(s string) []string {
	var raw []string
	var cur strings.Builder
	prevLower := false

	flush := func() {
		if cur.Len() > 0 {
			tok := strings.ToLower(cur.String())
			if len(tok) >= 2 && !stopWords[tok] {
				raw = append(raw, tok)
			}
			cur.Reset()
		}
		prevLower = false
	}

	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if prevLower && unicode.IsUpper(r) {
				flush()
			}
			cur.WriteRune(r)
			prevLower = unicode.IsLower(r)
		} else {
			flush()
		}
	}
	flush()
	return raw
}

func addTerms(bag map[string]int, text string, weight int) {
	for _, tok := range TokenizeTerms(text) {
		bag[tok] += weight
	}
}

func splitFileLine(q string) (string, string, bool) {
	idx := strings.LastIndex(q, ":")
	if idx <= 0 || idx >= len(q)-1 {
		return "", "", false
	}
	file := q[:idx]
	line := q[idx+1:]
	if !strings.Contains(file, ".") {
		return "", "", false
	}
	for _, r := range line {
		if r < '0' || r > '9' {
			return "", "", false
		}
	}
	return file, line, true
}

var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "that": true,
	"this": true, "from": true, "into": true, "when": true, "where": true,
	"what": true, "how": true, "fix": true, "bug": true, "error": true,
	"in": true, "of": true, "to": true, "on": true, "is": true, "are": true,
}
