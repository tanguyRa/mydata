package extract

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"unicode/utf8"
)

// Table is what CSV finds in CSV content.
type Table struct {
	// Delimiter is the detected field delimiter: ',', ';' or '\t'.
	Delimiter rune
	// Columns are the names in the header row (the first record).
	Columns []string
	// Rows is the number of data records, the header excluded.
	Rows int
}

// CSV parses CSV content: it detects the delimiter, reads the header row
// and counts the data rows. A parse error (say an unterminated quote) is
// returned as an error.
func CSV(content []byte) (Table, error) { return CSVReader(bytes.NewReader(content)) }

// delimiters are the field delimiters CSV detects, the default first.
var delimiters = []byte{',', ';', '\t'}

// headSize is how much of the content delimiter detection looks at, and
// the largest header row: the header is recorded in the log, so a huge one
// (say a long file without newlines) is a parse error rather than a huge
// operation.
const headSize = 64 << 10

// maxRecord bounds a data record, so a parse holds at most about that much
// in memory (an unterminated quote would otherwise read the rest of the
// content as one field).
const maxRecord = 4 << 20

// ErrRecordTooLarge is the parse error of a record longer than the limit.
var ErrRecordTooLarge = errors.New("csv record too large")

// CSVReader is CSV for content of any size, read once, as a stream.
//
// Rules: a leading UTF-8 byte order mark is dropped; the delimiter is the
// one of `,` `;` tab found most often, outside quotes, in the first record
// (`,` when none is); records follow RFC 4180 (quoted fields may hold
// delimiters, doubled quotes and newlines; LF or CRLF line ends); every
// record counts as a row whatever its number of fields (real-world files
// often drop trailing empty fields); quotes are strict (a bare `"` in an
// unquoted field is an error, as reading on would make the table
// ambiguous); blank lines are skipped; the header row is at most 64 KiB
// and a data record at most 4 MiB. Empty content is a table without
// columns or rows. Column names are text like plainText's: UTF-8, else
// Windows-1252.
func CSVReader(r io.Reader) (Table, error) {
	br := bufio.NewReaderSize(r, headSize)
	if bom, _ := br.Peek(3); bytes.Equal(bom, []byte("\xef\xbb\xbf")) {
		br.Discard(3)
	}
	head, _ := br.Peek(headSize)
	t := Table{Delimiter: detectDelimiter(head)}
	lr := &recordLimit{r: br, left: headSize}
	cr := csv.NewReader(lr)
	cr.Comma = t.Delimiter
	cr.FieldsPerRecord = -1
	cr.ReuseRecord = true
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return t, nil
	}
	if err != nil {
		return Table{}, err
	}
	t.Columns = make([]string, len(header))
	for i, c := range header {
		t.Columns[i] = c
		if !utf8.ValidString(c) {
			t.Columns[i] = windows1252([]byte(c))
		}
	}
	for {
		lr.left = maxRecord
		_, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return t, nil
		}
		if err != nil {
			return Table{}, err
		}
		t.Rows++
	}
}

// recordLimit fails a read once left bytes have been read: the caller
// resets left before each record. The csv reader reads ahead in a small
// buffer, so the limit is a bound, not an exact record length.
type recordLimit struct {
	r    io.Reader
	left int
}

func (l *recordLimit) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, ErrRecordTooLarge
	}
	if len(p) > l.left {
		p = p[:l.left]
	}
	n, err := l.r.Read(p)
	l.left -= n
	return n, err
}

// detectDelimiter counts the candidate delimiters outside quotes in the
// first record of head and returns the most frequent one.
func detectDelimiter(head []byte) rune {
	var counts [3]int
	quoted := false
scan:
	for _, c := range head {
		switch {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '\n':
			break scan
		default:
			if i := bytes.IndexByte(delimiters, c); i >= 0 {
				counts[i]++
			}
		}
	}
	best := 0
	for i := range counts {
		if counts[i] > counts[best] {
			best = i
		}
	}
	return rune(delimiters[best])
}
