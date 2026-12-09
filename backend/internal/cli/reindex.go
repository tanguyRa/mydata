package cli

import (
	"fmt"
	"io"
)

// reindexResult is {"items": n, "text_indexed": n}.
type reindexResult struct {
	Items       int `json:"items"`
	TextIndexed int `json:"text_indexed"`
}

func (r reindexResult) human(w io.Writer) {
	fmt.Fprintf(w, "reindexed %d items (%d with text)\n", r.Items, r.TextIndexed)
}

// runReindex drops the index and rebuilds it from the operation log and
// the chunk store.
func runReindex(e *env, args []string) (result, error) {
	if _, err := parseFlags(flags("reindex"), args, 0, 0); err != nil {
		return nil, err
	}
	s, err := e.openStore()
	if err != nil {
		return nil, err
	}
	st, err := s.Reindex()
	if err != nil {
		return nil, err
	}
	return reindexResult{Items: st.Items, TextIndexed: st.TextIndexed}, nil
}
