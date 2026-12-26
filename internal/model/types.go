package model

// SymbolKind classifies a parsed top-level or member code entity.
type SymbolKind string

const (
	KindFunc      SymbolKind = "func"
	KindMethod    SymbolKind = "method"
	KindType      SymbolKind = "type"
	KindStruct    SymbolKind = "struct"
	KindInterface SymbolKind = "interface"
	KindClass     SymbolKind = "class"
	KindTrait     SymbolKind = "trait"
	KindEnum      SymbolKind = "enum"
	KindConst     SymbolKind = "const"
)

// Symbol is a single indexed definition inside a repository file.
type Symbol struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Kind      SymbolKind `json:"kind"`
	Receiver  string     `json:"receiver,omitempty"`
	File      string     `json:"file"`
	Lang      string     `json:"lang"`
	StartLine int        `json:"start_line"`
	EndLine   int        `json:"end_line"`
	Signature string     `json:"signature"`
	Doc       string     `json:"doc,omitempty"`
	Branches  int        `json:"branches"`
	Exported  bool       `json:"exported"`
	IsTest    bool       `json:"is_test"`
	Calls     []string   `json:"calls,omitempty"`
	TokenEst  int        `json:"token_est"`
	PageRank  float64    `json:"pagerank,omitempty"`
}

// FileNode holds parsed metadata and source lines for one tracked source file.
type FileNode struct {
	Path        string   `json:"path"`
	Lang        string   `json:"lang"`
	Lines       int      `json:"lines"`
	Bytes       int      `json:"bytes"`
	Tokens      int      `json:"tokens"`
	Imports     []string `json:"imports,omitempty"`
	IsTest      bool     `json:"is_test"`
	PairedTests []string `json:"paired_tests,omitempty"`
	Symbols     []Symbol `json:"symbols,omitempty"`
	RawLines    []string `json:"-"`
}

// RepoIndex is the full structural snapshot of a repository.
type RepoIndex struct {
	Root        string               `json:"root"`
	Files       []FileNode           `json:"files"`
	FileByPath  map[string]*FileNode `json:"-"`
	Symbols     []Symbol             `json:"-"`
	SymbolByID  map[string]*Symbol   `json:"-"`
	TotalFiles  int                  `json:"total_files"`
	TotalLines  int                  `json:"total_lines"`
	TotalTokens int                  `json:"total_tokens"`
}
