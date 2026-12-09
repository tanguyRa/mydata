package extract

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strings"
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
// and counts the data rows. A parse error (say an unterminated quote or a
// row with the wrong number of fields) is returned as an error.
func CSV(content []byte) (Table, error) { return CSVReader(bytes.NewReader(content)) }

// delimiters are the field delimiters CSV detects, the default first.
var delimiters = []byte{',', ';', '\t'}

// headSize is how much of the content delimiter detection looks at: the
// header row, unless it is longer.
const headSize = 64 << 10

// CSVReader is CSV for content of any size, read once, as a stream.
//
// Rules: a leading UTF-8 byte order mark is dropped; the delimiter is the
// one of `,` `;` tab found most often, outside quotes, in the first record
// (`,` when none is); records follow RFC 4180 (quoted fields may hold
// delimiters, doubled quotes and newlines; LF or CRLF line ends); every
// record must have as many fields as the header; blank lines are skipped.
// Empty content is a table without columns or rows. Column names are valid
// UTF-8 (invalid bytes replaced).
func CSVReader(r io.Reader) (Table, error) {
	br := bufio.NewReaderSize(r, headSize)
	if bom, _ := br.Peek(3); bytes.Equal(bom, []byte("\xef\xbb\xbf")) {
		br.Discard(3)
	}
	head, _ := br.Peek(headSize)
	t := Table{Delimiter: detectDelimiter(head)}
	cr := csv.NewReader(br)
	cr.Comma = t.Delimiter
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
		t.Columns[i] = strings.ToValidUTF8(c, "�")
	}
	for {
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
