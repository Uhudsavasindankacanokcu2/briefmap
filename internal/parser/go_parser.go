package parser

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"strings"
	"unicode"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/model"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/scanner"
)

var goBuiltins = map[string]bool{
	"append": true, "cap": true, "clear": true, "close": true, "complex": true,
	"copy": true, "delete": true, "imag": true, "len": true, "make": true,
	"max": true, "min": true, "new": true, "panic": true, "print": true,
	"println": true, "real": true, "recover": true, "error": true, "string": true,
	"int": true, "int64": true, "uint": true, "uint64": true, "byte": true,
	"bool": true, "float64": true, "any": true,
}

// ParseFile dispatches a scanned file to the language-appropriate structural parser.
func ParseFile(sf scanner.ScannedFile) model.FileNode {
	node := model.FileNode{
		Path:     sf.RelPath,
		Lang:     sf.Lang,
		Lines:    len(sf.Lines),
		Bytes:    len(sf.Data),
		Tokens:   sf.Tokens,
		IsTest:   sf.IsTest,
		RawLines: sf.Lines,
	}
	switch sf.Lang {
	case "go":
		parseGo(&node, sf.Data)
	case "rust":
		parseRust(&node, sf.Lines)
	case "ts", "js":
		parseTSJS(&node, sf.Lines)
	case "python":
		parsePython(&node, sf.Lines)
	case "c", "cpp":
		parseCCPP(&node, sf.Lines)
	case "java", "kotlin", "swift", "csharp", "php":
		parseBraceOO(&node, sf.Lines)
	case "ruby":
		parseRuby(&node, sf.Lines)
	case "elixir":
		parseElixir(&node, sf.Lines)
	case "zig":
		parseZig(&node, sf.Lines)
	}
	return node
}

func parseGo(node *model.FileNode, src []byte) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, node.Path, src, parser.ParseComments)
	if err != nil {
		return
	}
	for _, imp := range file.Imports {
		val := strings.Trim(imp.Path.Value, `"`)
		node.Imports = append(node.Imports, val)
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			start := fset.Position(d.Pos()).Line
			end := fset.Position(d.End()).Line
			name := d.Name.Name
			kind := model.KindFunc
			recv := ""
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = model.KindMethod
				recv = formatExpr(fset, d.Recv.List[0].Type)
				recv = strings.TrimPrefix(recv, "*")
			}
			sig := formatFuncSig(fset, d)
			doc := firstDocLine(d.Doc)
			branches, calls := inspectGoBody(d.Body)
			id := makeSymbolID(node.Path, recv, name, start)
			isTest := node.IsTest || strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Benchmark") || strings.HasPrefix(name, "Fuzz")
			bodyText := sliceLines(node.RawLines, start, end)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        id,
				Name:      name,
				Kind:      kind,
				Receiver:  recv,
				File:      node.Path,
				Lang:      "go",
				StartLine: start,
				EndLine:   end,
				Signature: sig,
				Doc:       doc,
				Branches:  branches,
				Exported:  isUpperStart(name),
				IsTest:    isTest,
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(bodyText),
			})

		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				start := fset.Position(ts.Pos()).Line
				end := fset.Position(ts.End()).Line
				kind := model.KindType
				switch ts.Type.(type) {
				case *ast.StructType:
					kind = model.KindStruct
				case *ast.InterfaceType:
					kind = model.KindInterface
				}
				doc := firstDocLine(ts.Doc)
				if doc == "" {
					doc = firstDocLine(d.Doc)
				}
				sig := fmt.Sprintf("type %s %s", ts.Name.Name, summarizeGoType(fset, ts.Type))
				bodyText := sliceLines(node.RawLines, start, end)
				node.Symbols = append(node.Symbols, model.Symbol{
					ID:        makeSymbolID(node.Path, "", ts.Name.Name, start),
					Name:      ts.Name.Name,
					Kind:      kind,
					File:      node.Path,
					Lang:      "go",
					StartLine: start,
					EndLine:   end,
					Signature: sig,
					Doc:       doc,
					Exported:  isUpperStart(ts.Name.Name),
					IsTest:    node.IsTest,
					TokenEst:  scanner.EstimateTokens(bodyText),
				})
			}
		}
	}
}

func formatExpr(fset *token.FileSet, expr ast.Expr) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, expr); err != nil {
		return ""
	}
	return buf.String()
}

func formatFuncSig(fset *token.FileSet, d *ast.FuncDecl) string {
	clone := *d
	clone.Body = nil
	clone.Doc = nil
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, &clone); err != nil {
		return "func " + d.Name.Name + "()"
	}
	return strings.TrimSpace(buf.String())
}

func summarizeGoType(fset *token.FileSet, expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StructType:
		n := 0
		if t.Fields != nil {
			n = len(t.Fields.List)
		}
		return fmt.Sprintf("struct { /* %d fields */ }", n)
	case *ast.InterfaceType:
		n := 0
		if t.Methods != nil {
			n = len(t.Methods.List)
		}
		return fmt.Sprintf("interface { /* %d methods */ }", n)
	default:
		s := formatExpr(fset, expr)
		if len(s) > 80 {
			return s[:77] + "..."
		}
		return s
	}
}

func inspectGoBody(body *ast.BlockStmt) (int, []string) {
	if body == nil {
		return 0, nil
	}
	branches := 0
	seen := make(map[string]bool)
	var calls []string

	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			branches++
		case *ast.CaseClause:
			if x.List != nil {
				branches++
			}
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				branches++
			}
		case *ast.CallExpr:
			switch fn := x.Fun.(type) {
			case *ast.Ident:
				if !goBuiltins[fn.Name] && !seen[fn.Name] {
					seen[fn.Name] = true
					calls = append(calls, fn.Name)
				}
			case *ast.SelectorExpr:
				name := fn.Sel.Name
				if !seen[name] {
					seen[name] = true
					calls = append(calls, name)
				}
			}
		}
		return true
	})
	return branches, calls
}

func firstDocLine(cg *ast.CommentGroup) string {
	if cg == nil {
		return ""
	}
	text := strings.TrimSpace(cg.Text())
	if text == "" {
		return ""
	}
	line, _, _ := strings.Cut(text, "\n")
	line = strings.TrimSpace(line)
	if len(line) > 140 {
		return line[:137] + "..."
	}
	return line
}

func makeSymbolID(file, recv, name string, start int) string {
	if recv != "" {
		return fmt.Sprintf("%s:%s.%s@%d", file, recv, name, start)
	}
	return fmt.Sprintf("%s:%s@%d", file, name, start)
}

func isUpperStart(s string) bool {
	for _, r := range s {
		return unicode.IsUpper(r)
	}
	return false
}

func sliceLines(lines []string, start, end int) string {
	if start < 1 {
		start = 1
	}
	if end > len(lines) {
		end = len(lines)
	}
	if start > end || len(lines) == 0 {
		return ""
	}
	return strings.Join(lines[start-1:end], "\n")
}
