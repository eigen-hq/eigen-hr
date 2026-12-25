// Package payroll hands a month over to whoever runs the payroll: the tax
// adviser, or a payroll program. It never works out pay itself.
package payroll

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
)

// Row is one person's month.
type Row struct {
	Person  string  `json:"person"`
	Number  string  `json:"number"` // the personnel number in the payroll
	Name    string  `json:"name"`
	Hourly  bool    `json:"hourly"` // paid by the hour, so the hours are what counts
	Due     int     `json:"due"`    // minutes expected
	Worked  int     `json:"worked"`
	Extra   int     `json:"extra"` // minutes of overtime to be paid out, not taken as time off
	Leave   float64 `json:"leave"`
	Sick    float64 `json:"sick"`   // working days with pay
	SickNo  float64 `json:"sickNo"` // working days the health insurance pays
	Child   float64 `json:"child"`  // working days at home with a sick child the health insurance pays
	Unpaid  float64 `json:"unpaid"`
	Sunday  int     `json:"sunday"` // minutes worked on Sundays
	Holiday int     `json:"holiday"`
	Night   int     `json:"night"` // minutes between eight in the evening and six
	Away    []Away  `json:"away,omitempty"`
}

// Away is one absence as the payroll wants it, day by day.
type Away struct {
	Kind string     `json:"kind"` // leave, sick, sick-unpaid, cure, cure-unpaid, child-paid, child, care-paid, care, unpaid, parental, maternity
	From civil.Date `json:"from"`
	To   civil.Date `json:"to"`
	Half bool       `json:"half,omitempty"`
	// Ask: with earlier sicknesses it is over six weeks within twelve months.
	// If it is the same illness, the health insurance pays: ask it.
	Ask bool `json:"ask,omitempty"`
	// Work: the sickness comes from an accident at work or on the way there. The
	// health insurance asks for it before it pays a part of the pay back.
	Work bool `json:"work,omitempty"`
}

// Month is what goes to the payroll.
type Month struct {
	First civil.Date // the first of the month
	Rows  []Row
}

// Setup is how the payroll knows the company. The wage types are the
// adviser's own numbers; one that is empty leaves its line out.
type Setup struct {
	Adviser string `json:"adviser"` // Beraternummer
	Client  string `json:"client"`  // Mandantennummer
	Hours   string `json:"hours"`   // wage type for hours of people paid by the hour
	Extra   string `json:"extra"`
	Sunday  string `json:"sunday"`
	Holiday string `json:"holiday"`
	Night   string `json:"night"`
}

// Missing says what the DATEV files cannot do without.
func (s Setup) Missing() (out []string) {
	if n := len(s.Adviser); n < 4 || n > 7 || !digits(s.Adviser) {
		out = append(out, "adviser")
	}
	if n := len(s.Client); n < 1 || n > 5 || !digits(s.Client) {
		out = append(out, "client")
	}
	return out
}

func digits(s string) bool { return strings.Trim(s, "0123456789") == "" }

func num(v float64) string       { return strings.Replace(strconv.FormatFloat(v, 'f', 2, 64), ".", ",", 1) }
func hours(min int) string       { return num(float64(min) / 60) }
func german(d civil.Date) string { return d.Time().Format("02.01.2006") }

// ansi writes text as Windows-1252 with line ends the programs want.
func ansi(s string) []byte {
	var b bytes.Buffer
	special := map[rune]byte{'€': 0x80, '‚': 0x82, '„': 0x84, '…': 0x85, 'Š': 0x8a, 'Ž': 0x8e, '‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94, '–': 0x96, '—': 0x97, 'š': 0x9a, 'ž': 0x9e, 'Ÿ': 0x9f}
	for _, r := range strings.ReplaceAll(s, "\n", "\r\n") {
		switch c, ok := special[r]; {
		case r < 0x80 || r >= 0xa0 && r <= 0xff:
			b.WriteByte(byte(r))
		case ok:
			b.WriteByte(c)
		default:
			b.WriteByte('?')
		}
	}
	return b.Bytes()
}

// cell keeps a value from being read as a formula and from breaking the row.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) && !digits(strings.NewReplacer(",", "", "-", "").Replace(s)) {
		s = "'" + s
	}
	if strings.ContainsAny(s, ";\"\n\r") {
		s = `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

// Line is a row of a table that spreadsheet programs open.
func Line(v []string) string {
	out := make([]string, len(v))
	for i := range v {
		out[i] = cell(v[i])
	}
	return strings.Join(out, ";") + "\r\n"
}

// Table is the month as a table a person reads, for any payroll. UTF-8 with a
// mark, so spreadsheet programs show umlauts.
func (m Month) Table() []byte {
	var b strings.Builder
	b.WriteString("\ufeff")
	line := func(v ...string) { b.WriteString(Line(v)) }
	line("Personalnummer", "Name", "Monat", "Sollstunden", "Iststunden", "Überstunden zur Auszahlung", "Urlaubstage", "Krankheitstage mit Lohnfortzahlung", "Krankheitstage ohne Lohnfortzahlung", "Tage Kind krank ohne Lohnfortzahlung", "Unbezahlte Tage", "Sonntagsstunden", "Feiertagsstunden", "Nachtstunden", "Abwesend")
	for _, r := range m.Rows {
		away := make([]string, len(r.Away))
		for i, a := range r.Away {
			away[i] = kinds[a.Kind] + " " + german(a.From)
			if a.To != a.From {
				away[i] += " bis " + german(a.To)
			}
			if a.Half {
				away[i] += " (halber Tag)"
			}
			if a.Work {
				away[i] += " (Arbeitsunfall)"
			}
			if a.Ask {
				away[i] += " (bitte Vorerkrankungen bei der Krankenkasse abfragen)"
			}
		}
		line(r.Number, r.Name, m.First.Time().Format("01/2006"), hours(r.Due), hours(r.Worked), hours(r.Extra), num(r.Leave), num(r.Sick), num(r.SickNo), num(r.Child), num(r.Unpaid), hours(r.Sunday), hours(r.Holiday), hours(r.Night), strings.Join(away, ", "))
	}
	return []byte(b.String())
}

var kinds = map[string]string{"leave": "Urlaub", "sick": "Krank", "sick-unpaid": "Krank ohne Lohnfortzahlung", "cure": "Kur oder Reha mit Lohnfortzahlung", "cure-unpaid": "Kur oder Reha ohne Lohnfortzahlung", "child-paid": "Kind krank mit Lohnfortzahlung", "child": "Kind krank ohne Lohnfortzahlung", "care-paid": "Pflege mit Lohnfortzahlung", "care": "Pflege ohne Lohnfortzahlung", "unpaid": "Unbezahlt frei", "parental": "Elternzeit", "maternity": "Mutterschutz"}

// wage is every amount of hours with its wage type.
func (s Setup) wage(r Row) (out [][2]string) {
	add := func(kind string, min int) {
		if kind != "" && min > 0 {
			out = append(out, [2]string{kind, hours(min)})
		}
	}
	if r.Hourly {
		add(s.Hours, r.Worked)
	}
	add(s.Extra, r.Extra)
	add(s.Sunday, r.Sunday)
	add(s.Holiday, r.Holiday)
	add(s.Night, r.Night)
	return out
}

// LODAS is the import file of DATEV LODAS: hours as key 01, days of leave as
// 71 and days sick as 72, both without a wage type.
func (m Month) LODAS(s Setup) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "[Allgemein]\nZiel=LODAS\nVersion_SST=1.0\nBeraterNr=%s\nMandantenNr=%s\nDatumsformat=TT.MM.JJJJ\nStringbegrenzer='\n\n", s.Adviser, s.Client)
	b.WriteString("[Satzbeschreibung]\n1;u_lod_bwd_buchung_standard;abrechnung_zeitraum#bwd;bs_wert_butab#bwd;pnr#bwd;la_eigene#bwd;bs_nr#bwd;\n\n[Bewegungsdaten]\n")
	at := german(m.First)
	for _, r := range m.Rows {
		for _, w := range s.wage(r) {
			fmt.Fprintf(&b, "1;%s;%s;%s;%s;01;\n", at, w[1], r.Number, w[0])
		}
		if r.Leave > 0 {
			fmt.Fprintf(&b, "1;%s;%s;%s;;71;\n", at, num(r.Leave), r.Number)
		}
		if n := r.Sick + r.SickNo; n > 0 {
			fmt.Fprintf(&b, "1;%s;%s;%s;;72;\n", at, num(n), r.Number)
		}
	}
	return ansi(b.String())
}

// LuG is the import file of DATEV Lohn und Gehalt: a line per day away with
// its key, a line per amount of hours with its wage type. The program reads
// the columns as its own import description names them, so the adviser sets
// that up once: personnel number, day, key, wage type, hours, days.
func (m Month) LuG(s Setup) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "%s;%s;%s\n", s.Adviser, s.Client, m.First.Time().Format("01/2006"))
	keys := map[string]string{"leave": "U", "sick": "K", "sick-unpaid": "KO", "cure": "K", "cure-unpaid": "KO", "child": "KK", "unpaid": "UU"}
	month := civil.Span{From: m.First, To: m.First.MonthEnd()}
	for _, r := range m.Rows {
		for _, a := range r.Away {
			key := keys[a.Kind]
			in, ok := (civil.Span{From: a.From, To: a.To}).Cut(month)
			if key == "" || !ok {
				continue
			}
			days := "1,00"
			if a.Half {
				days = "0,50"
			}
			for d := range in.Each {
				fmt.Fprintf(&b, "%s;%02d;%s;;;%s\n", r.Number, d.Day(), key, days)
			}
		}
		for _, w := range s.wage(r) {
			fmt.Fprintf(&b, "%s;01;;%s;%s;\n", r.Number, w[0], w[1])
		}
	}
	return ansi(b.String())
}
