package parser

import (
	"regexp"
	"strings"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/model"
	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/scanner"
)

var (
	reRustUse    = regexp.MustCompile(`^\s*(?:pub\s+)?use\s+([^;]+);`)
	reRustFn     = regexp.MustCompile(`^\s*(pub(?:\([^)]*\))?\s+)?(?:async\s+)?(?:unsafe\s+)?(?:const\s+)?fn\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reRustType   = regexp.MustCompile(`^\s*(pub(?:\([^)]*\))?\s+)?(struct|enum|trait)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reRustImpl   = regexp.MustCompile(`^\s*impl(?:<[^>]*>)?\s+(?:[A-Za-z0-9_:<>]+\s+for\s+)?([A-Za-z_][A-Za-z0-9_]*)`)

	reTSImport   = regexp.MustCompile(`^\s*import\s+.*?\s+from\s+["']([^"']+)["']`)
	reTSFunc     = regexp.MustCompile(`^\s*(export\s+)?(?:default\s+)?(?:async\s+)?function\s+([A-Za-z_$][A-Za-z0-9_$]*)`)
	reTSArrow    = regexp.MustCompile(`^\s*(export\s+)?(?:const|let)\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*(?::[^=]+)?=\s*(?:async\s+)?\([^)]*\)\s*(?::[^=]+)?=>`)
	reTSType     = regexp.MustCompile(`^\s*(export\s+)?(?:abstract\s+)?(class|interface|type|enum)\s+([A-Za-z_$][A-Za-z0-9_$]*)`)

	rePyImport   = regexp.MustCompile(`^\s*(?:from\s+([A-Za-z0-9_.]+)\s+import|import\s+([A-Za-z0-9_.]+))`)
	rePyDef      = regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	rePyClass    = regexp.MustCompile(`^(\s*)class\s+([A-Za-z_][A-Za-z0-9_]*)`)

	reCInclude   = regexp.MustCompile(`^\s*#\s*include\s+[<"]([^>"]+)[>"]`)
	reCFunc      = regexp.MustCompile(`^(?:static\s+|inline\s+|extern\s+|const\s+|unsigned\s+|struct\s+)*[A-Za-z_][A-Za-z0-9_:*&<> ]+\s+([A-Za-z_][A-Za-z0-9_]*)\s*\([^;]*\)\s*\{?\s*$`)
	reCStruct    = regexp.MustCompile(`^\s*(?:typedef\s+)?(struct|class|enum)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\{`)

	reOOImport   = regexp.MustCompile(`^\s*(?:import|using|use)\s+([^;{\n]+)`)
	reOOType     = regexp.MustCompile(`^\s*(?:(?:public|private|protected|internal|open|abstract|final|sealed|static|data|value|partial)\s+)*(class|interface|enum|record|object|struct|protocol|trait)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reKtSwiftFn  = regexp.MustCompile(`^\s*(?:(?:public|private|protected|internal|open|override|suspend|inline|static|final|mutating|async)\s+)*(?:fun|func|function)\s+(?:<[^>]+>\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	reJavaCSMeth = regexp.MustCompile(`^\s*(?:(?:public|private|protected|internal|static|final|abstract|override|virtual|async|synchronized)\s+)+[A-Za-z_][A-Za-z0-9_<>\[\],.? ]*\s+([A-Za-z_][A-Za-z0-9_]*)\s*\([^;]*\)\s*(?:throws\s+[A-Za-z0-9_., ]+)?\{`)

	reRubyReq    = regexp.MustCompile(`^\s*require(?:_relative)?\s+["']([^"']+)["']`)
	reRubyType   = regexp.MustCompile(`^(\s*)(class|module)\s+([A-Za-z_][A-Za-z0-9_:]*)`)
	reRubyDef    = regexp.MustCompile(`^(\s*)def\s+(?:self\.)?([A-Za-z_][A-Za-z0-9_!?=]*)`)

	reExImport   = regexp.MustCompile(`^\s*(?:alias|import|use|require)\s+([A-Za-z0-9_.]+)`)
	reExMod      = regexp.MustCompile(`^(\s*)defmodule\s+([A-Za-z0-9_.]+)\s+do\b`)
	reExDef      = regexp.MustCompile(`^(\s*)(defp?|defmacro)\s+([a-z_][A-Za-z0-9_!?]*)`)
	reExTest     = regexp.MustCompile(`^(\s*)test\s+"([^"]+)"\s+do\b`)

	reZigImport  = regexp.MustCompile(`@import\("([^"]+)"\)`)
	reZigFn      = regexp.MustCompile(`^\s*(pub\s+)?(?:inline\s+|export\s+)?fn\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	reZigType    = regexp.MustCompile(`^\s*(pub\s+)?const\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(?:packed\s+|extern\s+)?(struct|enum|union)\b`)
	reZigTest    = regexp.MustCompile(`^\s*test\s+"([^"]+)"\s*\{`)

	reCallIdent  = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	reBranchWord = regexp.MustCompile(`\b(if|else\s+if|elif|elsif|unless|for|while|until|match|switch|case|when|catch)\b|&&|\|\|`)
)

var commonKeywords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "match": true,
	"return": true, "sizeof": true, "typeof": true, "catch": true, "fn": true,
	"func": true, "function": true, "def": true, "class": true, "struct": true,
	"enum": true, "trait": true, "impl": true, "new": true, "print": true,
	"println": true, "eprintln": true, "format": true, "vec": true, "Some": true,
	"None": true, "Ok": true, "Err": true, "len": true, "str": true, "int": true,
	"list": true, "dict": true, "set": true, "range": true, "super": true,
	"require": true, "import": true, "console": true, "assert": true, "assert_eq": true,
}

func parseRust(node *model.FileNode, lines []string) {
	inCfgTest := false
	cfgTestDepth := 0
	braceDepth := 0
	currentImpl := ""
	implDepth := 0
	pendingTestAttr := false

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)

		if m := reRustUse.FindStringSubmatch(line); m != nil {
			node.Imports = append(node.Imports, strings.TrimSpace(m[1]))
		}
		if strings.HasPrefix(trim, "#[cfg(test)]") {
			inCfgTest = true
			cfgTestDepth = braceDepth
		}
		if strings.HasPrefix(trim, "#[test]") || strings.HasPrefix(trim, "#[tokio::test]") {
			pendingTestAttr = true
		}

		if m := reRustImpl.FindStringSubmatch(line); m != nil && strings.Contains(line, "{") {
			currentImpl = m[1]
			implDepth = braceDepth + 1
		}

		if m := reRustFn.FindStringSubmatch(line); m != nil {
			exported := strings.TrimSpace(m[1]) != ""
			name := m[2]
			end := findBraceBlockEnd(lines, i)
			isTest := node.IsTest || inCfgTest || pendingTestAttr || strings.HasPrefix(name, "test_")
			pendingTestAttr = false
			kind := model.KindFunc
			recv := ""
			if currentImpl != "" && braceDepth >= implDepth {
				kind = model.KindMethod
				recv = currentImpl
			}
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, recv, name, i+1),
				Name:      name,
				Kind:      kind,
				Receiver:  recv,
				File:      node.Path,
				Lang:      "rust",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Branches:  branches,
				Exported:  exported,
				IsTest:    isTest,
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
		} else if m := reRustType.FindStringSubmatch(line); m != nil {
			exported := strings.TrimSpace(m[1]) != ""
			kw := m[2]
			name := m[3]
			end := findBraceBlockEnd(lines, i)
			kind := model.KindStruct
			if kw == "enum" {
				kind = model.KindEnum
			} else if kw == "trait" {
				kind = model.KindTrait
			}
			body := sliceLines(lines, i+1, end+1)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      kind,
				File:      node.Path,
				Lang:      "rust",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Exported:  exported,
				IsTest:    node.IsTest || inCfgTest,
				TokenEst:  scanner.EstimateTokens(body),
			})
		} else if !strings.HasPrefix(trim, "#[") && trim != "" && !strings.HasPrefix(trim, "//") {
			pendingTestAttr = false
		}

		braceDepth += netBraces(line)
		if braceDepth < 0 {
			braceDepth = 0
		}
		if inCfgTest && braceDepth <= cfgTestDepth && strings.Contains(line, "}") {
			inCfgTest = false
		}
		if currentImpl != "" && braceDepth < implDepth {
			currentImpl = ""
		}
	}
}

func parseTSJS(node *model.FileNode, lines []string) {
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "//") || strings.HasPrefix(trim, "*") {
			continue
		}
		if m := reTSImport.FindStringSubmatch(line); m != nil {
			node.Imports = append(node.Imports, m[1])
			continue
		}
		if m := reTSFunc.FindStringSubmatch(line); m != nil {
			exported := strings.TrimSpace(m[1]) != ""
			name := m[2]
			end := findBraceBlockEnd(lines, i)
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      model.KindFunc,
				File:      node.Path,
				Lang:      node.Lang,
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Branches:  branches,
				Exported:  exported,
				IsTest:    node.IsTest || strings.HasPrefix(strings.ToLower(name), "test"),
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
			continue
		}
		if m := reTSArrow.FindStringSubmatch(line); m != nil {
			exported := strings.TrimSpace(m[1]) != ""
			name := m[2]
			end := findBraceBlockEnd(lines, i)
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      model.KindFunc,
				File:      node.Path,
				Lang:      node.Lang,
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Branches:  branches,
				Exported:  exported,
				IsTest:    node.IsTest,
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
			continue
		}
		if m := reTSType.FindStringSubmatch(line); m != nil {
			exported := strings.TrimSpace(m[1]) != ""
			kw := m[2]
			name := m[3]
			end := findBraceBlockEnd(lines, i)
			kind := model.KindType
			switch kw {
			case "class":
				kind = model.KindClass
			case "interface":
				kind = model.KindInterface
			case "enum":
				kind = model.KindEnum
			}
			body := sliceLines(lines, i+1, end+1)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      kind,
				File:      node.Path,
				Lang:      node.Lang,
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Exported:  exported,
				IsTest:    node.IsTest,
				TokenEst:  scanner.EstimateTokens(body),
			})
		}
	}
}

func parsePython(node *model.FileNode, lines []string) {
	currentClass := ""
	classIndent := -1

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		indent := countIndent(line)
		if currentClass != "" && indent <= classIndent {
			currentClass = ""
			classIndent = -1
		}
		if m := rePyImport.FindStringSubmatch(line); m != nil {
			imp := m[1]
			if imp == "" {
				imp = m[2]
			}
			node.Imports = append(node.Imports, imp)
			continue
		}
		if m := rePyClass.FindStringSubmatch(line); m != nil {
			name := m[2]
			end := findPythonBlockEnd(lines, i, len(m[1]))
			body := sliceLines(lines, i+1, end+1)
			currentClass = name
			classIndent = len(m[1])
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      model.KindClass,
				File:      node.Path,
				Lang:      "python",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: strings.TrimSuffix(trim, ":"),
				Doc:       leadingCommentDoc(lines, i, "#"),
				Exported:  !strings.HasPrefix(name, "_"),
				IsTest:    node.IsTest || strings.HasPrefix(name, "Test"),
				TokenEst:  scanner.EstimateTokens(body),
			})
			continue
		}
		if m := rePyDef.FindStringSubmatch(line); m != nil {
			defIndent := len(m[1])
			name := m[2]
			end := findPythonBlockEnd(lines, i, defIndent)
			kind := model.KindFunc
			recv := ""
			if currentClass != "" && defIndent > classIndent {
				kind = model.KindMethod
				recv = currentClass
			}
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, recv, name, i+1),
				Name:      name,
				Kind:      kind,
				Receiver:  recv,
				File:      node.Path,
				Lang:      "python",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: strings.TrimSuffix(trim, ":"),
				Doc:       leadingCommentDoc(lines, i, "#"),
				Branches:  branches,
				Exported:  !strings.HasPrefix(name, "_"),
				IsTest:    node.IsTest || strings.HasPrefix(name, "test_"),
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
		}
	}
}

func parseCCPP(node *model.FileNode, lines []string) {
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if m := reCInclude.FindStringSubmatch(line); m != nil {
			node.Imports = append(node.Imports, m[1])
			continue
		}
		if m := reCStruct.FindStringSubmatch(line); m != nil {
			kw := m[1]
			name := m[2]
			end := findBraceBlockEnd(lines, i)
			kind := model.KindStruct
			if kw == "class" {
				kind = model.KindClass
			} else if kw == "enum" {
				kind = model.KindEnum
			}
			body := sliceLines(lines, i+1, end+1)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      kind,
				File:      node.Path,
				Lang:      node.Lang,
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Exported:  true,
				IsTest:    node.IsTest,
				TokenEst:  scanner.EstimateTokens(body),
			})
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(trim, "//") || strings.HasPrefix(trim, "#") {
			continue
		}
		if m := reCFunc.FindStringSubmatch(line); m != nil {
			name := m[1]
			if commonKeywords[name] {
				continue
			}
			if !strings.Contains(line, "{") && (i+1 >= len(lines) || !strings.Contains(lines[i+1], "{")) {
				continue
			}
			end := findBraceBlockEnd(lines, i)
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      model.KindFunc,
				File:      node.Path,
				Lang:      node.Lang,
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Branches:  branches,
				Exported:  !strings.HasPrefix(trim, "static "),
				IsTest:    node.IsTest || strings.HasPrefix(name, "test_"),
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
		}
	}
}

func findBraceBlockEnd(lines []string, start int) int {
	depth := 0
	opened := false
	limit := start + 600
	if limit > len(lines) {
		limit = len(lines)
	}
	for i := start; i < limit; i++ {
		delta, sawOpen := countBracesInfo(lines[i])
		if sawOpen {
			opened = true
		}
		depth += delta
		if opened && depth <= 0 {
			return i
		}
		if !opened && strings.HasSuffix(strings.TrimSpace(lines[i]), ";") {
			return i
		}
	}
	if start+1 < len(lines) && !opened {
		return start
	}
	return limit - 1
}

func findPythonBlockEnd(lines []string, start, baseIndent int) int {
	last := start
	for i := start + 1; i < len(lines); i++ {
		trim := strings.TrimSpace(lines[i])
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if countIndent(lines[i]) <= baseIndent {
			break
		}
		last = i
	}
	return last
}

func countIndent(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n += 4
		} else {
			break
		}
	}
	return n
}

func netBraces(line string) int {
	d, _ := countBracesInfo(line)
	return d
}

func countBracesInfo(line string) (int, bool) {
	delta := 0
	sawOpen := false
	inStr := byte(0)
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			escaped = false
			continue
		}
		if inStr != 0 {
			if c == '\\' {
				escaped = true
			} else if c == inStr {
				inStr = 0
			}
			continue
		}
		if c == '/' && i+1 < len(line) && line[i+1] == '/' {
			break
		}
		if c == '"' || c == '\'' || c == '`' {
			inStr = c
			continue
		}
		if c == '{' {
			delta++
			sawOpen = true
		} else if c == '}' {
			delta--
		}
	}
	return delta, sawOpen
}

func scanBranchesAndCalls(body, selfName string) (int, []string) {
	stripped := stripStringsAndComments(body)
	branches := len(reBranchWord.FindAllStringIndex(stripped, -1))
	seen := make(map[string]bool)
	var calls []string
	for _, m := range reCallIdent.FindAllStringSubmatch(stripped, -1) {
		name := m[1]
		if name == selfName || commonKeywords[name] || seen[name] {
			continue
		}
		seen[name] = true
		calls = append(calls, name)
	}
	return branches, calls
}

func stripStringsAndComments(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inStr := byte(0)
	inLineComment := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inLineComment {
			if c == '\n' {
				inLineComment = false
				b.WriteByte('\n')
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if inStr != 0 {
			if c == '\\' {
				escaped = true
			} else if c == inStr {
				inStr = 0
			}
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			inLineComment = true
			continue
		}
		if c == '#' && (i == 0 || s[i-1] == '\n' || s[i-1] == ' ' || s[i-1] == '\t') {
			inLineComment = true
			continue
		}
		if c == '"' || c == '\'' || c == '`' {
			inStr = c
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func cleanSignature(line string) string {
	s := strings.TrimSpace(line)
	s = strings.TrimSuffix(s, "{")
	s = strings.TrimSpace(s)
	if len(s) > 140 {
		return s[:137] + "..."
	}
	return s
}

func leadingCommentDoc(lines []string, idx int, prefix string) string {
	if idx <= 0 {
		return ""
	}
	prev := strings.TrimSpace(lines[idx-1])
	if !strings.HasPrefix(prev, prefix) {
		return ""
	}
	doc := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(prev, "///"), prefix))
	if len(doc) > 140 {
		return doc[:137] + "..."
	}
	return doc
}

func parseBraceOO(node *model.FileNode, lines []string) {
	braceDepth := 0
	currentType := ""
	typeDepth := 0
	pendingTestAttr := false

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "//") || strings.HasPrefix(trim, "*") {
			continue
		}
		if strings.HasPrefix(trim, "@Test") || strings.HasPrefix(trim, "[Test") || strings.HasPrefix(trim, "[Fact") {
			pendingTestAttr = true
			continue
		}
		if m := reOOImport.FindStringSubmatch(line); m != nil {
			node.Imports = append(node.Imports, strings.TrimSpace(m[1]))
			continue
		}
		if m := reOOType.FindStringSubmatch(line); m != nil {
			kw := m[1]
			name := m[2]
			end := findBraceBlockEnd(lines, i)
			kind := model.KindClass
			switch kw {
			case "interface", "protocol":
				kind = model.KindInterface
			case "enum":
				kind = model.KindEnum
			case "struct", "record":
				kind = model.KindStruct
			case "trait":
				kind = model.KindTrait
			}
			exported := !strings.Contains(trim, "private ")
			body := sliceLines(lines, i+1, end+1)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      kind,
				File:      node.Path,
				Lang:      node.Lang,
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Exported:  exported,
				IsTest:    node.IsTest,
				TokenEst:  scanner.EstimateTokens(body),
			})
			currentType = name
			typeDepth = braceDepth + 1
			pendingTestAttr = false
		} else if m := reKtSwiftFn.FindStringSubmatch(line); m != nil {
			name := m[1]
			if !commonKeywords[name] {
				addOOMethod(node, lines, i, name, trim, currentType, braceDepth >= typeDepth, pendingTestAttr)
			}
			pendingTestAttr = false
		} else if m := reJavaCSMeth.FindStringSubmatch(line); m != nil {
			name := m[1]
			if !commonKeywords[name] {
				addOOMethod(node, lines, i, name, trim, currentType, braceDepth >= typeDepth, pendingTestAttr)
			}
			pendingTestAttr = false
		} else if !strings.HasPrefix(trim, "@") && !strings.HasPrefix(trim, "[") {
			pendingTestAttr = false
		}

		braceDepth += netBraces(line)
		if braceDepth < 0 {
			braceDepth = 0
		}
		if currentType != "" && braceDepth < typeDepth {
			currentType = ""
		}
	}
}

func addOOMethod(node *model.FileNode, lines []string, idx int, name, trim, currentType string, inType, pendingTest bool) {
	end := findBraceBlockEnd(lines, idx)
	kind := model.KindFunc
	recv := ""
	if currentType != "" && inType {
		kind = model.KindMethod
		recv = currentType
	}
	body := sliceLines(lines, idx+1, end+1)
	branches, calls := scanBranchesAndCalls(body, name)
	isTest := node.IsTest || pendingTest || strings.HasPrefix(strings.ToLower(name), "test")
	exported := !strings.Contains(trim, "private ")
	node.Symbols = append(node.Symbols, model.Symbol{
		ID:        makeSymbolID(node.Path, recv, name, idx+1),
		Name:      name,
		Kind:      kind,
		Receiver:  recv,
		File:      node.Path,
		Lang:      node.Lang,
		StartLine: idx + 1,
		EndLine:   end + 1,
		Signature: cleanSignature(trim),
		Doc:       leadingCommentDoc(lines, idx, "//"),
		Branches:  branches,
		Exported:  exported,
		IsTest:    isTest,
		Calls:     calls,
		TokenEst:  scanner.EstimateTokens(body),
	})
}

func parseRuby(node *model.FileNode, lines []string) {
	currentClass := ""
	classIndent := -1

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		indent := countIndent(line)
		if currentClass != "" && trim == "end" && indent <= classIndent {
			currentClass = ""
			classIndent = -1
			continue
		}
		if m := reRubyReq.FindStringSubmatch(line); m != nil {
			node.Imports = append(node.Imports, m[1])
			continue
		}
		if m := reRubyType.FindStringSubmatch(line); m != nil {
			name := m[3]
			end := findRubyEnd(lines, i, len(m[1]))
			body := sliceLines(lines, i+1, end+1)
			currentClass = name
			classIndent = len(m[1])
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      model.KindClass,
				File:      node.Path,
				Lang:      "ruby",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "#"),
				Exported:  true,
				IsTest:    node.IsTest,
				TokenEst:  scanner.EstimateTokens(body),
			})
			continue
		}
		if m := reRubyDef.FindStringSubmatch(line); m != nil {
			defIndent := len(m[1])
			name := m[2]
			end := findRubyEnd(lines, i, defIndent)
			kind := model.KindFunc
			recv := ""
			if currentClass != "" && defIndent > classIndent {
				kind = model.KindMethod
				recv = currentClass
			}
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, recv, name, i+1),
				Name:      name,
				Kind:      kind,
				Receiver:  recv,
				File:      node.Path,
				Lang:      "ruby",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "#"),
				Branches:  branches,
				Exported:  !strings.HasPrefix(name, "_"),
				IsTest:    node.IsTest || strings.HasPrefix(name, "test_"),
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
		}
	}
}

func findRubyEnd(lines []string, start, baseIndent int) int {
	limit := start + 400
	if limit > len(lines) {
		limit = len(lines)
	}
	for i := start + 1; i < limit; i++ {
		trim := strings.TrimSpace(lines[i])
		if trim == "end" && countIndent(lines[i]) <= baseIndent {
			return i
		}
	}
	return start
}

func parseElixir(node *model.FileNode, lines []string) {
	currentMod := ""
	modIndent := -1

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		indent := countIndent(line)
		if currentMod != "" && trim == "end" && indent <= modIndent {
			currentMod = ""
			modIndent = -1
			continue
		}
		if m := reExImport.FindStringSubmatch(line); m != nil {
			node.Imports = append(node.Imports, m[1])
			continue
		}
		if m := reExMod.FindStringSubmatch(line); m != nil {
			name := m[2]
			end := findRubyEnd(lines, i, len(m[1]))
			body := sliceLines(lines, i+1, end+1)
			currentMod = name
			modIndent = len(m[1])
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      model.KindClass,
				File:      node.Path,
				Lang:      "elixir",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "#"),
				Exported:  true,
				IsTest:    node.IsTest,
				TokenEst:  scanner.EstimateTokens(body),
			})
			continue
		}
		if m := reExTest.FindStringSubmatch(line); m != nil {
			defIndent := len(m[1])
			rawName := strings.ReplaceAll(m[2], " ", "_")
			name := "test_" + rawName
			end := findRubyEnd(lines, i, defIndent)
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, currentMod, name, i+1),
				Name:      name,
				Kind:      model.KindFunc,
				Receiver:  currentMod,
				File:      node.Path,
				Lang:      "elixir",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Branches:  branches,
				Exported:  false,
				IsTest:    true,
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
			continue
		}
		if m := reExDef.FindStringSubmatch(line); m != nil {
			defIndent := len(m[1])
			kw := m[2]
			name := m[3]
			end := i
			if !strings.Contains(trim, ", do:") {
				end = findRubyEnd(lines, i, defIndent)
			}
			kind := model.KindFunc
			recv := ""
			if currentMod != "" && defIndent > modIndent {
				kind = model.KindMethod
				recv = currentMod
			}
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, recv, name, i+1),
				Name:      name,
				Kind:      kind,
				Receiver:  recv,
				File:      node.Path,
				Lang:      "elixir",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "#"),
				Branches:  branches,
				Exported:  kw != "defp",
				IsTest:    node.IsTest,
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
		}
	}
}

func parseZig(node *model.FileNode, lines []string) {
	braceDepth := 0
	currentType := ""
	typeDepth := 0

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)

		if m := reZigImport.FindStringSubmatch(line); m != nil {
			node.Imports = append(node.Imports, m[1])
		}

		if m := reZigType.FindStringSubmatch(line); m != nil {
			exported := strings.TrimSpace(m[1]) != ""
			name := m[2]
			kw := m[3]
			end := findBraceBlockEnd(lines, i)
			body := sliceLines(lines, i+1, end+1)
			kind := model.KindStruct
			if kw == "enum" || kw == "union" {
				kind = model.KindType
			}
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      kind,
				File:      node.Path,
				Lang:      "zig",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Exported:  exported,
				IsTest:    node.IsTest,
				TokenEst:  scanner.EstimateTokens(body),
			})
			if strings.Contains(line, "{") {
				currentType = name
				typeDepth = braceDepth + 1
			}
		} else if m := reZigTest.FindStringSubmatch(line); m != nil {
			name := "test_" + strings.ReplaceAll(m[1], " ", "_")
			end := findBraceBlockEnd(lines, i)
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, "", name, i+1),
				Name:      name,
				Kind:      model.KindFunc,
				File:      node.Path,
				Lang:      "zig",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Branches:  branches,
				Exported:  false,
				IsTest:    true,
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
		} else if m := reZigFn.FindStringSubmatch(line); m != nil {
			exported := strings.TrimSpace(m[1]) != ""
			name := m[2]
			end := findBraceBlockEnd(lines, i)
			kind := model.KindFunc
			recv := ""
			if currentType != "" && braceDepth >= typeDepth {
				kind = model.KindMethod
				recv = currentType
			}
			body := sliceLines(lines, i+1, end+1)
			branches, calls := scanBranchesAndCalls(body, name)
			node.Symbols = append(node.Symbols, model.Symbol{
				ID:        makeSymbolID(node.Path, recv, name, i+1),
				Name:      name,
				Kind:      kind,
				Receiver:  recv,
				File:      node.Path,
				Lang:      "zig",
				StartLine: i + 1,
				EndLine:   end + 1,
				Signature: cleanSignature(trim),
				Doc:       leadingCommentDoc(lines, i, "//"),
				Branches:  branches,
				Exported:  exported,
				IsTest:    node.IsTest,
				Calls:     calls,
				TokenEst:  scanner.EstimateTokens(body),
			})
		}

		braceDepth += netBraces(line)
		if braceDepth < 0 {
			braceDepth = 0
		}
		if currentType != "" && braceDepth < typeDepth {
			currentType = ""
		}
	}
}
