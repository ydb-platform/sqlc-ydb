package analyzer

import (
	"fmt"

	"github.com/ydb-platform/sqlc-ydb/internal/model"
	parser "github.com/ydb-platform/yql-parsers/go"
)

type implicitProjection struct {
	column, ordinal int
	expression      parser.IExprContext
}

// YQL reserves every authored name before allocating columnN from each
// expression's projection ordinal.
func nameImplicitProjections(columns []model.Column, unnamed []implicitProjection, wildcard bool, rewrites *wildcardRewrites) {
	if len(unnamed) == 0 {
		return
	}
	reserved := make(map[string]bool, len(columns))
	for _, column := range columns {
		if column.Name != "" {
			reserved[column.ResultName()] = true
		}
	}
	for _, projection := range unnamed {
		ordinal := projection.ordinal
		name := fmt.Sprintf("column%d", ordinal)
		for reserved[name] {
			ordinal++
			name = fmt.Sprintf("column%d", ordinal)
		}
		reserved[name] = true
		columns[projection.column].Name = name
		if rewrites != nil && (wildcard || ordinal != projection.ordinal) {
			// Expansion changes ordinals, and YDB versions disagree on wire order
			// after a name collision. An explicit alias fixes both.
			offset := runeByteOffset(rewrites.source, projection.expression.GetStop().GetStop()+1)
			rewrites.replacements = append(rewrites.replacements, wildcardReplacement{start: offset, end: offset, text: " AS " + quotedYQLIdentifier(name)})
		}
	}
}
