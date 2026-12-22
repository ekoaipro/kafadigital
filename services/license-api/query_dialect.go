package main

import "strings"

// rebindPostgres converts database/sql question-mark placeholders to PostgreSQL
// positional parameters. It deliberately ignores question marks inside SQL
// string literals, quoted identifiers, comments, and dollar-quoted bodies.
func rebindPostgres(query string) string {
	var out strings.Builder
	out.Grow(len(query) + 16)
	arg := 1
	for i := 0; i < len(query); {
		switch {
		case query[i] == '\'':
			i = copyQuoted(&out, query, i, '\'')
		case query[i] == '"':
			i = copyQuoted(&out, query, i, '"')
		case query[i] == '`':
			i = copyQuoted(&out, query, i, '`')
		case i+1 < len(query) && query[i:i+2] == "--":
			start := i
			for i < len(query) && query[i] != '\n' { i++ }
			out.WriteString(query[start:i])
		case i+1 < len(query) && query[i:i+2] == "/*":
			start := i
			i += 2
			depth := 1
			for i < len(query) && depth > 0 {
				if i+1 < len(query) && query[i:i+2] == "/*" { depth++; i += 2; continue }
				if i+1 < len(query) && query[i:i+2] == "*/" { depth--; i += 2; continue }
				i++
			}
			out.WriteString(query[start:i])
		case query[i] == '$':
			if end, ok := dollarQuoteEnd(query, i); ok {
				out.WriteString(query[i:end])
				i = end
			} else {
				out.WriteByte(query[i]); i++
			}
		case query[i] == '?':
			out.WriteByte('$')
			out.WriteString(itoa(arg))
			arg++
			i++
		default:
			out.WriteByte(query[i]); i++
		}
	}
	return out.String()
}

func copyQuoted(out *strings.Builder, query string, start int, quote byte) int {
	out.WriteByte(query[start])
	// Backslash escapes are enabled for PostgreSQL E'...' strings, but not
	// ordinary strings when standard_conforming_strings is enabled.
	escapeBackslash := false
	if quote == '\'' && start > 0 && (query[start-1] == 'E' || query[start-1] == 'e') {
		escapeBackslash = start == 1 || !isSQLIdentifierByte(query[start-2])
	}
	i := start + 1
	for i < len(query) {
		out.WriteByte(query[i])
		if query[i] == quote {
			if i+1 < len(query) && query[i+1] == quote {
				out.WriteByte(query[i+1]); i += 2; continue
			}
			return i + 1
		}
		if escapeBackslash && query[i] == '\\' && i+1 < len(query) {
			i++
			out.WriteByte(query[i])
		}
		i++
	}
	return i
}

func isSQLIdentifierByte(ch byte) bool {
	return ch == '_' || ch == '

func dollarQuoteEnd(query string, start int) (int, bool) {
	if start >= len(query) || query[start] != '$' { return 0, false }
	rel := strings.IndexByte(query[start+1:], '$')
	if rel < 0 { return 0, false }
	tagBody := query[start+1 : start+1+rel]
	if tagBody != "" {
		for i := 0; i < len(tagBody); i++ {
			ch := tagBody[i]
			letter := ch == '_' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
			digit := ch >= '0' && ch <= '9'
			if !letter && !(digit && i > 0) { return 0, false }
		}
	}
	tag := query[start : start+rel+2]
	closeRel := strings.Index(query[start+len(tag):], tag)
	if closeRel < 0 { return 0, false }
	return start + len(tag) + closeRel + len(tag), true
}

func itoa(n int) string {
	if n == 0 { return "0" }
	var buf [20]byte
	i := len(buf)
	for n > 0 { i--; buf[i] = byte('0' + n%10); n /= 10 }
	return string(buf[i:])
}
 || ch >= 'a' && ch <= 'z' ||
		ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9'
}

func dollarQuoteEnd(query string, start int) (int, bool) {
	if start >= len(query) || query[start] != '$' { return 0, false }
	rel := strings.IndexByte(query[start+1:], '$')
	if rel < 0 { return 0, false }
	tagBody := query[start+1 : start+1+rel]
	if tagBody != "" {
		for i := 0; i < len(tagBody); i++ {
			ch := tagBody[i]
			letter := ch == '_' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z'
			digit := ch >= '0' && ch <= '9'
			if !letter && !(digit && i > 0) { return 0, false }
		}
	}
	tag := query[start : start+rel+2]
	closeRel := strings.Index(query[start+len(tag):], tag)
	if closeRel < 0 { return 0, false }
	return start + len(tag) + closeRel + len(tag), true
}

func itoa(n int) string {
	if n == 0 { return "0" }
	var buf [20]byte
	i := len(buf)
	for n > 0 { i--; buf[i] = byte('0' + n%10); n /= 10 }
	return string(buf[i:])
}
