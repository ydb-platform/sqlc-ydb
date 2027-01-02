[queries_path] = System.argv()
Code.require_file(queries_path)

defmodule ODBCSmoke do
  def run do
    {:error, {:requires_erlang_otp_odbc, "2.18.0"}} = Queries.list_authors(self())
    {:ok, _} = Application.ensure_all_started(:odbc)
    dsn = System.fetch_env!("ODBC_CONNECTION_STRING") |> String.to_charlist()
    schema = File.read!("examples/odbc/schema.sql")

    with_connection(dsn, :on, fn db ->
      {:updated, _} = :odbc.sql_query(db, :binary.bin_to_list(schema))

      try do
        single_queries(db)
        transactions(dsn, db)
      after
        {:updated, _} = :odbc.sql_query(db, ~c"DROP TABLE odbc_authors")
      end
    end)
  end

  defp with_connection(dsn, auto_commit, action) do
    {:ok, db} =
      :odbc.connect(dsn,
        auto_commit: auto_commit,
        binary_strings: :on,
        tuple_row: :on,
        scrollable_cursors: :off
      )

    try do
      action.(db)
    after
      :ok = :odbc.disconnect(db)
    end
  end

  defp single_queries(db) do
    {:ok, []} = Queries.list_authors(db)
    {:ok, nil} = Queries.get_author(db, 1)
    min = -9_223_372_036_854_775_808
    max = 9_223_372_036_854_775_807
    name = "Книга 🌍"
    bio = String.duplicate("Я\0", 5000)

    :ok = Queries.upsert_author(db, max, name, bio)
    :ok = Queries.upsert_author(db, min, "x", nil)
    {:ok, %{id: ^min, name: "x", bio: nil}} = Queries.get_author(db, min)
    {:ok, %{value: 42}} = Queries.captured_value(db, 42, min)
    {:ok, %{id: ^max, name: ^name, bio: ^bio}} = Queries.get_author(db, max)
    {:ok, [%{id: ^min, name: "x"}, %{id: ^max, name: ^name}]} = Queries.list_authors(db)
    {:ok, %{id: ^min}} = Queries.find_author_by_name(db, "x")
    :ok = Queries.upsert_author(db, max, "x", nil)
    {:error, :multiple_rows} = Queries.find_author_by_name(db, "x")
    {:ok, %{id: ^max}} = Queries.delete_author(db, max)
    {:ok, nil} = Queries.delete_author(db, max)
    {:ok, nil} = Queries.get_author(db, max)
    :ok = Queries.upsert_author(db, min, "", "")
    {:ok, %{id: ^min, name: "", bio: ""}} = Queries.get_author(db, min)
    echo(db, -2_147_483_648, true, :binary.copy(<<0, 1, 128, 255>>, 2500), 2.5)
    echo(db, 2_147_483_647, false, nil, nil)
    echo(db, 0, true, <<>>, -2.5)
  end

  defp echo(db, number, flag, payload, score) do
    {:ok, %{number: ^number, flag: ^flag, payload: ^payload, score: ^score, repeated: ^number}} =
      Queries.echo_values(db, number, flag, payload, score)
  end

  defp transactions(dsn, db) do
    with_connection(dsn, :off, fn tx ->
      :ok = Queries.upsert_author(tx, 2, "pending", nil)
      {:ok, %{id: 2, name: "pending", bio: nil}} = Queries.get_author(tx, 2)
      :ok = :odbc.commit(tx, :rollback)
      {:ok, nil} = Queries.get_author(db, 2)
      :ok = Queries.upsert_author(tx, 2, "committed", nil)
      :ok = :odbc.commit(tx, :commit)
    end)

    {:ok, %{id: 2, name: "committed", bio: nil}} = Queries.get_author(db, 2)
  end
end

ODBCSmoke.run()
