#!/usr/bin/env escript
%% coding: utf-8
-mode(compile).

main([Path]) ->
    {ok, queries, Code} = compile:file(Path, [binary, warnings_as_errors, report_errors, report_warnings]),
    {module, queries} = code:load_binary(queries, Path, Code),
    {error, {requires_erlang_otp_odbc, "2.18.0"}} = queries:list_authors(self()),
    {ok, _} = application:ensure_all_started(odbc),
    Dsn = os:getenv("ODBC_CONNECTION_STRING"),
    true = is_list(Dsn),
    {ok, Schema} = file:read_file("examples/odbc/schema.sql"),
    with_connection(Dsn, on, fun(Db) ->
        {updated, _} = odbc:sql_query(Db, binary_to_list(Schema)),
        try
            single_queries(Db),
            transactions(Dsn, Db)
        after
            {updated, _} = odbc:sql_query(Db, "DROP TABLE odbc_authors")
        end
    end).

with_connection(Dsn, AutoCommit, Action) ->
    {ok, Db} = odbc:connect(Dsn, [
        {auto_commit, AutoCommit}, {binary_strings, on}, {tuple_row, on}, {scrollable_cursors, off}
    ]),
    try
        Action(Db)
    after
        ok = odbc:disconnect(Db)
    end.

single_queries(Db) ->
    {ok, []} = queries:list_authors(Db),
    {ok, undefined} = queries:get_author(Db, 1),
    Min = -9223372036854775808,
    Max = 9223372036854775807,
    Name = <<"Книга 🌍"/utf8>>,
    Bio = binary:copy(<<"Я"/utf8, 0>>, 5000),
    ok = queries:upsert_author(Db, Max, Name, Bio),
    ok = queries:upsert_author(Db, Min, <<"x">>, null),
    {ok, #{id := Min, name := <<"x">>, bio := null}} = queries:get_author(Db, Min),
    {ok, #{value := 42}} = queries:captured_value(Db, 42, Min),
    {ok, #{id := Max, name := Name, bio := Bio}} = queries:get_author(Db, Max),
    {ok, [#{id := Min, name := <<"x">>}, #{id := Max, name := Name}]} = queries:list_authors(Db),
    {ok, #{id := Min}} = queries:find_author_by_name(Db, <<"x">>),
    ok = queries:upsert_author(Db, Max, <<"x">>, null),
    {error, multiple_rows} = queries:find_author_by_name(Db, <<"x">>),
    {ok, #{id := Max}} = queries:delete_author(Db, Max),
    {ok, undefined} = queries:delete_author(Db, Max),
    {ok, undefined} = queries:get_author(Db, Max),
    ok = queries:upsert_author(Db, Min, <<>>, <<>>),
    {ok, #{id := Min, name := <<>>, bio := <<>>}} = queries:get_author(Db, Min),
    echo(Db, -2147483648, true, binary:copy(<<0, 1, 128, 255>>, 2500), 2.5),
    echo(Db, 2147483647, false, null, null),
    echo(Db, 0, true, <<>>, -2.5).

echo(Db, Number, Flag, Payload, Score) ->
    {ok, #{number := Number, flag := Flag, payload := Payload, score := Score, repeated := Number}} =
        queries:echo_values(Db, Number, Flag, Payload, Score).

transactions(Dsn, Db) ->
    with_connection(Dsn, off, fun(Tx) ->
        ok = queries:upsert_author(Tx, 2, <<"pending">>, null),
        {ok, #{id := 2, name := <<"pending">>, bio := null}} = queries:get_author(Tx, 2),
        ok = odbc:commit(Tx, rollback),
        {ok, undefined} = queries:get_author(Db, 2),
        ok = queries:upsert_author(Tx, 2, <<"committed">>, null),
        ok = odbc:commit(Tx, commit)
    end),
    {ok, #{id := 2, name := <<"committed">>, bio := null}} = queries:get_author(Db, 2).
