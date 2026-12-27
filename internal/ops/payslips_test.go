package ops

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/pdf"
)

// get opens an address as someone of the bakery, or as a stranger.
func (s *shop) get(user, path string) (int, []byte) {
	s.Helper()
	r, _ := http.NewRequest("GET", s.url+path, nil)
	r.Header.Set("Accept-Language", "de")
	if user != "" {
		r.AddCookie(&http.Cookie{Name: "as", Value: user})
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		s.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func (s *shop) send(path string, fields map[string]string, files ...[]byte) (int, string) {
	s.Helper()
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	for _, b := range files {
		f, _ := w.CreateFormFile("files", "lohn.pdf")
		_, _ = f.Write(b)
	}
	_ = w.Close()
	res, err := http.Post(s.url+path, w.FormDataContentType(), &form)
	if err != nil {
		s.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// A month's payslips: checked, handed out, a missing bonus asked about, the
// corrected one back through the payroll office's own link.
func TestPayslipsComeBack(t *testing.T) {
	s := open(t)
	tom, mia := s.id("Tom Brandt"), s.id("Mia Novak")
	var due struct{ First string }
	s.as("rita.sommer", "getMonth", m{}, &due)
	run := civil.Must(due.First).AddMonths(-1)
	in := m{"month": run.String()[:7]}
	type slips struct {
		Slips []struct {
			ID, Person, Name, Given, File, Asked, Ask string
			Again                                     bool
			Doubts                                    []struct{ Kind, Words string }
		}
		Ready []string
		Lack  []struct{ Name string }
	}
	look := func() (all slips, tomsID, toms, mias string) {
		s.as("rita.sommer", "getPayslips", in, &all)
		for _, x := range all.Slips {
			if x.Person == tom && x.Given == "" {
				tomsID = x.ID
				for _, d := range x.Doubts {
					toms += d.Kind + ": " + d.Words
				}
			}
			if x.Person == mia {
				mias = x.File
			}
		}
		return
	}
	all, tomsID, toms, mias := look()
	if len(all.Slips) != 14 || len(all.Ready) != 13 || len(all.Lack) != 0 || toms != "extra: Prämie für die Messe von 200 Euro fehlt." {
		t.Fatalf("%d slips, %d fit, %d lack, on Tom's %q", len(all.Slips), len(all.Ready), len(all.Lack), toms)
	}
	// Nobody has theirs before a person said so.
	if c, _ := s.get("mia.novak", "/api/files/"+mias); c != 404 {
		t.Errorf("Mia opens hers before it is handed out: %d", c)
	}
	var hers struct {
		Slips []struct{ ID, Month string }
		Says  string
	}
	// Until the 15th the last month is not with the payroll office yet, so nobody can have its payslip.
	last, there, after := s.today().MonthStart().AddMonths(-1), "Sie ist da, aber noch nicht ausgeteilt.", ""
	month := hr.MonthName(last).DE
	if run != last {
		there, after = "Frag beim Lohnbüro nach.", "Die neueste ist vom "+hr.MonthName(run).DE+". Für "+month+" hast du noch keine. Frag Rita Sommer."
	}
	if s.as("mia.novak", "listPayslips", m{}, &hers); !strings.HasSuffix(hers.Says, " Für "+month+" hast du noch keine. Frag Rita Sommer.") {
		t.Errorf("Mia takes an older one for it: %q", hers.Says)
	}
	if s.as("rita.sommer", "listPayslips", m{"person": mia}, &hers); !strings.HasSuffix(hers.Says, " Für "+month+" hat Mia noch keine. "+there) {
		t.Errorf("Rita reads %q", hers.Says)
	}
	var given struct{ People, Waiting, Print int }
	s.as("rita.sommer", "handOutPayslips", in, &given)
	if given.People != 13 || given.Waiting != 1 || given.Print != 0 {
		t.Errorf("%+v", given)
	}
	if c, _ := s.as("rita.sommer", "dropPayslip", m{"id": all.Ready[0]}, nil); c != 409 {
		t.Errorf("one that was handed out was thrown away: %d", c)
	}
	for user, want := range map[string]int{"mia.novak": 200, "rita.sommer": 200, "lena.vogt": 404, "tom.brandt": 404} {
		if c, _ := s.get(user, "/api/files/"+mias); c != want {
			t.Errorf("%q opens Mia's file: %d instead of %d", user, c, want)
		}
	}
	hers.Says = ""
	s.as("mia.novak", "listPayslips", m{}, &hers)
	if len(hers.Slips) != 3 || hers.Says != after || hers.Slips[0].Month != run.String() {
		t.Fatalf("Mia has %+v", hers.Slips)
	}
	page := "/api/payslips/" + hers.Slips[0].ID + "/1"
	if c, b := s.get("mia.novak", page); c != 200 || !bytes.HasPrefix(b, []byte("\xff\xd8")) {
		t.Errorf("the page as a picture: %d", c)
	}
	if c, _ := s.get("lena.vogt", page); c != 404 {
		t.Errorf("who leads her sees her payslip: %d", c)
	}
	waits := func(user string) string { _, b := s.as(user, "getToday", m{}, nil); return b }
	if !strings.Contains(waits("mia.novak"), "Deine Abrechnung für") {
		t.Error("nobody told Mia")
	}
	var read struct {
		Says, URL string
		Lines     []hr.SlipLine
	}
	s.as("mia.novak", "getPayslip", m{"id": hers.Slips[0].ID}, &read)
	if !strings.HasPrefix(read.Says, "Ausgezahlt werden ") || !strings.Contains(read.Says, " im "+hr.MonthName(run.AddMonths(-1)).DE+".") || !strings.HasSuffix(read.URL, "/payslips/"+hers.Slips[0].ID) || len(read.Lines) < 3 {
		t.Errorf("%+v", read)
	}
	if strings.Contains(waits("mia.novak"), "Deine Abrechnung für") {
		t.Error("she has read it and is still told")
	}

	// The question is written, and names what is missing.
	if !strings.Contains(waits("rita.sommer"), `"askPayrollOffice"`) {
		t.Error("nothing recommends to ask")
	}
	var asked struct{ To, Words string }
	s.as("rita.sommer", "askPayrollOffice", m{"month": in["month"], "person": tom}, &asked)
	if asked.To != "lohn@steuerbuero.example" || !strings.Contains(asked.Words, "Prämie für die Messe") {
		t.Errorf("%+v", asked)
	}
	if strings.Contains(waits("rita.sommer"), `"payslips"`) {
		t.Error("it still waits, though the answer is with the payroll office")
	}

	// What comes back through the link takes the old one's place.
	var token string
	if err := Quiet(t.Context(), s.h, func(d *hr.Do) (err error) { token, _, err = d.Inlet(run); return err }); err != nil {
		t.Fatal(err)
	}
	var slip []byte
	if _, err := Look(t.Context(), s.h, func(d *hr.Do) (none, error) {
		f, err := d.File(tom)
		if err != nil {
			return none{}, err
		}
		slip, _, err = demoSlip(run, f, hr.Extra{Title: "Prämie", Cents: 20000})
		return none{}, err
	}); err != nil {
		t.Fatal(err)
	}
	if c, b := s.get("", "/slips/"+token); c != 200 || strings.Contains(string(b), "Tom") {
		t.Errorf("%d %s", c, b)
	}
	if c, _ := s.send("/slips/"+token[1:]+"x", nil, slip); c != 404 {
		t.Errorf("a guessed link takes files: %d", c)
	}
	if c, b := s.send("/slips/"+token, nil, []byte("no PDF")); c != 415 || !strings.Contains(b, "Das ist keine PDF.") {
		t.Errorf("%d %s", c, b)
	}
	if c, b := s.send("/slips/"+token, nil, slip); c != 200 || !strings.Contains(b, "Danke") || strings.Contains(b, "Brandt") {
		t.Errorf("%d %s", c, b)
	}
	all, newID, toms, _ := look()
	if len(all.Slips) != 14 || newID == tomsID || toms != "" || len(all.Ready) != 1 {
		t.Errorf("after the new one came: %d slips, %v fit, %q", len(all.Slips), all.Ready, toms)
	}
	s.as("rita.sommer", "handOutPayslips", in, &given)
	if c, _ := s.send("/slips/"+token, nil, slip); c != 200 {
		t.Error(c)
	}
	if all, _, _, _ = look(); len(all.Slips) != 14 || len(all.Ready) != 0 {
		t.Errorf("the same slip again is a new one: %d", len(all.Slips))
	}

	// Someone without an account gets theirs printed.
	if c, _ := s.get("rita.sommer", "/api/payslips/"+run.String()[:7]+".pdf"); c != 404 {
		t.Errorf("there is nothing to print yet: %d", c)
	}
	if err := Quiet(t.Context(), s.h, func(d *hr.Do) error { return d.DropAccount("tom") }); err != nil {
		t.Fatal(err)
	}
	c, b := s.get("rita.sommer", "/api/payslips/"+run.String()[:7]+".pdf")
	if words, err := pdf.Pages(t.Context(), [][]byte{b}, ""); c != 200 || err != nil || len(words[0]) != 1 || !strings.Contains(words[0][0], "Tom Brandt") {
		t.Errorf("to print: %d, %v", c, err)
	}
	if c, _ := s.get("tom.brandt", "/api/payslips/"+run.String()[:7]+".pdf"); c != 403 {
		t.Errorf("anyone prints them all: %d", c)
	}
}
