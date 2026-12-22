package main

import "testing"

func TestRebindPostgres(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"simple", "SELECT * FROM licenses WHERE id=? AND status=?", "SELECT * FROM licenses WHERE id=$1 AND status=$2"},
		{"single quoted", "SELECT '?' AS literal, id FROM licenses WHERE id=?", "SELECT '?' AS literal, id FROM licenses WHERE id=$1"},
		{"escaped quote", "SELECT 'it''s ?' WHERE id=?", "SELECT 'it''s ?' WHERE id=$1"},
		{"standard string backslash", String.raw`SELECT '\\?' AS value WHERE id=?`, String.raw`SELECT '\\?' AS value WHERE id=$1`},
		{"escape string backslash", String.raw`SELECT E'\\?' AS value WHERE id=?`, String.raw`SELECT E'\\?' AS value WHERE id=$1`},
		{"double quoted identifier", "SELECT \"?\" FROM t WHERE id=?", "SELECT \"?\" FROM t WHERE id=$1"},
		{"line comment", "SELECT ? -- ignore ?\nFROM t WHERE id=?", "SELECT $1 -- ignore ?\nFROM t WHERE id=$2"},
		{"block comment", "SELECT ? /* ignore ? /* nested ? */ still ? */ WHERE id=?", "SELECT $1 /* ignore ? /* nested ? */ still ? */ WHERE id=$2"},
		{"dollar quote", "SELECT $tag$ ? and ' ? '$tag$ WHERE id=?", "SELECT $tag$ ? and ' ? '$tag$ WHERE id=$1"},
		{"empty dollar quote", "SELECT $$ ? and ' ? ' $$ WHERE id=?", "SELECT $$ ? and ' ? ' $$ WHERE id=$1"},
		{"dollar tag cannot start with digit", "SELECT $1$ WHERE id=?", "SELECT $1$ WHERE id=$1"},
		{"no placeholders", "SELECT 1", "SELECT 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rebindPostgres(tt.in); got != tt.want { t.Fatalf("rebindPostgres() = %q, want %q", got, tt.want) }
		})
	}
}
