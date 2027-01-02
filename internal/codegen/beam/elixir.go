package beam

import (
	"fmt"
	"strings"

	"github.com/ydb-platform/sqlc-ydb/internal/codegen/odbc"
	"github.com/ydb-platform/sqlc-ydb/internal/model"
)

func writeElixir(b *strings.Builder, q model.AnalyzedQuery, name string) {
	args, specs := []string{"db"}, []string{"pid()"}
	var bindings []string
	for _, p := range q.Parameters {
		param := "p_" + snake(p.Name)
		args = append(args, param)
		specs = append(specs, elixir.spec(p.Type))
		bindings = append(bindings, fmt.Sprintf("sqlc_bind(:%s, %t, %s)", strings.ToLower(p.Type.UnwrapOptional().Kind), p.Type.IsOptional(), param))
	}

	result := ":ok"
	var vars, fields, fieldTypes []string
	if q.Command != model.Exec {
		for i, c := range q.ResultSets[0].Columns {
			key, v := snake(c.Name), fmt.Sprintf("v%d", i+1)
			vars = append(vars, v)
			fieldTypes = append(fieldTypes, fmt.Sprintf("%s: %s", key, elixir.spec(c.Type)))
			fields = append(fields, fmt.Sprintf("%s: sqlc_read(:%s, %t, %s)", key, strings.ToLower(c.Type.UnwrapOptional().Kind), c.Type.IsOptional(), v))
		}
		row := "%{" + strings.Join(fieldTypes, ", ") + "}"
		result = "{:ok, " + row + " | nil}"
		if q.Command == model.Many {
			result = "{:ok, [" + row + "]}"
		}
	}
	fmt.Fprintf(b, "\n  @spec %s(%s) :: %s | {:error, term()}\n", name, strings.Join(specs, ", "), result)
	fmt.Fprintf(b, "  def %s(%s) do\n    sql =\n      %s\n", name, strings.Join(args, ", "), elixir.literal(odbc.SQL(q)))
	if len(bindings) > 0 {
		fmt.Fprintf(b, "    params = [\n      %s\n    ]\n", strings.Join(bindings, ",\n      "))
		b.WriteString("    case sqlc_run(db, sql, params) do\n")
	} else {
		b.WriteString("    case sqlc_run(db, sql, []) do\n")
	}
	switch q.Command {
	case model.Exec:
		b.WriteString("      {:updated, _} -> :ok\n")
	case model.One:
		b.WriteString("      {:selected, _, []} -> {:ok, nil}\n")
		fmt.Fprintf(b, "      {:selected, _, [{%s}]} ->\n        {:ok, %%{%s}}\n", strings.Join(vars, ", "), strings.Join(fields, ",\n               "))
		b.WriteString("      {:selected, _, [_, _ | _]} -> {:error, :multiple_rows}\n")
	case model.Many:
		fmt.Fprintf(b, "      {:selected, _, rows} ->\n        {:ok, Enum.map(rows, fn {%s} ->\n          %%{%s}\n        end)}\n", strings.Join(vars, ", "), strings.Join(fields, ",\n            "))
	}
	b.WriteString("      {:error, _} = error -> error\n    end\n  end\n")
}

const exRun = `
  @odbc_vsn String.to_charlist("2.18.0")
  defp sqlc_run(db, sql, params) do
    case Application.spec(:odbc, :vsn) do
      @odbc_vsn ->
        case params do
          [] -> :odbc.sql_query(db, :binary.bin_to_list(sql))
          _ -> :odbc.param_query(db, :binary.bin_to_list(sql), params)
        end
      _ -> {:error, {:requires_erlang_otp_odbc, "2.18.0"}}
    end
  end
`

const exValue = `
  defp sqlc_value(:int32, v) when Kernel.is_integer(v) and v in -2147483648..2147483647, do: v
  defp sqlc_value(:int64, v) when Kernel.is_integer(v) and v in -9223372036854775808..9223372036854775807, do: v
  defp sqlc_value(:bool, v) when Kernel.is_boolean(v), do: v
  defp sqlc_value(:double, v) when Kernel.is_float(v), do: v
  defp sqlc_value(:string, v) when Kernel.is_binary(v), do: v
  defp sqlc_value(:utf8, v) when Kernel.is_binary(v) do
    if String.valid?(v), do: v, else: Kernel.raise(ArgumentError, "invalid YDB utf8")
  end
  defp sqlc_value(type, _), do: Kernel.raise(ArgumentError, "invalid YDB #{type}")
`

const exBind = `
  defp sqlc_bind(type, optional, value) do
    param = if optional and Kernel.is_nil(value), do: :null, else: sqlc_value(type, value)
    case type do
      :int32 -> {:sql_integer, [param]}
      :bool -> {:sql_bit, [param]}
      :double -> {:sql_double, [param]}
      _ when param == :null -> {{:sql_longvarbinary, 0}, [:null]}
      :int64 -> sqlc_bytes(Integer.to_string(param))
      _ -> sqlc_bytes(param)
    end
  end

  defp sqlc_bytes(v), do: {{:sql_longvarbinary, Kernel.byte_size(v)}, [v]}
`

const exRead = `
  defp sqlc_read(type, optional, value) do
    case {type, optional, value} do
      {_, true, :null} -> nil
      {:int64, _, v} when Kernel.is_binary(v) -> sqlc_value(:int64, String.to_integer(v))
      _ -> sqlc_value(type, value)
    end
  end
`
