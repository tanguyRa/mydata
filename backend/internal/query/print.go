package query

import (
	"strings"
	"time"
)

// String prints e in the filter language, in a canonical form that Parse
// reads back to e: single spaces, ` or ` between Or operands, parentheses
// only where needed, values quoted only when they must be, and dates as a
// period (`date:2024`) when they are one, otherwise as day bounds
// (`date:>=2024-03-15`, `date:2024-01-01..2024-06-30`).
//
// It is how a rewritten filter is saved again (a tag rename rewrites the
// saved filters naming the tag), so the user's spelling is not kept.
func String(e Expr) string {
	var b strings.Builder
	write(&b, e, precAnd)
	return b.String()
}

// Precedences, loosest first: an operand is parenthesised when it binds
// more loosely than its position requires.
const (
	precAnd = iota
	precOr
	precUnary
)

func write(b *strings.Builder, e Expr, prec int) {
	switch e := e.(type) {
	case And:
		writeList(b, e, " ", precAnd, precOr, prec)
	case Or:
		writeList(b, e, " or ", precOr, precUnary, prec)
	case Not:
		b.WriteByte('-')
		write(b, e.X, precUnary)
	case Saved:
		b.WriteString("@" + e.Name)
	case Term:
		b.WriteString(e.Key + ":" + quote(e.Value))
	case Text:
		if e.Phrase {
			b.WriteString(`"` + e.Value + `"`)
		} else {
			b.WriteString(e.Value)
		}
	case Date:
		b.WriteString(KeyDate + ":" + dateString(e))
	}
}

// writeList writes the operands of an And or Or (own precedence own, each
// operand at precedence operand), in parentheses if the context at needs
// tighter binding than own.
func writeList[E Expr](b *strings.Builder, es []E, sep string, own, operand, at int) {
	paren := at > own
	if paren {
		b.WriteByte('(')
	}
	for i, x := range es {
		if i > 0 {
			b.WriteString(sep)
		}
		write(b, x, operand)
	}
	if paren {
		b.WriteByte(')')
	}
}

// quote double-quotes a value that would not read back as one bare value.
func quote(v string) string {
	if v == "" || strings.ContainsAny(v, " \t\n\r()\"") {
		return `"` + v + `"`
	}
	return v
}

const day = "2006-01-02"

// dateString prints the value of a date term. Parse only produces bounds
// at the start of a UTC day, so day bounds are exact.
func dateString(d Date) string {
	from, to := d.From, d.To
	switch {
	case from.IsZero() && to.IsZero():
		return ">=0001-01-01"
	case to.IsZero():
		return ">=" + from.Format(day)
	case from.IsZero():
		return "<" + to.Format(day)
	case from.YearDay() == 1 && to.Equal(from.AddDate(1, 0, 0)):
		return from.Format("2006")
	case from.Day() == 1 && to.Equal(from.AddDate(0, 1, 0)):
		return from.Format("2006-01")
	case to.Equal(from.AddDate(0, 0, 1)):
		return from.Format(day)
	}
	return from.Format(day) + ".." + to.Add(-time.Nanosecond).Format(day)
}
