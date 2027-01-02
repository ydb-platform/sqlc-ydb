# Erlang and Elixir via YDB ODBC

Run `sqlc-ydb init --language erlang` or `sqlc-ydb init --language elixir`. Each target works independently. The [ODBC example](../examples/odbc/sqlc.yaml) generates both [queries.erl](../examples/odbc/erlang/queries.erl) and [queries.ex](../examples/odbc/elixir/queries.ex) from the same SQL.

```yaml
gen:
  erlang:
    out: erlang
    runtime: odbc
  elixir:
    out: elixir
    runtime: odbc
```

Only `out` is required. Generation works offline without Erlang or Elixir.

## Dependencies

Use [YDB ODBC 3.31.0](https://github.com/ydb-platform/ydb-cpp-sdk/releases/tag/v3.31.0), unixODBC and the [erlang_otp_odbc 2.18.0 Hex package](https://hex.pm/packages/erlang_otp_odbc/2.18.0). Both clients use the `odbc` application from this package. Put its `ebin` directory before OTP's bundled `odbc` on the code path. The bundled version can truncate text and binary columns when the driver reports an unknown width. The generated functions return a `requires_erlang_otp_odbc` error if the loaded application version differs or the application has not been loaded. The [test setup](../.agents/development.md#generated-runtime-checks) uses OTP 28.2 and Elixir 1.19.4 on Ubuntu 24.04 amd64.

## Erlang

Compile `queries.erl` with your application. Use a connection owned by the process making the calls.

```erlang
{ok, _} = application:ensure_all_started(odbc),
{ok, Db} = odbc:connect(os:getenv("ODBC_CONNECTION_STRING"),
                        [{binary_strings, on}, {tuple_row, on}, {scrollable_cursors, off}]),
try
    ok = queries:upsert_author(Db, 42, <<"Ada">>, null),
    {ok, #{name := Name}} = queries:get_author(Db, 42),
    io:format("~ts~n", [Name])
after
    odbc:disconnect(Db)
end.
```

## Elixir

Compile `queries.ex` with your application or load it with `Code.require_file/1`.

```elixir
{:ok, _} = Application.ensure_all_started(:odbc)
dsn = System.fetch_env!("ODBC_CONNECTION_STRING") |> String.to_charlist()
{:ok, db} = :odbc.connect(dsn, binary_strings: :on, tuple_row: :on, scrollable_cursors: :off)

try do
  :ok = Queries.upsert_author(db, 42, "Ada", nil)
  {:ok, %{name: name}} = Queries.get_author(db, 42)
  IO.puts(name)
after
  :odbc.disconnect(db)
end
```

## Generated API

Functions take a connection PID followed by one argument per distinct parameter in first-use order. Function names and map keys use snake_case. After conversion to snake_case, parameter names can contain up to 253 characters in Erlang and 250 in Elixir. The generator emits typespecs and supports up to 254 parameters plus the connection.

| Operation | Erlang | Elixir |
| --- | --- | --- |
| `:exec` | `ok` | `:ok` |
| `:one` | `{ok, Map}` or `{ok, undefined}` | `{:ok, map}` or `{:ok, nil}` |
| `:many` | `{ok, ListOfMaps}` | `{:ok, list_of_maps}` |
| Second row for `:one` | `{error, multiple_rows}` | `{:error, :multiple_rows}` |
| ODBC error | `{error, Reason}` | `{:error, reason}` |
| SQL NULL | `null` | `nil` |

`Int32` and `Int64` use range-checked integers, `Bool` uses booleans and `Double` requires finite floats. The BEAM cannot represent NaN or infinity. Reading these values can raise an exception in the ODBC application. `Utf8` uses validated UTF-8 binaries and `String` uses arbitrary binaries. Invalid values raise exceptions. Use bound parameters for embedded NUL bytes. See [ODBC query limits](compatibility.md#odbc-queries).

The connection owner controls transactions, retries and disconnection. For a transaction, connect with auto-commit off, pass the same PID to every call, then commit or roll back with `odbc:commit/2`. See the [Erlang](../tests/examples/erlang/main.escript) and [Elixir](../tests/examples/elixir/main.exs) tests.
