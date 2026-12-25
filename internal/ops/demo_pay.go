package ops

import (
	"bytes"
	"context"
	"fmt"
	"strconv"

	"codeberg.org/go-pdf/fpdf"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/letter"
)

// demoPay is what came back from the payroll office: two months everyone has
// read, and one from yesterday where a bonus is missing on Tom's.
func (h *HR) demoPay(ctx context.Context) error {
	x := &example{id: map[string]string{}, now: h.Clock().UTC()}
	bonus := hr.Extra{Title: "Prämie für die Messe", Cents: 20000}
	type made struct {
		sub string
		run civil.Date
		ago int
		cut hr.Cut
	}
	var all []made
	var first civil.Date // the oldest that still waits
	if _, err := Look(ctx, h, func(d *hr.Do) (none, error) {
		x.Do = d
		m, err := d.Month(civil.Date{})
		if err != nil {
			return none{}, err
		}
		first = m.First.AddMonths(-1)
		known, err := d.Accounts()
		if err != nil {
			return none{}, err
		}
		for sub := range known {
			w, _, err := d.Who(sub)
			if err != nil {
				return none{}, err
			}
			x.id[sub] = w.ID
			f, err := d.File(w.ID)
			if err != nil {
				return none{}, err
			}
			for back := range 3 {
				run := first.AddMonths(-back)
				if len(f.Terms) == 0 || f.Person.Start.After(run) {
					continue
				}
				b, sums, err := demoSlip(run, f)
				if err != nil {
					return none{}, err
				}
				// The slips of a month lie there from its last day on, the newest came yesterday.
				ago := d.Day().Sub(run.MonthEnd())
				if back == 0 {
					ago = 1
				}
				all = append(all, made{sub, run, ago, hr.Cut{Slip: hr.Slip{Pages: []int{0}, Person: w.ID, Month: run, Sums: sums}, File: string(b)}})
			}
		}
		return none{}, nil
	}); err != nil {
		return err
	}
	cuts := map[civil.Date][]hr.Cut{}
	for _, s := range all {
		f, err := h.k.Files.Put(ctx, "Abrechnung "+s.run.String()[:7]+".pdf", bytes.NewReader([]byte(s.cut.File)))
		if err != nil {
			return err
		}
		s.cut.File = strconv.FormatInt(f.ID, 10)
		cuts[s.run] = append(cuts[s.run], s.cut)
	}
	_, err := Work(ctx, h, func(d *hr.Do) (none, error) {
		x.Do = d
		sent := d.Day().Sub(first.MonthEnd())
		bonus.Person, bonus.Month = x.id["tom"], first
		did[hr.Extra](x)(x.as("rita", sent).KeepExtra(bonus))
		did[hr.Month](x)(x.as("rita", sent).HandOver(first, "lohn@steuerbuero.example"))
		for run, l := range cuts {
			ago := 1
			if run != first {
				ago = d.Day().Sub(run.MonthEnd())
			}
			did[[]string](x)(x.as("", ago).KeepPayslips(run, l))
			if run == first {
				continue
			}
			for _, s := range did[[]hr.Payslip](x)(x.as("rita", ago).HandOut(run, nil)) {
				for sub, id := range x.id {
					if id == s.Person {
						did[none](x)(none{}, x.as(sub, ago).OpenPayslip(s.ID))
					}
				}
			}
		}
		x.papers()
		return none{}, x.err
	})
	return err
}

// demoSlip draws a payslip the way payroll programs print them. The taxes on
// it are made up.
func demoSlip(run civil.Date, f hr.File, more ...hr.Extra) ([]byte, []int64, error) {
	p, t := f.Person, f.Terms[len(f.Terms)-1]
	gross, what := t.Pay, "Gehalt"
	if t.PayPer == "hour" {
		hours := int64(t.Week.Weekly()) * 13 / 3
		gross, what = t.Pay*hours/60, fmt.Sprintf("Stundenlohn %d,%02d x %s", hours/60, hours%60*100/60, euros(t.Pay))
	}
	w := fpdf.New("P", "mm", "A4", "")
	w.AddUTF8FontFromBytes("inter", "", letter.Regular)
	w.AddUTF8FontFromBytes("inter", "B", letter.Bold)
	w.SetCreationDate(run.MonthEnd().Time())
	w.SetModificationDate(run.MonthEnd().Time())
	w.SetMargins(18, 16, 18)
	w.AddPage()
	font := func(style string, size float64) { w.SetFont("inter", style, size) }
	font("", 8.5)
	w.CellFormat(100, 4.5, "Bäckerei Krume GmbH, Beispielweg 12, 10999 Berlin", "", 0, "L", false, 0, "")
	w.CellFormat(74, 4.5, "Seite 1", "", 1, "R", false, 0, "")
	w.Ln(8)
	font("B", 13)
	m := hr.MonthName(run).DE
	w.CellFormat(174, 7, fmt.Sprintf("Abrechnung der Brutto/Netto-Bezüge für %s %d", m, run.Year()), "", 1, "L", false, 0, "")
	w.Ln(5)
	font("", 10)
	w.MultiCell(80, 5, p.Name+"\n"+p.Street+"\n"+p.Town, "", "L", false)
	w.Ln(6)
	facts := [][2]string{{"Personal-Nr.", p.Number}, {"Eintritt", p.Start.Time().Format("02.01.2006")}, {"Geboren", p.Born.Time().Format("02.01.2006")}, {"Steuerklasse", "1"}, {"Krankenkasse", "Beispielkasse"}, {"SV-Nummer", f.PayFacts.SocialNo}}
	for i, x := range facts {
		if i%3 == 0 && i > 0 {
			w.Ln(10.5)
		}
		left, top := 18+float64(i%3)*58, w.GetY()
		w.SetXY(left, top)
		font("", 7.5)
		w.SetTextColor(110, 110, 110)
		w.CellFormat(58, 4, x[0], "", 2, "L", false, 0, "")
		font("", 9.5)
		w.SetTextColor(20, 20, 20)
		w.CellFormat(58, 5, x[1], "", 0, "L", false, 0, "")
		w.SetY(top)
	}
	w.Ln(16)
	var sums []int64
	line := func(style, name string, cents int64, minus string) {
		sums = append(sums, cents)
		font(style, 9.5)
		w.CellFormat(134, 6.6, name, "B", 0, "L", false, 0, "")
		w.CellFormat(40, 6.6, euros(cents)+minus, "B", 1, "R", false, 0, "")
	}
	w.SetDrawColor(210, 210, 210)
	if t.PayPer == "hour" {
		sums = append(sums, t.Pay)
	}
	line("", what, gross, "")
	for _, e := range more {
		line("", e.Title, e.Cents, "")
		gross += e.Cents
	}
	line("B", "Gesamt-Brutto", gross, "")
	w.Ln(5)
	net := gross
	if t.Kind != "mini" {
		tax := max(0, (gross-130000)*19/100)
		for _, x := range []struct {
			name string
			of   int64
		}{{"Lohnsteuer", tax}, {"Krankenversicherung", gross * 87 / 1000}, {"Rentenversicherung", gross * 93 / 1000}, {"Arbeitslosenversicherung", gross * 13 / 1000}, {"Pflegeversicherung", gross * 24 / 1000}} {
			if x.of > 0 {
				line("", x.name, x.of, "-")
				net -= x.of
			}
		}
	}
	line("B", "Netto-Verdienst", net, "")
	w.Ln(5)
	line("B", "Auszahlungsbetrag", net, "")
	w.Ln(8)
	font("", 8)
	w.SetTextColor(110, 110, 110)
	w.MultiCell(174, 4.2, "Überweisung auf das Konto mit der Endung "+f.PayFacts.IBAN[max(0, len(f.PayFacts.IBAN)-4):]+".\nBeispiel aus einer erfundenen Bäckerei. Steuern und Beiträge sind ausgedacht.", "", "L", false)
	var b bytes.Buffer
	err := w.Output(&b)
	return b.Bytes(), sums, err
}

func euros(cents int64) string {
	s := strconv.FormatInt(cents/100, 10)
	if len(s) > 3 {
		s = s[:len(s)-3] + "." + s[len(s)-3:]
	}
	return fmt.Sprintf("%s,%02d", s, cents%100)
}
