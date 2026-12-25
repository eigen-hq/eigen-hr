// Package letter writes the company's papers as PDFs: a quiet head with name and address, the words,
// who stands behind them, the address and the page at the foot. What the words may hold is the
// Markdown the app's papers are written in: headings, paragraphs, lists, bold.
package letter

import (
	"bytes"
	_ "embed"
	"strconv"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// Inter (SIL Open Font License 1.1, fonts/OFL.txt), upright in two weights, with the letters of
// every name in Europe and of Vietnam.
var (
	//go:embed fonts/regular.ttf
	Regular []byte
	//go:embed fonts/bold.ttf
	Bold []byte
)

// Sheet is one paper.
type Sheet struct {
	Lang                  string
	Company, Street, Town string
	// Day stands at the right above the title, as it is to be read: "Berlin, 3. November 2026".
	Day   string
	Title string
	Words string
	// Sign is who stands behind the paper, line by line, with room for a signature above.
	Sign []string
	// Note is small print under it.
	Note string
	Made time.Time
}

const (
	left, right, top, bottom = 25.0, 22.0, 20.0, 26.0
	width                    = 210 - left - right
	size, lead               = 10.5, 5.6
)

type writer struct {
	*fpdf.Fpdf
	src []byte
}

// PDF writes the paper on A4.
func PDF(s Sheet) ([]byte, error) {
	w := writer{fpdf.New("P", "mm", "A4", ""), []byte(s.Words)}
	w.AddUTF8FontFromBytes("inter", "", Regular)
	w.AddUTF8FontFromBytes("inter", "B", Bold)
	w.SetTitle(s.Title, true)
	w.SetAuthor(s.Company, true)
	w.SetLang(s.Lang)
	w.SetCreationDate(s.Made)
	w.SetModificationDate(s.Made)
	w.SetMargins(left, top, right)
	w.SetAutoPageBreak(true, bottom)
	w.AliasNbPages("{all}")
	address := strings.Join(filled(s.Street, s.Town), ", ")
	w.SetFooterFunc(func() {
		w.SetY(-16)
		w.font("", 8, 130)
		w.CellFormat(width-25, 4, strings.Join(filled(s.Company, address), " | "), "", 0, "L", false, 0, "")
		w.CellFormat(25, 4, strconv.Itoa(w.PageNo())+" / {all}", "", 0, "R", false, 0, "")
	})
	w.AddPage()

	w.font("B", 13, 20)
	w.MultiCell(width, 6.5, s.Company, "", "L", false)
	if address != "" {
		w.font("", 9, 110)
		w.CellFormat(width, 5, address, "", 1, "L", false, 0, "")
	}
	w.Ln(3)
	w.SetDrawColor(215, 215, 215)
	w.SetLineWidth(.2)
	w.Line(left, w.GetY(), left+width, w.GetY())
	w.Ln(14)
	if s.Day != "" {
		w.font("", size, 60)
		w.CellFormat(width, lead, s.Day, "", 1, "R", false, 0, "")
		w.Ln(8)
	}
	w.font("B", 15, 20)
	w.MultiCell(width, 7.2, s.Title, "", "L", false)
	w.Ln(5)

	doc := goldmark.DefaultParser().Parse(text.NewReader(w.src))
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		w.block(n, 0)
	}
	if len(s.Sign) > 0 {
		w.room(38)
		w.Ln(20)
		for i, l := range s.Sign {
			w.font(map[bool]string{true: "B"}[i == 0], size, 30)
			w.MultiCell(width, lead, l, "", "L", false)
		}
	}
	if s.Note != "" {
		w.room(14)
		w.Ln(6)
		w.font("", 8.5, 110)
		w.MultiCell(width, 4.4, s.Note, "", "L", false)
	}
	var b bytes.Buffer
	err := w.Output(&b)
	return b.Bytes(), err
}

func filled(l ...string) (out []string) {
	for _, s := range l {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (w writer) font(style string, size float64, grey int) {
	w.SetFont("inter", style, size)
	w.SetTextColor(grey, grey, grey)
}

// room starts a new page when less than this is left on this one.
func (w writer) room(mm float64) {
	if w.GetY()+mm > 297-bottom {
		w.AddPage()
	}
}

func (w writer) block(n ast.Node, in float64) {
	switch n := n.(type) {
	case *ast.Heading:
		w.room(20)
		w.Ln(2.5)
		w.font("B", 11.5, 20)
		w.inline(n, "B", 11.5)
		w.Ln(lead + 2)
	case *ast.List:
		at := n.Start
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			mark := "•"
			if n.IsOrdered() {
				mark = strconv.Itoa(at) + "."
				at++
			}
			w.font("", size, 30)
			w.SetX(left + in)
			w.CellFormat(6, lead, mark, "", 0, "L", false, 0, "")
			w.SetLeftMargin(left + in + 6)
			for b := c.FirstChild(); b != nil; b = b.NextSibling() {
				w.block(b, in+6)
			}
			w.SetLeftMargin(left + in)
			w.SetX(left + in)
		}
		w.Ln(2)
	case *ast.ThematicBreak:
		w.Ln(3)
		w.Line(left, w.GetY(), left+width, w.GetY())
		w.Ln(5)
	case *ast.TextBlock: // an item of a list that stands close
		w.inline(n, "", size)
		w.Ln(lead)
	case *ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock:
		w.font("", size, 30)
		for i := range n.Lines().Len() {
			at := n.Lines().At(i)
			w.Write(lead, string(at.Value(w.src)))
		}
		w.Ln(lead)
	default:
		if n.Type() == ast.TypeBlock && n.FirstChild() != nil && n.FirstChild().Type() == ast.TypeBlock {
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				w.block(c, in)
			}
			return
		}
		w.inline(n, "", size)
		w.Ln(lead + 3)
	}
}

func (w writer) inline(n ast.Node, style string, size float64) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			w.font(style, size, 30)
			w.Write(lead, string(c.Value(w.src)))
			switch {
			case c.HardLineBreak():
				w.Ln(lead)
			case c.SoftLineBreak():
				w.Write(lead, " ")
			}
		case *ast.String:
			w.font(style, size, 30)
			w.Write(lead, string(c.Value))
		case *ast.AutoLink:
			w.Write(lead, string(c.Label(w.src)))
		case *ast.Emphasis:
			if c.Level == 2 {
				w.inline(c, "B", size)
			} else {
				w.inline(c, style, size)
			}
		default:
			w.inline(c, style, size)
		}
	}
}
