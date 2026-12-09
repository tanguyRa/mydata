package query

// Saved is a reference to a saved filter, written `@<name>` (`@invoices`).
// The parser only names it; the store resolves it to the saved filter's
// expression.
type Saved struct {
	Name string
}

func (Saved) expr() {}
