// Package model defines semantic analysis results shared by built-in generators.
// These types describe resolved queries and YQL types; they are not a syntax tree.
package model

import (
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

type Source struct {
	Name string
	Text string
}

type Position struct {
	File   string
	Line   int
	Column int
}

type Diagnostic struct {
	Position Position
	Message  string
}

func (d Diagnostic) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s", d.Position.File, d.Position.Line, d.Position.Column, d.Message)
}

// Type preserves YQL type identity, including nested containers and nullability.
// Kind is the canonical YQL spelling (e.g. Uint64, Utf8, Optional, List).
type Type struct {
	Kind      string
	Elem      *Type
	Key       *Type
	Items     []Type
	Fields    []StructField
	Tag       string
	Precision int
	Scale     int
}

type StructField struct {
	Name string
	Type Type
}

func Optional(t Type) Type      { return Type{Kind: "Optional", Elem: &t} }
func (t Type) IsOptional() bool { return t.Kind == "Optional" }
func (t Type) UnwrapOptional() Type {
	if t.IsOptional() && t.Elem != nil {
		return *t.Elem
	}
	return t
}

// Equal compares type structure, including container elements and Decimal metadata.
func (t Type) Equal(other Type) bool {
	if t.Kind != other.Kind || t.Tag != other.Tag || t.Precision != other.Precision || t.Scale != other.Scale {
		return false
	}
	if (t.Elem == nil) != (other.Elem == nil) || (t.Key == nil) != (other.Key == nil) || len(t.Items) != len(other.Items) || len(t.Fields) != len(other.Fields) {
		return false
	}
	if t.Elem != nil && !t.Elem.Equal(*other.Elem) {
		return false
	}
	if t.Key != nil && !t.Key.Equal(*other.Key) {
		return false
	}
	for i := range t.Items {
		if !t.Items[i].Equal(other.Items[i]) {
			return false
		}
	}
	// Struct members have names rather than positional identity. Preserve their
	// declaration order for generation while comparing their names and types.
	fields := make(map[string]Type, len(other.Fields))
	for _, field := range other.Fields {
		fields[field.Name] = field.Type
	}
	for _, field := range t.Fields {
		otherType, ok := fields[field.Name]
		if !ok || !field.Type.Equal(otherType) {
			return false
		}
	}
	return true
}

// String returns the canonical YQL spelling of a type.
func (t Type) String() string {
	switch t.Kind {
	case "Optional", "List", "Stream", "Flow", "Set":
		if t.Elem != nil {
			return t.Kind + "<" + t.Elem.String() + ">"
		}
	case "Dict":
		if t.Key != nil && t.Elem != nil {
			return "Dict<" + t.Key.String() + "," + t.Elem.String() + ">"
		}
	case "Struct":
		fields := make([]string, len(t.Fields))
		for i, field := range t.Fields {
			fields[i] = "`" + strings.ReplaceAll(field.Name, "`", "``") + "`:" + field.Type.String()
		}
		return "Struct<" + strings.Join(fields, ",") + ">"
	case "Tuple":
		items := make([]string, len(t.Items))
		for i := range t.Items {
			items[i] = t.Items[i].String()
		}
		return "Tuple<" + strings.Join(items, ",") + ">"
	case "Tagged":
		if t.Elem != nil {
			return "Tagged<" + t.Elem.String() + "," + fmt.Sprintf("%q", t.Tag) + ">"
		}
	case "Callable":
		if t.Elem != nil {
			items := make([]string, len(t.Items))
			for i := range t.Items {
				items[i] = t.Items[i].String()
			}
			return "Callable<(" + strings.Join(items, ",") + ")->" + t.Elem.String() + ">"
		}
	case "Decimal":
		return fmt.Sprintf("Decimal(%d,%d)", t.Precision, t.Scale)
	}
	return t.Kind
}

type Column struct {
	Name              string
	WireName          string // exact YDB result-set key when it differs from Name
	Type              Type
	Table             string
	SequenceGenerated bool `json:",omitempty"` // YDB allocates omitted values from the column's private sequence.
}

func (c Column) ResultName() string {
	if c.WireName != "" {
		return c.WireName
	}
	return c.Name
}

type Table struct {
	Name       string
	Columns    []Column
	PrimaryKey []string
	Indexes    []Index
}
type Index struct {
	Name        string
	Kind        string // GlobalSync or GlobalAsync.
	Columns     []string
	DataColumns []string
}
type Catalog struct{ Tables []Table }
type Parameter struct {
	Name string
	Type Type
}
type ResultSet struct {
	Name    string
	Columns []Column
	Embeds  []Embedding
}

type Embedding struct {
	Start int
	End   int
	Table string
	Alias string
	Field string
}

type Command string

const (
	One      Command = ":one"
	Many     Command = ":many"
	Multi    Command = ":multi"
	Each     Command = ":each"
	Exec     Command = ":exec"
	ExecRows Command = ":execrows"
)

// QuerySyntax retains the original ANTLR contexts with resolved column bindings.
// DSL renderers consume these contexts without reparsing SQL or constructing an AST.
type QuerySyntax struct {
	Root            antlr.ParserRuleContext
	ParameterRefs   []ParameterRef // external uses in executable SQL, including repetitions
	Columns         map[int]ColumnBinding
	Relations       []TableBinding
	Selects         map[int]SelectBinding // SELECT core token index to its independent resolved scope
	Tables          map[int]string        // physical table token index to resolved catalog path
	TablePathPrefix string                // validated static absolute prefix, or empty when absent
}
type ParameterRef struct {
	Index                 int // index in AnalyzedQuery.Parameters
	Start, NameStart, End int // rune offsets of $, identifier and exclusive end
}
type SelectBinding struct {
	Relations []TableBinding
	Columns   []Column
}
type TableBinding struct{ Table, Alias string }
type ColumnBinding struct {
	TableBinding
	Column Column
}

type AnalyzedQuery struct {
	Syntax *QuerySyntax `json:"-"`

	Name               string
	Command            Command
	SQL                string
	Parameters         []Parameter         // names without the leading dollar sign
	ParameterColumns   map[string][]Column `json:"-"`          // direct physical-column uses of each parameter
	DeclaredParameters []string            `json:",omitempty"` // names explicitly declared in the original SQL
	DeclarationOnly    bool                `json:",omitempty"` // :exec with declarations and no data statement
	MultipleStatements bool                `json:",omitempty"` // more than one top-level data statement, excluding declarations and locals
	ResultSets         []ResultSet
	Source             Position
}

// IsDeclaredParameter reports whether the source explicitly declares this parameter.
func (q AnalyzedQuery) IsDeclaredParameter(name string) bool {
	for _, declared := range q.DeclaredParameters {
		if declared == name {
			return true
		}
	}
	return false
}

// QueryAnnotation returns the sqlc metadata comment associated with q.
func QueryAnnotation(q AnalyzedQuery) string {
	return "-- name: " + q.Name + " " + string(q.Command)
}

// WithoutQueryAnnotation removes a leading sqlc metadata comment from SQL.
// It preserves declarations, ordinary comments, and all remaining whitespace.
func WithoutQueryAnnotation(sql string) string {
	line, rest, found := strings.Cut(sql, "\n")
	if !found {
		return sql
	}
	comment, ok := strings.CutPrefix(strings.TrimSpace(line), "--")
	if !ok {
		return sql
	}
	comment = strings.TrimSpace(comment)
	if strings.HasPrefix(strings.ToLower(comment), "sqlc") {
		comment = strings.TrimSpace(comment[len("sqlc"):])
		comment = strings.TrimSpace(strings.TrimPrefix(comment, "--"))
	}
	if strings.HasPrefix(strings.ToLower(comment), "name:") {
		return rest
	}
	return sql
}

type AnalysisResult struct {
	Catalog     Catalog
	Queries     []AnalyzedQuery
	Diagnostics []Diagnostic
}

// File is a generated file with a relative, generator-owned name.
type File struct {
	Name    string
	Content []byte
}
