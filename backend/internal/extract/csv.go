package extract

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
//
// TODO(M1-09): not implemented yet (RED stub).
func CSV(content []byte) (Table, error) {
	return Table{}, nil
}
