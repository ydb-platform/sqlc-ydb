local odbc = require("odbc")
local queries = dofile(assert(arg[1], "expected path to generated queries.lua"))
local dsn = assert(os.getenv("ODBC_CONNECTION_STRING"))
local check = odbc.assert

local function with_connection(action)
    local db, env = check(odbc.driverconnect(dsn))
    local ok, err = pcall(action, db)
    check(db:destroy())
    check(env:destroy())
    if not ok then error(err, 0) end
end

local function single_queries(db)
    assert(#queries.ListAuthors(db) == 0)
    assert(queries.GetAuthor(db, 1) == nil)

    local name = "Книга 🌍 '); DROP TABLE odbc_authors; --"
    local bio = ("Я\0"):rep(5000)
    queries.UpsertAuthor(db, math.maxinteger, name, bio)
    queries.UpsertAuthor(db, math.mininteger, "x", nil)
    local min = queries.GetAuthor(db, math.mininteger)
    assert(min.id == math.mininteger and min.name == "x" and min.bio == nil)
    local max = queries.GetAuthor(db, math.maxinteger)
    assert(max.id == math.maxinteger and max.name == name and max.bio == bio)
    assert(queries.CapturedValue(db, 42, math.mininteger).value == 42)
    assert(queries.FindAuthorByName(db, name).id == math.maxinteger)

    local rows = queries.ListAuthors(db)
    assert(#rows == 2 and rows[1].id == math.mininteger and rows[2].id == math.maxinteger)
    assert(rows[1].name == "x" and rows[2].name == name)
    queries.UpsertAuthor(db, math.maxinteger, "x", nil)
    local ok, err = pcall(queries.FindAuthorByName, db, "x")
    assert(not ok and tostring(err):find("expected at most one row", 1, true))
    assert(queries.DeleteAuthor(db, math.maxinteger).id == math.maxinteger)
    assert(queries.GetAuthor(db, math.maxinteger) == nil)

    queries.UpsertAuthor(db, math.mininteger, "", "\0")
    local empty = queries.GetAuthor(db, math.mininteger)
    assert(empty.name == "" and empty.bio == "\0")

    local function echo(n, flag, payload, score)
        local row = queries.EchoValues(db, n, flag, payload, score)
        assert(row.number == n and row.flag == flag and row.repeated == n)
        assert(row.payload == payload and row.score == score)
    end
    echo(-2147483648, true, ("\0\1\128\255"):rep(3000), 2.5)
    echo(2147483647, false, nil, nil)
    echo(0, true, "", math.huge)
    echo(-1, false, "x", -math.huge)
    local valid, failure = pcall(queries.EchoValues, db, 2147483648, true, nil, nil)
    assert(not valid and tostring(failure):find("expected Int32", 1, true))
end

local function transactions(db)
    with_connection(function(tx)
        check(tx:setautocommit(false))
        queries.UpsertAuthor(tx, 2, "pending", nil)
        assert(queries.GetAuthor(tx, 2).name == "pending")
        check(tx:rollback())
        assert(queries.GetAuthor(db, 2) == nil)
        queries.UpsertAuthor(tx, 2, "committed", nil)
        check(tx:commit())
    end)
    assert(queries.GetAuthor(db, 2).name == "committed")
end

local schema = assert(io.open("examples/odbc/schema.sql", "rb"))
local ddl = schema:read("*a")
schema:close()
with_connection(function(db)
    check(db:setautocommit(true))
    check(db:execute(ddl))
    local ok, err = pcall(function()
        single_queries(db)
        transactions(db)
    end)
    check(db:execute("DROP TABLE odbc_authors"))
    if not ok then error(err, 0) end
end)
