package item

// Table is the metadata of a CSV version: its column names (the header
// row) and its number of data rows. Error, when set, says why the content
// could not be parsed as CSV (the version is stored and text-indexed all
// the same); Columns and Rows are then not meaningful.
type Table struct {
	Columns []string `json:"columns,omitempty"`
	Rows    int      `json:"rows"`
	Error   string   `json:"error,omitempty"`
}
