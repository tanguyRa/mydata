package store

// CountExtractions counts the items whose text the store extracts until
// the test ends.
func CountExtractions(t interface{ Cleanup(func()) }) *int {
	n := new(int)
	orig := extractText
	extractText = func(contentType string, content []byte) (string, bool) {
		*n++
		return orig(contentType, content)
	}
	t.Cleanup(func() { extractText = orig })
	return n
}
