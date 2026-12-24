package roster

import (
	"archive/zip"
	"bytes"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func TestValues(t *testing.T) {
	for in, want := range map[string]string{
		"1.4.2018": "2018-04-01", "01.04.18": "2018-04-01", "2018-04-01": "2018-04-01", "2018-04-01T00:00:00Z": "2018-04-01", "01/04/2018": "2018-04-01",
		"1. April 2018": "2018-04-01", "April 1, 2018": "2018-04-01", "1 Mrz 2018": "2018-03-01", "März 2018": "2018-03-01", "04/2018": "2018-04-01", "43191": "2018-04-01", "5.5.79": "1979-05-05",
	} {
		if d, ok := Date(in); !ok || d.String() != want {
			t.Errorf("%q is %v, %v", in, d, ok)
		}
	}
	for _, in := range []string{"31.2.2018", "bald", "2018", "13/13/2018", ""} {
		if d, ok := Date(in); ok {
			t.Errorf("%q became %v", in, d)
		}
	}
	for in, want := range map[string]float64{
		"3.180,00 €": 3180, "3,180.00": 3180, "3180": 3180, "3.180": 3180, "14,60": 14.6, "14.60 €/h": 14.6, "€ 2.500": 2500, "38,5 h": 38.5, "173,33": 173.33, "173.33": 173.33,
		"-4:30": -4.5, "12:15": 12.25, "1.234.567": 1234567, "0,125": 0.125, "80 %": 80, "2 980,50 EUR": 2980.5, "28 Tage": 28, "+7,5": 7.5, "14.6": 14.6, "3180.5": 3180.5,
	} {
		if v, ok := Amount(in); !ok || v < want-1e-9 || v > want+1e-9 {
			t.Errorf("%q is %v, %v", in, v, ok)
		}
	}
	for _, in := range []string{"viel", "1-2", "20-25 h", "ca. 20"} {
		if v, ok := Amount(in); ok {
			t.Errorf("%q became %v", in, v)
		}
	}
	for in, want := range map[string]string{"Eintrittsdatum": Start, "Gehalt (EUR)": Pay, "Std./Woche": Hours, "Straße": Street, "Resturlaub 2026": "", "Urlaubstage / Jahr": Leave, "Personal-Nr.": Number, "Stunden pro Woche": Hours, "SV-Nummer": SocialNo, "Lieblingsfarbe": ""} {
		if got := Field(in); got != want {
			t.Errorf("%q is %q", in, got)
		}
	}
	if s := Shape("Tom, 1.4.2018 €"); s != "aaa, 9.9.9999 €" {
		t.Error(s)
	}
}

func TestLists(t *testing.T) {
	// What a payroll program puts out: Windows letters, a title above the header.
	raw := "Mitarbeiterliste Bäckerei Krume;;;;;;;\n;;;;;;;\nPersonal-Nr.;Name;Vorname;Eintritt;Austritt;Wochenstunden;Bruttogehalt;Urlaubsanspruch;Schuhgröße\n101;Brandt;Tom;01.03.2021;;38,00;2.890,00;28;44\n102;Weiß;Carla;15.08.2016;;;17,50;28;\n"
	win, _ := charmap.Windows1252.NewEncoder().String(raw)
	tab, ok, err := Open("Liste.CSV", []byte(win))
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	head, cols, strange := tab.Head()
	if head != 1 && head != 2 || len(cols) != 8 || len(strange) != 1 || tab[head][strange[0]] != "Schuhgröße" {
		t.Fatalf("head %d, %v, strange %v in %q", head, cols, strange, tab)
	}
	rows := tab.Rows(head, cols)
	tom, carla := Make(rows[0], 40), Make(rows[1], 40)
	if tom.Name != "Tom Brandt" || tom.Start.String() != "2021-03-01" || tom.Hours != 38 || *tom.Pay != 289000 || tom.PayPer != "month" || *tom.Leave != 28 || tom.Number != "101" || !tom.End.IsZero() || tom.Unclear != nil {
		t.Errorf("%+v", tom)
	}
	if carla.Name != "Carla Weiß" || carla.PayPer != "hour" || *carla.Pay != 1750 || carla.Hours != 0 {
		t.Errorf("%+v", carla)
	}

	// Copied out of a spreadsheet, in someone's own words.
	tab, ok = Text("Mitarbeiter\tdabei seit\tUmfang\tVertragsart\tbefristet bis\tVorgesetzte\tProbezeit bis\n" +
		"Novak, Mia\t1. Mai 2023\t75 %\tTeilzeit\t\tVogt, Lena\tdemnächst\nAli Demir\t2020-02-01\t100%\tbefristet\t31.1.2027\t-\t\n")
	if !ok {
		t.Fatal("no table")
	}
	head, cols, _ = tab.Head()
	rows = tab.Rows(head, cols)
	mia, ali := Make(rows[0], 40), Make(rows[1], 40)
	if mia.Name != "Mia Novak" || mia.Hours != 30 || mia.Kind != "open" || mia.Lead != "Lena Vogt" || len(mia.Unclear) != 1 || mia.Unclear[0] != (Unclear{Trial, "demnächst"}) {
		t.Errorf("%+v", mia)
	}
	if ali.Kind != "fixed" || ali.Until.String() != "2027-01-31" || ali.Hours != 40 {
		t.Errorf("%+v", ali)
	}

	for _, s := range []string{"Hallo, hier die Leute:\nTom seit 2021, Mia seit 2023,\nund Ali", "Tom Brandt", ""} {
		if tab, ok := Text(s); ok {
			if _, cols, _ := tab.Head(); len(cols) > 0 {
				t.Errorf("%q is a table: %v", s, cols)
			}
		}
	}
}

func TestWorkbook(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range map[string]string{
		"[Content_Types].xml":        `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Notizen" sheetId="1" r:id="rId1"/><sheet name="Team" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`,
		"xl/sharedStrings.xml":       `<sst><si><t>Name</t></si><si><t>Eintritt</t></si><si><t>Stunden</t></si><si><t>Tom Brandt</t></si><si><t>Einkaufsliste</t></si></sst>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>4</v></c></row></sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml":   `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c><c r="D1" t="s"><v>2</v></c></row><row r="2"><c r="A2" t="s"><v>3</v></c><c r="C2" s="1"><v>43191</v></c><c r="D2"><v>38.5</v></c></row></sheetData></worksheet>`,
	} {
		w, _ := z.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = z.Close()
	tab, ok, err := Open("Team.xlsx", b.Bytes())
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	head, cols, _ := tab.Head()
	rows := tab.Rows(head, cols)
	if len(rows) != 1 {
		t.Fatalf("%q", tab)
	}
	if p := Make(rows[0], 40); p.Name != "Tom Brandt" || p.Start.String() != "2018-04-01" || p.Hours != 38.5 {
		t.Errorf("%+v from %q", p, tab)
	}
	if _, ok, err := Open("alt.xls", []byte("\xd0\xcf\x11\xe0....")); !ok || err != ErrOld {
		t.Error(ok, err)
	}
	if _, ok, _ := Open("brief.pdf", []byte("%PDF-1.7")); ok {
		t.Error("a letter is no table")
	}
}
