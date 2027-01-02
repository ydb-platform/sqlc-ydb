require File.expand_path(ARGV.fetch(0))

def expect(expected, actual)
  raise "expected #{expected.inspect}, got #{actual.inspect}" unless expected == actual
end

def single_queries(db)
  expect([], Queries.list_authors(db))
  expect(nil, Queries.get_author(db, 1))
  min = -2**63
  max = 2**63 - 1
  name = 'Книга 🌍'
  bio = 'Я' * 5000
  expect(nil, Queries.upsert_author(db, max, name, bio))
  Queries.upsert_author(db, min, 'x', nil)
  expect(Queries::GetAuthorRow.new(min, 'x', nil), Queries.get_author(db, min))
  expect(42, Queries.captured_value(db, 42, min).value)
  expect(Queries::GetAuthorRow.new(max, name, bio), Queries.get_author(db, max))
  expect([[min, 'x'], [max, name]], Queries.list_authors(db).map(&:to_a))
  Queries.upsert_author(db, max, 'x', nil)
  begin
    Queries.find_author_by_name(db, 'x')
    raise 'expected :one to reject multiple rows'
  rescue RuntimeError => e
    expect('find_author_by_name: expected at most one row', e.message)
  end
  expect(max, Queries.delete_author(db, max).id)
  expect(nil, Queries.get_author(db, max))
  Queries.upsert_author(db, min, '', "\0")
  expect(Queries::GetAuthorRow.new(min, '', "\0"), Queries.get_author(db, min))

  [
    [-2**31, true, "\x00\x01\x80\xff".b, 2.5],
    [2**31 - 1, false, nil, nil],
    [0, true, ''.b, Float::INFINITY],
    [-1, false, 'x'.b, -Float::INFINITY],
    [1, false, (0..255).to_a.pack('C*'), Math::PI]
  ].each do |number, flag, payload, score|
    row = Queries.echo_values(db, number, flag, payload, score)
    expect([number, flag, payload, score, number], row.to_a)
  end
end

def transactions(db)
  tx = ODBC::Database.new
  tx.drvconnect(ENV.fetch('ODBC_CONNECTION_STRING'))
  tx.autocommit = false
  begin
    Queries.upsert_author(tx, 2, 'pending', nil)
    expect('pending', Queries.get_author(tx, 2).name)
    tx.rollback
    expect(nil, Queries.get_author(db, 2))
    Queries.upsert_author(tx, 2, 'committed', nil)
    tx.commit
    expect('committed', Queries.get_author(db, 2).name)
  rescue
    tx.rollback
    raise
  ensure
    tx.disconnect
  end
end

db = ODBC::Database.new
db.drvconnect(ENV.fetch('ODBC_CONNECTION_STRING'))
begin
  db.do(File.read('examples/odbc/schema.sql'))
  begin
    single_queries(db)
    transactions(db)
  ensure
    db.do('DROP TABLE odbc_authors')
  end
ensure
  db.disconnect
end
