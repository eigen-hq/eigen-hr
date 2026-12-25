package ops

import (
	"archive/zip"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/payroll"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

//go:embed archive.html
var archiveHTML string

var archivePage = template.Must(template.New("").Funcs(template.FuncMap{"day": func(d civil.Date) string { return d.Time().Format("2.1.2006") }}).Parse(archiveHTML))

// archives is taking one's data along: everything about oneself, or about the whole company.
func (h *HR) archives() {
	type in struct {
		Person    string `json:"person,omitempty" jsonschema:"whose data"`
		Applicant string `json:"applicant,omitempty" jsonschema:"instead of person: somebody who applied, the id of the application"`
		Company   bool   `json:"company,omitempty" jsonschema:"everything about everyone, only for who looks after people"`
	}
	type item struct {
		Title string `json:"title"`
		Count int    `json:"count"`
	}
	type out struct {
		URL   string `json:"url" jsonschema:"where the person downloads it, signed in; give it as a link"`
		Name  string `json:"name,omitempty"`
		Items []item `json:"items"`
		Files int    `json:"files"`
	}
	add(h, op.Op{Name: "exportPerson", Kind: op.Read, Rare: true, Title: t("Daten zum Mitnehmen", "Data to take along"),
		About: "What to hand over to somebody who asks what is stored about them: their file with a page to read, the papers, and all of it again for programs. It answers a request for access under Art. 15 GDPR, also for who has left and, with applicant, for who applied. The person who asks you gets their own with exportMe, which holds their talks with you too. With company: everything about everyone as tables and files, so a company can leave with its data. Says what is in it and gives the address; the person downloads it themselves."},
		func(d *hr.Do, in in) (out out, err error) {
			lang := who.From(d.Ctx).Lang
			k, people, err := takes(d, in.Person, in.Applicant, in.Company, lang)
			if err != nil {
				return out, err
			}
			if !in.Company && !k.Applied {
				if err := h.looked(d, k.Person.ID, "copy"); err != nil {
					return out, err
				}
			}
			out.URL = "/api/archive/" + cmp.Or(k.Person.ID, "company") + ".zip?lang=" + words1(lang, "de", "en")
			if k.Applied {
				out.URL += "&applied=1"
			}
			out.Name = k.Person.Name
			if in.Company {
				out.Items = []item{{words1(lang, "Menschen", "People"), len(people)}}
				return out, nil
			}
			for n := range k.Parts() {
				t, err := k.Read(d, n, k.Person.ID)
				if err != nil {
					return out, err
				}
				for _, r := range t.Rows {
					out.Files += len(r.Docs)
				}
				if (n > 1 || k.Applied) && len(t.Rows) > 0 { // that there is a name and a bank account goes without saying
					out.Items = append(out.Items, item{t.Title, len(t.Rows)})
				}
			}
			return out, nil
		})
}

func takes(d *hr.Do, person, applicant string, company bool, lang string) (*hr.Taker, []hr.Person, error) {
	if applicant != "" {
		k, err := d.TakeApplicant(applicant, lang)
		return k, nil, err
	}
	if company {
		return d.TakeCompany(lang)
	}
	k, err := d.Take(person, lang)
	if err != nil {
		return nil, nil, err
	}
	return k, []hr.Person{k.Person}, nil
}

// archive sends the file while it is made: nothing of it is kept, and a big company needs no more
// memory than a small one.
func (h *HR) archive(w http.ResponseWriter, r *http.Request) error {
	id, ok := strings.CutSuffix(r.PathValue("file"), ".zip")
	me := who.From(r.Context())
	if !ok || me.Via != who.Page {
		return fault.New(403, "by-person", "Das lädt nur ein Mensch selbst herunter. | Darin steht alles auf einmal. | Öffne den Link im Browser.", "Only a person downloads this themselves. | It holds everything at once. | Open the link in the browser.")
	}
	lang := me.Lang // a link brings no header: the app says which language it is open in
	if l := r.URL.Query().Get("lang"); l == "de" || l == "en" {
		lang = l
	}
	company, applicant := id == "company", ""
	if r.URL.Query().Get("applied") != "" {
		id, applicant = "", id
	}
	title := t("Daten mitgenommen", "Took data along")
	if company {
		title = t("Alle Daten der Firma mitgenommen", "Took all data of the company along")
	}
	ctx := store.Begin(r.Context(), &store.Act{Op: "exportPerson", Title: title, Lasting: t("Was heruntergeladen ist, holt niemand zurück.", "What is downloaded cannot be taken back.").Both()})
	type start struct {
		*hr.Taker
		people []hr.Person
	}
	x, err := Work(ctx, h, func(d *hr.Do) (x start, err error) {
		x.Taker, x.people, err = takes(d, id, applicant, company, lang)
		if err == nil && company {
			store.Note(d.Ctx, "company", x.Company)
		} else if err == nil {
			kind := "person"
			if x.Applied {
				kind = "applicant"
			}
			store.Note(d.Ctx, ref(kind, x.Person.ID), x.Person.Name)
		}
		return x, err
	})
	if err != nil {
		return err
	}
	b := &bundle{h: h, ctx: r.Context(), k: x.Taker, lang: lang, now: h.Clock(), used: map[string]int{}}
	name := words1(lang, "Daten ", "Data ") + cmp.Or(x.Person.Name, x.Company) + " " + b.now.Format("2006-01-02")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(clean(name))+".zip")
	b.z = zip.NewWriter(w)
	if company {
		err = b.company(x.people)
	} else {
		err = b.person(x.Person)
	}
	if err == nil {
		err = b.end()
	}
	if err != nil {
		if r.Context().Err() == nil {
			h.k.Log.Error("archive", "error", err)
		}
		panic(http.ErrAbortHandler) // half of it is on its way: the download has to fail, not to look whole
	}
	return nil
}

// bundle is an archive on its way.
type bundle struct {
	h    *HR
	ctx  context.Context
	z    *zip.Writer
	k    *hr.Taker
	lang string
	now  time.Time
	used map[string]int
	lost []string
}

func (b *bundle) put(name string) (io.Writer, error) {
	return b.z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: b.now})
}

func (b *bundle) read(n int, person string) (hr.Table, error) {
	return Look(b.ctx, b.h, func(d *hr.Do) (hr.Table, error) { return b.k.Read(d, n, person) })
}

// place gives a file its name in the archive, each only once.
func (b *bundle) place(in string, c *hr.Doc) error {
	ext := ".pdf"
	if c.File != "" {
		id, _ := strconv.ParseInt(c.File, 10, 64)
		f, err := b.h.k.Files.Get(b.ctx, id)
		if err != nil {
			b.lost = append(b.lost, path.Join(in, c.Folder, c.Name))
			return nil
		}
		ext = path.Ext(f.Name)
	}
	name := path.Join(in, clean(c.Folder), clean(strings.TrimSuffix(c.Name, ext)))
	key := strings.ToLower(name + ext)
	if b.used[key]++; b.used[key] > 1 {
		name += " (" + strconv.Itoa(b.used[key]) + ")"
	}
	c.Path = name + ext
	return nil
}

// file copies one file, or sets a paper that was written here.
func (b *bundle) file(c *hr.Doc) error {
	if c.Path == "" {
		return nil
	}
	in, at, err := b.h.content(b.ctx, c)
	if errors.Is(err, fs.ErrNotExist) {
		b.lost = append(b.lost, c.Path)
		return nil // one file that is gone does not take the others along; the archive names it
	}
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := b.z.CreateHeader(&zip.FileHeader{Name: c.Path, Method: zip.Store, Modified: at})
	if err == nil {
		_, err = io.Copy(w, in)
	}
	return err
}

// person is one page to read, the same for programs, and the files.
func (b *bundle) person(p hr.Person) error {
	raw := map[string]any{}
	var tables []hr.Table
	var docs []*hr.Doc
	for n := range b.k.Parts() {
		t, err := b.read(n, p.ID)
		if err != nil {
			return err
		}
		if len(t.Rows) == 0 {
			continue
		}
		for _, r := range t.Rows {
			for _, c := range r.Docs {
				if err := b.place("", c); err != nil {
					return err
				}
				docs = append(docs, c)
			}
		}
		raw[t.Key] = t.Raw
		tables = append(tables, thin(t))
	}
	w, err := b.put(words1(b.lang, "Zum Lesen", "To read") + ".html")
	if err != nil {
		return err
	}
	if err := archivePage.Execute(w, sheetOf{Taker: b.k, Lang: b.lang, Now: civil.On(b.now), Tables: tables, Files: len(docs)}); err != nil {
		return err
	}
	if w, err = b.put(words1(b.lang, "Für Programme", "For programs") + ".json"); err != nil {
		return err
	}
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	e.SetEscapeHTML(false)
	if err := e.Encode(raw); err != nil {
		return err
	}
	return b.files(docs)
}

func (b *bundle) files(docs []*hr.Doc) error {
	for _, c := range docs {
		if err := b.file(c); err != nil {
			return err
		}
	}
	return nil
}

// company is a table for each kind of thing with everybody in it, and a folder of files for each.
func (b *bundle) company(people []hr.Person) error {
	var docs []*hr.Doc
	name, number, file := words1(b.lang, "Name", "Name"), words1(b.lang, "Personalnummer", "Staff number"), words1(b.lang, "Datei", "File")
	tables, folders := words1(b.lang, "Tabellen", "Tables"), words1(b.lang, "Akten", "Files")
	for n := range b.k.Parts() {
		var w io.Writer
		for _, p := range people {
			t, err := b.read(n, p.ID)
			if err != nil {
				return err
			}
			if len(t.Rows) == 0 {
				continue
			}
			// The first table says who they are, every other one says whose the row is.
			who, cols := []string{p.Name, p.Number}, []string{name, number}
			if t.Key == "people" {
				who, cols = nil, nil
			}
			if w == nil {
				if cols = append(cols, t.Cols...); t.Files {
					cols = append(cols, file)
				}
				if w, err = b.table(tables+"/"+clean(t.Title), cols); err != nil {
					return err
				}
			}
			for _, r := range t.Rows {
				var at []string
				for _, c := range r.Docs {
					if err := b.place(path.Join(folders, clean(strings.TrimSpace(p.Name+" "+p.Number))), c); err != nil {
						return err
					}
					docs, at = append(docs, c), append(at, c.Path)
				}
				row := append(slices.Clone(who), r.Cells...)
				if t.Files {
					row = append(row, strings.Join(at, ", "))
				}
				if _, err := io.WriteString(w, payroll.Line(row)); err != nil {
					return err
				}
			}
		}
	}
	type rest struct {
		months []hr.Month
		rules  []hr.HouseRule
		jobs   []hr.Job
		hurt   []hr.Accident
	}
	x, err := Look(b.ctx, b.h, func(d *hr.Do) (x rest, err error) {
		if x.months, err = d.HandedMonths(); err != nil {
			return x, err
		}
		if x.rules, err = d.HouseRules(); err != nil {
			return x, err
		}
		if x.jobs, err = d.Jobs(); err != nil {
			return x, err
		}
		x.hurt, err = d.Accidents("", true)
		return x, err
	})
	if err != nil {
		return err
	}
	for _, m := range x.months {
		w, err := b.put(words1(b.lang, "Lohn", "Payroll") + "/" + m.First.String()[:7] + ".csv")
		if err != nil {
			return err
		}
		if _, err := w.Write(payroll.Month{First: m.First, Rows: m.Rows}.Table()); err != nil {
			return err
		}
	}
	list := func(title string, cols []string, rows [][]string) error {
		if len(rows) == 0 {
			return nil
		}
		w, err := b.table(tables+"/"+title, cols)
		for _, r := range rows {
			if err == nil {
				_, err = io.WriteString(w, payroll.Line(r))
			}
		}
		return err
	}
	var rules, jobs, hurt [][]string
	for _, r := range x.rules {
		rules = append(rules, []string{r.Question, r.Answer, r.By, r.At[:10]})
	}
	for _, j := range x.jobs {
		jobs = append(jobs, []string{j.Title, j.Place, j.Hours, j.Pay, j.Words, strings.Join(j.Needs, "\n")})
	}
	for _, a := range x.hurt {
		if a.Outside { // everyone else's stand with their person
			hurt = append(hurt, []string{a.Name, a.Firm, a.Day.String(), a.Place, a.What, a.Injury, a.Aid, a.Witness, a.By})
		}
	}
	if err := list(words1(b.lang, "Unfälle von Leuten von außen", "Accidents of people from outside"), []string{"Name", words1(b.lang, "Firma", "Company"), words1(b.lang, "Tag", "Day"), words1(b.lang, "Ort", "Place"), words1(b.lang, "Was passiert ist", "What happened"), words1(b.lang, "Verletzung", "Injury"), words1(b.lang, "Wer geholfen hat", "Who helped"), words1(b.lang, "Gesehen von", "Seen by"), words1(b.lang, "Aufgeschrieben von", "Written down by")}, hurt); err != nil {
		return err
	}
	if err := list(words1(b.lang, "Hausregeln", "House rules"), []string{words1(b.lang, "Frage", "Question"), words1(b.lang, "Antwort", "Answer"), words1(b.lang, "Von", "By"), words1(b.lang, "Am", "On")}, rules); err != nil {
		return err
	}
	if err := list(words1(b.lang, "Stellen", "Jobs"), []string{words1(b.lang, "Titel", "Title"), words1(b.lang, "Ort", "Place"), words1(b.lang, "Stunden", "Hours"), words1(b.lang, "Gehalt", "Pay"), words1(b.lang, "Anzeige", "Ad"), words1(b.lang, "Das braucht es", "What it takes")}, jobs); err != nil {
		return err
	}
	w, err := b.put(words1(b.lang, "Lies mich", "Read me") + ".txt")
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, words1(b.lang, `Alles, was Eigen HR über %s weiß, Stand %s.

Tabellen   Eine Tabelle für jede Sache, mit allen Menschen darin. Excel, LibreOffice und jedes andere Programm öffnen sie.
Akten      Die Dokumente und Abrechnungen, ein Ordner für jeden Menschen. Die Spalte „Datei“ in den Tabellen sagt, welche gemeint ist.
Lohn       Was ans Lohnbüro gegangen ist, Monat für Monat.

Nicht dabei sind Bewerbungen, die noch laufen oder abgesagt sind: Sie müssen nach kurzer Zeit gelöscht werden, auch jede Kopie.

Hier stehen Gehälter, Krankheitstage und Bankverbindungen. Leg die Datei nur dorthin, wo sonst niemand hineinsieht, und lösch sie, wenn du sie nicht mehr brauchst.
`, `Everything Eigen HR knows about %s, as of %s.

Tables     One table for each kind of thing, with everyone in it. Excel, LibreOffice and any other program open them.
Files      The papers and payslips, one folder for each person. The column “File” in the tables says which one is meant.
Payroll    What went to the payroll office, month by month.

Not in here are applications that are still open or were turned down: they have to be deleted after a short time, every copy included.

This holds pay, sick days and bank accounts. Keep it only where nobody else can look, and delete it once you no longer need it.
`), b.k.Company, b.now.Format("2006-01-02")); err != nil {
		return err
	}
	return b.files(docs)
}

func (b *bundle) table(name string, cols []string) (io.Writer, error) {
	w, err := b.put(name + ".csv")
	if err == nil {
		_, err = io.WriteString(w, "\ufeff"+payroll.Line(cols))
	}
	return w, err
}

// end says what could not be read any more, and closes the archive.
func (b *bundle) end() error {
	if len(b.lost) > 0 {
		w, err := b.put(words1(b.lang, "Fehlt", "Missing") + ".txt")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, words1(b.lang, "Diese Dateien stehen noch in der Akte, waren aber nicht mehr zu lesen:\n\n", "These files are still named here, but could not be read any more:\n\n")+strings.Join(b.lost, "\n")+"\n"); err != nil {
			return err
		}
	}
	return b.z.Close()
}

// sheetOf is what the page to read shows.
type sheetOf struct {
	*hr.Taker
	Lang   string
	Now    civil.Date
	Tables []hr.Table
	Files  int
}

func (s sheetOf) T(de, en string) string { return words1(s.Lang, de, en) }

func (s sheetOf) In(x hr.Text) string { return x.In(s.Lang) }

// Rows is a table with what it takes to write it.
func (s sheetOf) Rows(t hr.Table) map[string]any {
	return map[string]any{"s": s, "t": t, "files": slices.ContainsFunc(t.Rows, func(l hr.Line) bool { return len(l.Docs) > 0 })}
}

// Link is a path as an address inside the archive.
func (s sheetOf) Link(p string) string { return (&url.URL{Path: p}).EscapedPath() }

// thin leaves out the columns nothing stands in.
func thin(t hr.Table) hr.Table {
	keep := make([]bool, len(t.Cols))
	for _, r := range t.Rows {
		for i, c := range r.Cells {
			keep[i] = keep[i] || c != ""
		}
	}
	only := func(l []string) (out []string) {
		for i, x := range l {
			if keep[i] {
				out = append(out, x)
			}
		}
		return out
	}
	rows := make([]hr.Line, len(t.Rows))
	for i, r := range t.Rows {
		rows[i] = hr.Line{Cells: only(r.Cells), Docs: r.Docs}
	}
	t.Cols, t.Rows = only(t.Cols), rows
	return t
}

// clean makes a name every system can write.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return ' '
		}
		return r
	}, s)
	return cmp.Or(strings.Trim(cut(strings.Join(strings.Fields(s), " "), 100), " ."), "-")
}
