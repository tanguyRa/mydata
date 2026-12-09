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
// contentType has an extractor, else r and nil.
func capturing(r io.Reader, contentType string) (io.Reader, *contentCapture) {
	if !extract.Has(contentType, 0) {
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
// tags, a content date). Every write path (put, a new version, import)
// stores content through it, so they all derive the same.
func (s *Store) storeVersion(r io.Reader, contentType string) (item.Version, error) {
	content, capture := capturing(r, contentType)
	cr := &countingReader{r: content}
	ids, err := s.chunks.Put(cr)
	if err != nil {
		return item.Version{}, err
	}
	v := item.Version{Chunks: ids, Size: cr.n}
	capture.derive(&v, contentType)
	return v, nil
}
