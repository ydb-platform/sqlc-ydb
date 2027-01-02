// Package c generates C11 query functions for the YDB ODBC driver.
package c

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ydb-platform/sqlc-ydb/internal/codegen/odbc"
	"github.com/ydb-platform/sqlc-ydb/internal/model"
)

type Options struct {
	Runtime string
}

type binding struct {
	name, cType, sqlType string
}

var bindings = map[string]binding{
	"Int32":  {"SQLINTEGER", "SQL_C_SLONG", "SQL_INTEGER"},
	"Int64":  {"SQLBIGINT", "SQL_C_SBIGINT", "SQL_BIGINT"},
	"Bool":   {"SQLCHAR", "SQL_C_BIT", "SQL_BIT"},
	"Double": {"SQLDOUBLE", "SQL_C_DOUBLE", "SQL_DOUBLE"},
	"Utf8":   {"sqlc_bytes", "SQL_C_CHAR", "SQL_VARCHAR"},
	"String": {"sqlc_bytes", "SQL_C_BINARY", "SQL_VARBINARY"},
}

var identifier = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

func Generate(in *model.AnalysisResult, opts Options) ([]model.File, error) {
	if in == nil {
		return nil, fmt.Errorf("c generator: analysis result is nil")
	}
	if len(in.Diagnostics) != 0 {
		return nil, fmt.Errorf("c generator: %w", in.Diagnostics[0])
	}
	if opts.Runtime != "" && opts.Runtime != "odbc" {
		return nil, fmt.Errorf("unsupported C runtime %q, use odbc", opts.Runtime)
	}

	var b strings.Builder
	b.WriteString(header)
	names := map[string]bool{
		"bytes": true, "error": true, "status": true, "finish": true,
		"get_bytes": true, "get_scalar": true, "bind_bytes": true,
	}
	for _, q := range in.Queries {
		if err := validate(q, names); err != nil {
			return nil, fmt.Errorf("query %q: %w", q.Name, err)
		}
		render(&b, q)
	}
	return []model.File{{Name: "queries.h", Content: []byte(b.String())}}, nil
}

func validate(q model.AnalyzedQuery, names map[string]bool) error {
	if err := odbc.Validate(q); err != nil {
		return err
	}
	if !identifier.MatchString(q.Name) {
		return fmt.Errorf("invalid C query name %q", q.Name)
	}
	if names[q.Name] || (q.Command != model.Exec && names["row_"+q.Name]) {
		return fmt.Errorf("C identifier collision for %q, rename the query", q.Name)
	}
	names[q.Name] = true
	if len(q.Parameters) > 32767 {
		return fmt.Errorf("C ODBC supports at most 32767 parameters")
	}
	params := map[string]bool{}
	for _, p := range q.Parameters {
		if !identifier.MatchString(p.Name) || params[p.Name] {
			return fmt.Errorf("invalid or duplicate C parameter %q", p.Name)
		}
		params[p.Name] = true
		if _, ok := bindings[p.Type.UnwrapOptional().Kind]; !ok {
			return fmt.Errorf("parameter $%s: unsupported C ODBC type %s", p.Name, p.Type)
		}
	}
	if q.Command == model.Exec {
		return nil
	}
	names["row_"+q.Name] = true
	columns := q.ResultSets[0].Columns
	if len(columns) > 32767 {
		return fmt.Errorf("C ODBC supports at most 32767 result columns")
	}
	fields := map[string]bool{}
	for _, c := range columns {
		if !identifier.MatchString(c.Name) || fields[c.Name] {
			return fmt.Errorf("invalid or duplicate C field %q, alias the columns explicitly", c.Name)
		}
		fields[c.Name] = true
		if _, ok := bindings[c.Type.UnwrapOptional().Kind]; !ok {
			return fmt.Errorf("column %q: unsupported C ODBC type %s", c.Name, c.Type)
		}
	}
	return nil
}

func literal(sql string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i, r := range sql {
		switch r {
		case '\n':
			b.WriteString(`\n`)
			if i+1 < len(sql) {
				b.WriteString("\"\n        \"")
			}
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			// A second '?' can start a C11 trigraph with the preceding byte.
			if r < ' ' || r == 127 || (r == '?' && i > 0 && sql[i-1] == '?') {
				fmt.Fprintf(&b, `\%03o`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func render(b *strings.Builder, q model.AnalyzedQuery) {
	var columns []model.Column
	if q.Command != model.Exec {
		columns = q.ResultSets[0].Columns
		b.WriteString("\ntypedef struct {\n")
		for _, c := range columns {
			name := bindings[c.Type.UnwrapOptional().Kind].name
			if c.Type.IsOptional() && name != "sqlc_bytes" {
				name = "struct { " + name + " value; bool is_null; }"
			}
			fmt.Fprintf(b, "    %s col_%s;\n", name, c.Name)
		}
		fmt.Fprintf(b, "} sqlc_row_%s;\n", q.Name)
	}
	fmt.Fprintf(b, "\nstatic inline sqlc_status sqlc_%s(\n    SQLHDBC db,\n", q.Name)
	for _, p := range q.Parameters {
		name := bindings[p.Type.UnwrapOptional().Kind].name
		if p.Type.IsOptional() && name != "sqlc_bytes" {
			name = "const " + name + " *"
		} else {
			name += " "
		}
		fmt.Fprintf(b, "    %sp_%s,\n", name, p.Name)
	}
	if len(columns) != 0 {
		fmt.Fprintf(b, "    void (*visit)(const sqlc_row_%s *, void *), void *ctx,\n", q.Name)
	}
	b.WriteString("    sqlc_error *error)\n{\n")
	fmt.Fprintf(b, "    static const char sql[] =\n        %s;\n", literal(odbc.SQL(q)))
	b.WriteString(`    SQLHSTMT stmt = SQL_NULL_HSTMT;
    sqlc_status status = SQLC_ERROR;
    if (error) *error = (sqlc_error){0};
`)
	if len(columns) != 0 {
		b.WriteString("    if (!visit) return SQLC_ERROR;\n")
	}
	b.WriteString("    if (!SQL_SUCCEEDED(SQLAllocHandle(SQL_HANDLE_STMT, db, &stmt))) goto done;\n")
	for i, p := range q.Parameters {
		renderBind(b, i+1, p)
	}
	b.WriteString("    SQLRETURN rc = SQLExecDirect(stmt, (SQLCHAR *)sql, sizeof(sql) - 1);\n")
	if q.Command == model.Exec {
		b.WriteString("    if (rc == SQL_SUCCESS || rc == SQL_NO_DATA) status = SQLC_OK;\n")
	} else {
		renderRows(b, q, columns)
	}
	b.WriteString("done:\n    return sqlc_finish(db, stmt, status, error);\n}\n")
}

func renderBind(b *strings.Builder, index int, p model.Parameter) {
	t := bindings[p.Type.UnwrapOptional().Kind]
	name := "p_" + p.Name
	if t.name == "sqlc_bytes" {
		fmt.Fprintf(b, "    SQLLEN len%d;\n", index)
		fmt.Fprintf(b, "    if (!sqlc_bind_bytes(stmt, %d, %s, %s, %s, %t, &len%d)) goto done;\n",
			index, t.cType, t.sqlType, name, p.Type.IsOptional(), index)
		return
	}
	value, length := "&"+name, "NULL"
	if p.Type.IsOptional() {
		fmt.Fprintf(b, "    SQLLEN len%d = %s ? 0 : SQL_NULL_DATA;\n", index, name)
		value, length = "(SQLPOINTER)"+name, fmt.Sprintf("&len%d", index)
	}
	fmt.Fprintf(b, "    if (!SQL_SUCCEEDED(SQLBindParameter(stmt, %d, SQL_PARAM_INPUT, %s, %s,\n        0, 0, %s, 0, %s))) goto done;\n", index, t.cType, t.sqlType, value, length)
}

func renderRows(b *strings.Builder, q model.AnalyzedQuery, columns []model.Column) {
	b.WriteString("    if (rc != SQL_SUCCESS) goto done;\n    SQLSMALLINT count;\n")
	fmt.Fprintf(b, "    if (!SQL_SUCCEEDED(SQLNumResultCols(stmt, &count)) || count != %d) goto done;\n", len(columns))
	if q.Command == model.One {
		b.WriteString(`    rc = SQLFetch(stmt);
    if (rc == SQL_NO_DATA) status = SQLC_NO_ROWS;
    if (rc == SQL_SUCCESS) {
`)
	} else {
		b.WriteString("    while ((rc = SQLFetch(stmt)) == SQL_SUCCESS) {\n")
	}
	fmt.Fprintf(b, "        sqlc_row_%s row = {0};\n        bool ok =\n", q.Name)
	var reads, cleanup []string
	for i, c := range columns {
		field := "row.col_" + c.Name
		t := bindings[c.Type.UnwrapOptional().Kind]
		if t.name == "sqlc_bytes" {
			reads = append(reads, fmt.Sprintf("sqlc_get_bytes(stmt, %d, &%s, %t)", i+1, field, c.Type.IsOptional()))
			cleanup = append(cleanup, "        free((void *)"+field+".data);\n")
			continue
		}
		null := "NULL"
		if c.Type.IsOptional() {
			null = "&" + field + ".is_null"
			field += ".value"
		}
		reads = append(reads, fmt.Sprintf("sqlc_get_scalar(stmt, %d, %s, &%s, %s)", i+1, t.cType, field, null))
	}
	b.WriteString("            " + strings.Join(reads, " &&\n            ") + ";\n")
	if q.Command == model.One {
		b.WriteString(`        if (ok) {
            rc = SQLFetch(stmt);
            if (rc == SQL_NO_DATA) {
                visit(&row, ctx);
                status = SQLC_OK;
            } else if (rc == SQL_SUCCESS) {
                status = SQLC_TOO_MANY_ROWS;
            }
        }
`)
	} else {
		b.WriteString("        if (ok) visit(&row, ctx);\n")
	}
	b.WriteString(strings.Join(cleanup, ""))
	if q.Command == model.Many {
		b.WriteString("        if (!ok) goto done;\n    }\n    if (rc == SQL_NO_DATA) status = SQLC_OK;\n")
	} else {
		b.WriteString("    }\n")
	}
}
