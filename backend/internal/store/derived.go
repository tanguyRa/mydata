package store

import (
	"bytes"
	"io"

	"github.com/tanguy/mydata/backend/internal/extract"
	"github.com/tanguy/mydata/backend/internal/item"
)

// contentCapture keeps a copy of content being stored, up to
// extract.MaxSize, so what the content declares (derived tags, a content
// date) is extracted once, when a version is stored, without reading its
// chunks back.
type contentCapture struct {
	buf  bytes.Buffer
	over bool // the content is larger than extract.MaxSize
}

func (c *contentCapture) Write(p []byte) (int, error) {
	if !c.over {
		if c.buf.Len()+len(p) > extract.MaxSize {
			c.over = true
			c.buf = bytes.Buffer{}
		} else {
			c.buf.Write(p)
		}
	}
	return len(p), nil
}

// capturing returns r teeing into a new capture when content of
// contentType may declare metadata (Markdown), else r and nil. Other
// content (a CSV included) is not buffered.
func capturing(r io.Reader, contentType string) (io.Reader, *contentCapture) {
	if !extract.Declares(contentType) {
		return r, nil
	}
	c := &contentCapture{}
	return io.TeeReader(r, c), c
}

// derive records on v what the captured content declares.
func (c *contentCapture) derive(v *item.Version, contentType string) {
	if c == nil || c.over {
		return
	}
	x, ok := extract.Extract(contentType, c.buf.Bytes())
	if !ok {
		return
	}
	if len(x.Tags) > 0 {
		v.DerivedTags = x.Tags
	}
	if !x.Date.IsZero() {
		d := x.Date.UTC()
		v.ContentDate = &d
	}
}

// storeVersion stores the content of r (of contentType) in chunks and
// returns the version holding it, with what the content declares (derived
// tags, a content date: Markdown, captured up to extract.MaxSize) and a
// CSV's table (the header and row count, or the parse error: malformed CSV
// is stored all the same), parsed as the content streams by, in a
// goroutine. Every write path (put, a new version, import) stores content
// through it, so they all derive the same.
func (s *Store) storeVersion(r io.Reader, contentType string) (item.Version, error) {
	content, capture := capturing(r, contentType)
	cr := &countingReader{r: content}
	var src io.Reader = cr
	var tables chan *item.Table
	var pw *io.PipeWriter
	if isCSV(contentType) {
		var pr *io.PipeReader
		pr, pw = io.Pipe()
		tables = make(chan *item.Table, 1)
		go func() {
			t, err := extract.CSVReader(pr)
			io.Copy(io.Discard, pr) // drain past a parse error, so Put goes on
			if err != nil {
				tables <- &item.Table{Error: err.Error()}
				return
			}
			tables <- &item.Table{Columns: t.Columns, Rows: t.Rows}
		}()
		src = io.TeeReader(cr, pw)
	}
	ids, err := s.chunks.Put(src)
	v := item.Version{Chunks: ids, Size: cr.n}
	if tables != nil {
		pw.CloseWithError(err) // nil: EOF for the parser
		v.Table = <-tables
	}
	if err != nil {
		return item.Version{}, err
	}
	capture.derive(&v, contentType)
	return v, nil
}
