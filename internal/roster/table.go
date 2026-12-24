// Package roster reads a list of the people of a company as they come: an
// export of the payroll office, somebody's own spreadsheet, rows pasted into a
// field. Rules find out which column is what and how a value is meant; what
// they do not understand is said, never guessed.
package roster

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/thedatashed/xlsxreader"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

// Table is rows of cells as they stand in the file.
type Table [][]string

var (
	// ErrOld says that the file is a spreadsheet in a format nothing here opens.
	ErrOld = errors.New("a spreadsheet of an old or other kind")
	// ErrBig says that a file is far larger than a list of people is.
	ErrBig = errors.New("more than a list of people")
)

const (
	maxRows  = 5000
	maxCells = 100
	maxBytes = 64 << 20
)

// Open reads a spreadsheet or a text with columns. ok is false when it is
// neither, such as a letter or a picture.
func Open(name string, data []byte) (t Table, ok bool, err error) {
	name = strings.ToLower(name)
	switch {
	case bytes.HasPrefix(data, []byte("PK")):
		if strings.HasSuffix(name, ".ods") {
			return nil, true, ErrOld
		}
		return workbook(data)
	case bytes.HasPrefix(data, []byte("\xd0\xcf\x11\xe0")): // .xls, before 2007
		return nil, true, ErrOld
	case strings.HasSuffix(name, ".csv") || strings.HasSuffix(name, ".tsv") || strings.HasSuffix(name, ".txt"):
		t, ok = Text(decode(data))
		return t, ok, nil
	}
	return nil, false, nil
}

func workbook(data []byte) (Table, bool, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, false, err
	}
	var size uint64
	is := false
	for _, f := range z.File {
		size += f.UncompressedSize64
		is = is || f.Name == "xl/workbook.xml"
	}
	if !is {
		return nil, false, nil
	}
	if size > maxBytes {
		return nil, true, ErrBig
	}
	x, err := xlsxreader.NewReaderZip(z)
	if err != nil {
		return nil, true, err
	}
	// The sheet with the people is the one with a header that says so.
	var best Table
	most := -1
	for _, s := range x.Sheets {
		t := Table{}
		var bad error
		for r := range x.ReadRows(s) { // to the end, or its reader never stops
			if r.Error != nil {
				bad = r.Error
			}
			if len(t) >= maxRows || r.Error != nil {
				continue
			}
			row := []string{}
			for _, c := range r.Cells {
				if i := c.ColumnIndex(); i < maxCells {
					for len(row) <= i {
						row = append(row, "")
					}
					row[i] = strings.TrimSpace(c.Value)
				}
			}
			t = append(t, row)
		}
		if bad != nil {
			return nil, true, bad
		}
		if _, cols, _ := t.Head(); len(cols) > most {
			best, most = t, len(cols)
		}
	}
	return best, true, nil
}

// decode makes text of a file whatever Windows program wrote it.
func decode(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\xff\xfe")) || bytes.HasPrefix(b, []byte("\xfe\xff")):
		if out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(b); err == nil {
			return string(out)
		}
	case utf8.Valid(b):
		return strings.TrimPrefix(string(b), "\ufeff")
	}
	out, _ := charmap.Windows1252.NewDecoder().Bytes(b)
	return string(out)
}

// Text reads rows out of a text: an export, or what somebody copied from a
// spreadsheet. ok is false for a text without columns.
func Text(s string) (Table, bool) {
	s = strings.TrimSpace(s)
	start := strings.Join(strings.SplitN(s, "\n", 11)[:min(10, strings.Count(s, "\n")+1)], "\n")
	sep, n := rune(0), 0
	for _, r := range "\t;|," {
		if c := strings.Count(start, string(r)); c > n {
			sep, n = r, c
		}
	}
	if sep == 0 {
		return nil, false
	}
	r := csv.NewReader(strings.NewReader(s))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes, r.TrimLeadingSpace = sep, -1, true, sep != '\t'
	all, err := r.ReadAll()
	if err != nil {
		return nil, false
	}
	t := Table{}
	wide := map[int]int{}
	for _, row := range all[:min(len(all), maxRows)] {
		for i := range row {
			row[i] = strings.TrimSpace(row[i])
		}
		wide[len(row)]++
		t = append(t, row[:min(len(row), maxCells)])
	}
	// A letter has commas too, but not the same number in every line.
	same := 0
	for n, lines := range wide {
		if n > 1 {
			same = max(same, lines)
		}
	}
	return t, same*2 >= len(t)
}

// Head finds the row that names the columns: which column is which field, and
// the names nothing here understands. No columns: there is no such row.
func (t Table) Head() (row int, cols map[string]int, strange []int) {
	cols = map[string]int{}
	for i, r := range t[:min(len(t), 12)] {
		got := map[string]int{}
		for j, c := range r {
			if f := Field(c); f != "" {
				if _, twice := got[f]; !twice {
					got[f] = j
				}
			}
		}
		if len(got) > len(cols) {
			row, cols = i, got
		}
	}
	if len(cols) < 2 {
		return 0, map[string]int{}, nil
	}
	for j, c := range t[row] {
		if c != "" && Field(c) == "" {
			strange = append(strange, j)
		}
	}
	return row, cols, strange
}

// Rows are the lines below the header, as values by field.
func (t Table) Rows(head int, cols map[string]int) []map[string]string {
	out := []map[string]string{}
	for _, r := range t[min(head+1, len(t)):] {
		m := map[string]string{}
		for f, j := range cols {
			if j < len(r) && r[j] != "" {
				m[f] = r[j]
			}
		}
		if len(m) > 0 {
			out = append(out, m)
		}
	}
	return out
}

// Shape shows how a value is written and not what it says: 1.4.2018 is
// 9.9.9999, so somebody can tell a column's kind without seeing whose it is.
func Shape(s string) string {
	var b strings.Builder
	for _, r := range s[:min(len(s), 40)] {
		switch {
		case r >= '0' && r <= '9':
			b.WriteByte('9')
		case slices.Contains([]rune(" .,;:/-+%€$()"), r):
			b.WriteRune(r)
		default:
			b.WriteByte('a')
		}
	}
	return b.String()
}
