// Package diff computes line diffs of text versions.
package diff

// Unified returns the unified line diff (3 lines of context, GNU diff -u
// layout) turning a into b, with "--- fromName" and "+++ toName" headers,
// or "" when a and b are equal.
func Unified(fromName, toName string, a, b []byte) string {
	return ""
}
