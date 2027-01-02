# Ruby via YDB ODBC

Run `sqlc-ydb init --language ruby` or add the following target to a YDB entry in `sqlc.yaml`. Only `out` is required. Generation works offline without Ruby.

```yaml
gen:
  ruby:
    out: ruby
    runtime: odbc
```

The [ODBC example](../examples/odbc/sqlc.yaml) generates [queries.rb](../examples/odbc/ruby/queries.rb). To run it, install [YDB ODBC 3.31.0](https://github.com/ydb-platform/ydb-cpp-sdk/releases/tag/v3.31.0), unixODBC and the [ruby-odbc gem](https://rubygems.org/gems/ruby-odbc/versions/0.999993) with `gem install ruby-odbc -v 0.999993`. The [live test](../tests/examples/ruby/main.rb) uses Ruby 3.2 and the narrow-character `odbc` extension on Ubuntu 24.04 amd64.

Leave `AnsiSQL=0` (the YDB ODBC default) in the connection settings. With `AnsiSQL=1`, the driver treats ordinary string literals as UTF-8 text. Generated methods check the ODBC type before decoding binary columns and raise `TypeError` if the driver returns text.

```ruby
require_relative 'ruby/queries'

db = ODBC::Database.new
db.drvconnect(ENV.fetch('ODBC_CONNECTION_STRING'))
begin
  Queries.upsert_author(db, 42, 'Ada', nil)
  author = Queries.get_author(db, 42)
  puts author.name if author
ensure
  db.disconnect
end
```

Methods on `Queries` take a caller-owned `ODBC::Database` and one positional argument per distinct parameter in first-use order. Method names, argument names and row fields use snake_case. `:one` returns a frozen query-specific Struct or `nil` for no match and raises on a second row. `:many` returns an array of rows. `:exec` returns `nil`. Each call drops its statement even on failure. The caller manages transactions and retries. To share a transaction, disable autocommit, pass the same connection to each call and commit or roll back explicitly. Enabling autocommit commits pending writes.

Rename queries that map to Ruby callbacks such as `const_added` and `const_missing`. Use column aliases to avoid Struct methods such as `dup`, `clone` and `dig`. Both query names and row fields reserve `object_id`. For example, use `SELECT object_id AS item_id` to expose the value as `row.item_id`. Pass values containing NUL bytes as parameters because `ruby-odbc` cannot prepare SQL text containing NUL.

`Int32` and `Int64` use range-checked Ruby integers, `Bool` uses `true` or `false`, and `Double` uses `Float`. `Utf8` uses UTF-8 strings and YDB `String` uses binary strings. Optional values accept and return `nil`. See [ODBC query limits](compatibility.md#odbc-queries).
