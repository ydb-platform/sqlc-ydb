package beam

import (
	"fmt"
	"strings"

	"github.com/ydb-platform/sqlc-ydb/internal/codegen/odbc"
	"github.com/ydb-platform/sqlc-ydb/internal/model"
)

func writeErlang(b *strings.Builder, q model.AnalyzedQuery, name string) {
	args, specs := []string{"Db"}, []string{"pid()"}
	var bindings []string
	for _, p := range q.Parameters {
		param := "P_" + snake(p.Name)
		args = append(args, param)
		specs = append(specs, erlang.spec(p.Type))
		bindings = append(bindings, fmt.Sprintf("sqlc_bind(%s, %t, %s)", strings.ToLower(p.Type.UnwrapOptional().Kind), p.Type.IsOptional(), param))
	}

	result := "ok"
	var vars, fields, fieldTypes []string
	if q.Command != model.Exec {
		for i, c := range q.ResultSets[0].Columns {
			key, v := snake(c.Name), fmt.Sprintf("V%d", i+1)
			vars = append(vars, v)
			fieldTypes = append(fieldTypes, fmt.Sprintf("'%s' := %s", key, erlang.spec(c.Type)))
			fields = append(fields, fmt.Sprintf("'%s' => sqlc_read(%s, %t, %s)", key, strings.ToLower(c.Type.UnwrapOptional().Kind), c.Type.IsOptional(), v))
		}
		row := "#{" + strings.Join(fieldTypes, ", ") + "}"
		result = "{ok, " + row + " | undefined}"
		if q.Command == model.Many {
			result = "{ok, [" + row + "]}"
		}
	}
	fmt.Fprintf(b, "\n-spec %s(%s) -> %s | {error, term()}.\n", name, strings.Join(specs, ", "), result)
	fmt.Fprintf(b, "%s(%s) ->\n    Sql = %s,\n", name, strings.Join(args, ", "), erlang.literal(odbc.SQL(q)))
	if len(bindings) > 0 {
		fmt.Fprintf(b, "    Params = [\n        %s\n    ],\n", strings.Join(bindings, ",\n        "))
		b.WriteString("    case sqlc_run(Db, Sql, Params) of\n")
	} else {
		b.WriteString("    case sqlc_run(Db, Sql, []) of\n")
	}
	switch q.Command {
	case model.Exec:
		b.WriteString("        {updated, _} -> ok;\n")
	case model.One:
		b.WriteString("        {selected, _, []} -> {ok, undefined};\n")
		fmt.Fprintf(b, "        {selected, _, [{%s}]} ->\n            {ok, #{%s}};\n", strings.Join(vars, ", "), strings.Join(fields, ",\n                   "))
		b.WriteString("        {selected, _, [_, _ | _]} -> {error, multiple_rows};\n")
	case model.Many:
		fmt.Fprintf(b, "        {selected, _, Rows} ->\n            {ok, lists:map(fun({%s}) ->\n                #{%s}\n            end, Rows)};\n", strings.Join(vars, ", "), strings.Join(fields, ",\n                  "))
	}
	b.WriteString("        {error, _} = Error -> Error\n    end.\n")
}

const erlRun = `
sqlc_run(Db, Sql, Params) ->
    case application:get_key(odbc, vsn) of
        {ok, "2.18.0"} ->
            case Params of
                [] -> odbc:sql_query(Db, erlang:binary_to_list(Sql));
                _ -> odbc:param_query(Db, erlang:binary_to_list(Sql), Params)
            end;
        _ -> {error, {requires_erlang_otp_odbc, "2.18.0"}}
    end.
`

const erlValue = `
sqlc_value(_, true, null) -> null;
sqlc_value(int32, _, V) when erlang:is_integer(V), V >= -2147483648, V =< 2147483647 -> V;
sqlc_value(int64, _, V) when erlang:is_integer(V), V >= -9223372036854775808, V =< 9223372036854775807 -> V;
sqlc_value(bool, _, V) when erlang:is_boolean(V) -> V;
sqlc_value(double, _, V) when erlang:is_float(V) -> V;
sqlc_value(string, _, V) when erlang:is_binary(V) -> V;
sqlc_value(utf8, _, V) when erlang:is_binary(V) ->
    case unicode:characters_to_binary(V) of
        V -> V;
        _ -> erlang:error({invalid_ydb_value, utf8})
    end;
sqlc_value(Type, _, _) -> erlang:error({invalid_ydb_value, Type}).
`

const erlBind = `
sqlc_bind(Type, Optional, Value) ->
    V = sqlc_value(Type, Optional, Value),
    case Type of
        int32 -> {sql_integer, [V]};
        bool -> {sql_bit, [V]};
        double -> {sql_double, [V]};
        _ when V =:= null -> {{sql_longvarbinary, 0}, [null]};
        int64 -> sqlc_bytes(erlang:integer_to_binary(V));
        _ -> sqlc_bytes(V)
    end.

sqlc_bytes(V) -> {{sql_longvarbinary, erlang:byte_size(V)}, [V]}.
`

const erlRead = `
sqlc_read(int64, _, V) when erlang:is_binary(V) ->
    sqlc_value(int64, false, erlang:binary_to_integer(V));
sqlc_read(Type, Optional, V) -> sqlc_value(Type, Optional, V).
`
