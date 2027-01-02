// Package odbc renders positional YQL bindings for the YDB ODBC driver.
package odbc

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ydb-platform/sqlc-ydb/internal/model"
)

var markerName = regexp.MustCompile(`^p[1-9][0-9]*$`)

func Validate(q model.AnalyzedQuery) error {
	switch q.Command {
	case model.One, model.Many:
		if len(q.ResultSets) != 1 || len(q.ResultSets[0].Columns) == 0 {
			return fmt.Errorf("%s requires one non-empty result set", q.Command)
		}
		if len(q.ResultSets[0].Embeds) != 0 {
			return fmt.Errorf("sqlc.embed is unsupported by ODBC, project the columns explicitly")
		}
	case model.Exec:
	default:
		return fmt.Errorf("unsupported ODBC command %q, use :one, :many or :exec", q.Command)
	}
	if q.MultipleStatements {
		return fmt.Errorf("ODBC requires a single data statement per query")
	}
	if len(q.DeclaredParameters) != 0 {
		return fmt.Errorf("ODBC positional bindings do not support DECLARE, use inferred types or analyzer.parameters")
	}
	if !utf8.ValidString(q.SQL) {
		return fmt.Errorf("SQL is not valid UTF-8")
	}
	for i, p := range q.Parameters {
		if q.Syntax == nil || q.Syntax.BindNames[p.Name] == "" {
			return fmt.Errorf("missing binding for $%s", p.Name)
		}
		marker := fmt.Sprintf("p%d", i+1)
		if _, exists := q.Syntax.BindNames[marker]; exists {
			return fmt.Errorf("binding $%s conflicts with ODBC marker $%s, rename the binding", marker, marker)
		}
	}
	return nil
}

// SQL puts markers outside the query body so the driver sees lambda captures
// and repeated references share one binding. Casts also give NULL its YQL type.
func SQL(q model.AnalyzedQuery) string {
	var sql strings.Builder
	for _, p := range q.Parameters {
		kind := p.Type.UnwrapOptional().Kind
		name := q.Syntax.BindNames[p.Name]
		// The driver recognizes only unquoted assignments as local marker names.
		if markerName.MatchString(p.Name) {
			name = p.Name
		}
		fmt.Fprintf(&sql, "$%s = ", name)
		if p.Type.IsOptional() {
			fmt.Fprintf(&sql, "CAST(? AS %s?);\n", kind)
		} else {
			fmt.Fprintf(&sql, "Unwrap(CAST(? AS %s));\n", kind)
		}
	}
	sql.WriteString(model.WithoutQueryAnnotation(q.SQL))
	return sql.String()
}
