package harness

import (
	"fmt"
	"math/big"
	"strings"
)

// numComparison is a parsed json_num expectation: "<op> <expr>".
type numComparison struct {
	op   string
	expr string
}

var numOps = []string{"<=", ">=", "==", "!=", "<", ">"} // longest first

func parseNumComparison(s string) (numComparison, error) {
	s = strings.TrimSpace(s)
	for _, op := range numOps {
		if strings.HasPrefix(s, op) {
			expr := strings.TrimSpace(s[len(op):])
			if expr == "" {
				return numComparison{}, fmt.Errorf("comparison %q has no right-hand side", s)
			}
			return numComparison{op: op, expr: expr}, nil
		}
	}
	return numComparison{}, fmt.Errorf("comparison %q must start with one of %s", s, strings.Join(numOps, " "))
}

// evalNumExpr evaluates an integer expression: terms joined by + and -,
// each term factors joined by *, each factor an integer with an optional
// KiB/MiB/GiB suffix. Variables must already be expanded.
func evalNumExpr(expr string) (*big.Int, error) {
	total := new(big.Int)
	sign := 1
	rest := strings.TrimSpace(expr)
	for {
		i := strings.IndexAny(rest, "+-")
		term := rest
		if i >= 0 {
			term = rest[:i]
		}
		v, err := evalTerm(term)
		if err != nil {
			return nil, fmt.Errorf("expression %q: %w", expr, err)
		}
		if sign < 0 {
			v.Neg(v)
		}
		total.Add(total, v)
		if i < 0 {
			return total, nil
		}
		sign = 1
		if rest[i] == '-' {
			sign = -1
		}
		rest = rest[i+1:]
	}
}

func evalTerm(term string) (*big.Int, error) {
	prod := big.NewInt(1)
	for _, f := range strings.Split(term, "*") {
		n, err := ParseSize(f)
		if err != nil {
			return nil, err
		}
		prod.Mul(prod, big.NewInt(n))
	}
	return prod, nil
}

func (c numComparison) holds(got, want *big.Int) bool {
	cmp := got.Cmp(want)
	switch c.op {
	case "<":
		return cmp < 0
	case "<=":
		return cmp <= 0
	case ">":
		return cmp > 0
	case ">=":
		return cmp >= 0
	case "==":
		return cmp == 0
	default: // "!="
		return cmp != 0
	}
}

func (r *runner) checkJSONNum(doc any, path, spec string, fail func(string, ...any)) {
	c, err := parseNumComparison(spec)
	if err != nil {
		fail("json_num %s: %v", path, err)
		return
	}
	expr, err := r.expand(c.expr)
	if err != nil {
		fail("json_num %s: %v", path, err)
		return
	}
	want, err := evalNumExpr(expr)
	if err != nil {
		fail("json_num %s: %v", path, err)
		return
	}
	v, ok := lookup(doc, path)
	if !ok {
		fail("json_num %s: missing (want %s %s)", path, c.op, want)
		return
	}
	got, ok := new(big.Int).SetString(scalarString(v), 10)
	if !ok {
		fail("json_num %s: want an integer, got %s", path, show(v))
		return
	}
	if !c.holds(got, want) {
		fail("json_num %s: want %s %s (%s), got %s", path, c.op, want, c.expr, got)
	}
}
