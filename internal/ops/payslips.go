package ops

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/pdf"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

func monthOf(s string) civil.Date {
	m, err := civil.Parse(s + "-01")
	if err != nil {
		return civil.Date{}
	}
	return m
}

// payslips brings what the payroll office made back to the people it is for.
func (h *HR) payslips() {
	type month struct {
		Month string `json:"month" jsonschema:"such as 2026-12"`
	}
	add(h, op.Op{Name: "getPayslips", Kind: op.Read, Title: t("Abrechnungen ansehen", "See payslips"),
		About: "The payslips the payroll office sent back for a month, checked against what is known here: whose each one is, what does not fit (doubts: the agreed pay or a bonus is not on it, it is there twice, nobody knows whose it is), who has none (lack), and which are ready to hand out. ask is the question to the payroll office, ready to send."},
		func(d *hr.Do, in month) (hr.Payslips, error) { return d.Payslips(monthOf(in.Month)) })
	type take struct {
		Month    string  `json:"month,omitempty" jsonschema:"such as 2026-12; the month written on them counts more"`
		Files    []int64 `json:"files" jsonschema:"the uploaded PDFs: one with all payslips, or one each"`
		Password string  `json:"password,omitempty" jsonschema:"if the PDF is locked with one"`
	}
	op.Add(h.k.R, op.Op{Name: "takePayslips", Kind: op.Write, Title: t("Abrechnungen angenommen", "Took payslips in"), Does: t("Abrechnungen annehmen", "Take payslips in"),
		About: "Takes in the PDF with everyone's payslips, or one PDF each, as the payroll office made them: cuts it up by person and checks each one. Nobody gets anything yet; handOutPayslips does that."},
		func(ctx context.Context, in take) (hr.Payslips, error) {
			none := hr.Payslips{}
			if _, err := Look(ctx, h, func(d *hr.Do) (hr.Payslips, error) { return d.Payslips(civil.Date{}) }); err != nil {
				return none, err // not for who asks
			}
			var files [][]byte
			var ids []string
			for _, id := range in.Files {
				if _, err := h.k.File(ctx, id); err != nil {
					return none, err
				}
				_, b, err := h.k.Files.Read(ctx, id)
				if err != nil {
					return none, err
				}
				files, ids = append(files, b), append(ids, strconv.FormatInt(id, 10))
			}
			run, err := h.takeIn(ctx, monthOf(in.Month), files, ids, in.Password)
			if err != nil {
				return none, err
			}
			out, err := Look(ctx, h, func(d *hr.Do) (hr.Payslips, error) { return d.Payslips(run) })
			speak(ctx, &out)
			return out, err
		})
	type place struct {
		ID     string `json:"id"`
		Person string `json:"person" jsonschema:"whose it is: their id"`
	}
	add(h, op.Op{Name: "placePayslip", Kind: op.Write, Rare: true, Title: t("Abrechnung zugeordnet", "Said whose a payslip is"), Does: t("Abrechnung zuordnen", "Say whose a payslip is"),
		About: "Says whose a payslip is when the rule could not tell. Only after a person looked at it: a payslip in the wrong hands cannot be taken back."},
		func(d *hr.Do, in place) (hr.Payslip, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Payslip{}, err
			}
			h.about(d, in.Person)
			return d.PlacePayslip(in.ID, in.Person)
		})
	add(h, op.Op{Name: "dropPayslip", Kind: op.Write, Rare: true, Title: t("Seite herausgenommen", "Took a page out"), Does: t("Seite herausnehmen", "Take a page out"),
		About: "Takes out something that came with the payslips and is none, such as a cover letter, or one that is there twice. One that was handed out stays."},
		func(d *hr.Do, in byID) (hr.Payslip, error) {
			s, err := d.DropPayslip(in.ID)
			if err != nil {
				return s, err
			}
			store.Note(d.Ctx, ref("month", s.Run.String()[:7]), s.Name)
			return s, h.sweep(d.Ctx, []string{s.File})
		})
	type give struct {
		Month string   `json:"month" jsonschema:"such as 2026-12"`
		Slips []string `json:"slips,omitempty" jsonschema:"the ids to hand out; left out: all that fit"`
	}
	type given struct {
		People  int  `json:"people" jsonschema:"how many got theirs"`
		Print   int  `json:"print" jsonschema:"how many of them have no account and get it on paper"`
		Waiting int  `json:"waiting" jsonschema:"how many are held back"`
		Month   Text `json:"month"`
	}
	add(h, op.Op{Name: "handOutPayslips", Kind: op.Reach, Title: t("Abrechnungen ausgeteilt", "Handed out payslips"), Does: t("Abrechnungen austeilen", "Hand out payslips"),
		About: "Hands the payslips of a month to the people they are for: all that fit, or the ones named. Everyone finds theirs in their file and gets a mail that says so, without the payslip in it. Whoever has no account gets it printed. Look at getPayslips first and say what is held back and why."},
		func(d *hr.Do, in give) (given, error) {
			l, err := d.HandOut(monthOf(in.Month), in.Slips)
			if err != nil {
				return given{}, err
			}
			store.Note(d.Ctx, ref("month", in.Month), in.Month)
			out := given{People: len(l), Month: hr.MonthName(monthOf(in.Month))}
			for _, s := range l {
				if s.Print {
					out.Print++
				}
				if err := h.tellPayslip(d, s); err != nil {
					return out, err
				}
			}
			all, err := d.Payslips(monthOf(in.Month))
			for _, s := range all.Slips {
				if s.Given == "" {
					out.Waiting++
				}
			}
			return out, err
		}, op.Card(func(ctx context.Context, in give) (string, string) {
			all, err := Look(ctx, h, func(d *hr.Do) (hr.Payslips, error) { return d.Payslips(monthOf(in.Month)) })
			if err != nil {
				return "", ""
			}
			n, m := len(in.Slips), hr.MonthName(monthOf(in.Month))
			if n == 0 {
				n = len(all.Ready)
			}
			return t(fmt.Sprintf("%d Abrechnungen für %s austeilen", n, m.DE), fmt.Sprintf("Hand out %d payslips for %s", n, m.EN)).In(who.From(ctx).Lang), ref("month", in.Month)
		}))
	add(h, op.Op{Name: "listPayslips", Kind: op.Read, Title: t("Abrechnungen einer Akte", "Payslips of a file"),
		About: "The payslips someone was given, newest first, with the month of each; says tells when the last month is missing and whom to ask. Without a person: the asker's own. Only the person and who looks after people may."},
		func(d *hr.Do, in byPerson) (out struct {
			Slips []hr.Payslip `json:"slips"`
			Says  hr.Text      `json:"says,omitzero"`
		}, err error) {
			if out.Slips, err = d.PayslipsOf(in.Person); err == nil {
				out.Says, err = d.SlipLacks(out.Slips)
			}
			return out, err
		})
	add(h, op.Op{Name: "getPayslip", Kind: op.Read, Title: t("Abrechnung lesen", "Read a payslip"), About: "One payslip: what stands on it with an amount (lines), what is paid out, what is different from the one before (changed), and url, where the person reads the PDF. The amounts are read by rule, word for word; says tells what could not be read. Why pay changed: compare the lines, never guess."},
		func(d *hr.Do, in byID) (hr.Payslip, error) {
			s, err := d.Payslip(in.ID)
			if err == nil && d.NewToMe(s) && who.From(d.Ctx).Via == who.Page {
				err = Quiet(d.Ctx, h, func(q *hr.Do) error { q.By = d.By; return q.OpenPayslip(s.ID) })
			}
			if err == nil {
				err = h.looked(d, s.Person, "payslip")
			}
			if err != nil {
				return s, err
			}
			return s, h.tellSlip(d, &s)
		})
	type ask struct {
		Month  string `json:"month" jsonschema:"such as 2026-12"`
		Person string `json:"person,omitempty" jsonschema:"whose payslip it is about; left out: all of them are missing"`
		Words  string `json:"words,omitempty" jsonschema:"the question in your words; left out: what getPayslips has as ask"`
	}
	type asked struct {
		To    string `json:"to"`
		Words string `json:"words"`
	}
	add(h, op.Op{Name: "askPayrollOffice", Kind: op.Reach, Rare: true, Title: t("Beim Lohnbüro nachgefragt", "Asked the payroll office"), Does: t("Beim Lohnbüro nachfragen", "Ask the payroll office"), Lasting: t("Das Lohnbüro hat die Mail schon.", "The payroll office has the mail already.").Both(),
		About: "Mails who runs the payroll a question about someone's payslip, or that all are missing, with a private link to send new ones in by."},
		func(d *hr.Do, in ask) (asked, error) {
			run := monthOf(in.Month)
			if err := d.Asked(run, in.Person); err != nil {
				return asked{}, err
			}
			s, err := d.Settings()
			if err != nil {
				return asked{}, err
			}
			if s.Adviser == "" {
				return asked{}, noAdviser()
			}
			if err := h.canMail(d.Ctx); err != nil {
				return asked{}, err
			}
			q := strings.TrimSpace(in.Words)
			if q == "" {
				x, err := d.Question(run, in.Person)
				if err != nil {
					return asked{}, err
				}
				q = x.In(s.Lang)
			}
			if in.Person != "" {
				h.about(d, in.Person)
			}
			link, err := h.inletLine(d, s.Lang, run)
			if err != nil {
				return asked{}, err
			}
			body := words1(s.Lang, "Guten Tag,\n\n", "Hello,\n\n") + q + "\n\n" + link + words1(s.Lang, "\n\nVielen Dank\n", "\n\nThank you\n") + d.By.Name
			if s.Company != "" {
				body += "\n" + s.Company
			}
			m := hr.MonthName(run)
			if err := h.post(d, "payslip-question-"+in.Month+"-"+in.Person, mailOut{To: s.Adviser, Subject: words1(s.Lang, "Abrechnungen "+m.DE+": eine Frage", "Payslips "+m.EN+": a question"), Text: body}); err != nil {
				return asked{}, err
			}
			return asked{s.Adviser, q}, nil
		}, op.Card(func(ctx context.Context, in ask) (string, string) {
			name, to := "", h.adviser(ctx)
			if in.Person == "" {
				return t("Beim Lohnbüro nach den Abrechnungen "+in.Month+" fragen, an "+to, "Ask the payroll office for the payslips "+in.Month+", at "+to).In(who.From(ctx).Lang), ref("month", in.Month)
			}
			name, _ = Look(ctx, h, func(d *hr.Do) (string, error) { return d.Name(in.Person), nil })
			return t("Beim Lohnbüro nach der Abrechnung von "+name+" fragen, an "+to, "Ask the payroll office about the payslip of "+name+", at "+to).In(who.From(ctx).Lang), ref("person", in.Person)
		}))
	jobs.Handle(h.k.Jobs, "loose-files", 1, 5, func(ctx context.Context, l []string) error {
		loose, err := Look(ctx, h, func(d *hr.Do) ([]string, error) { return d.Loose(l) })
		if err != nil {
			return err
		}
		for _, f := range loose {
			id, _ := strconv.ParseInt(f, 10, 64)
			if err := h.k.Files.Forget(ctx, id); err != nil && fault.Of(err).Status != http.StatusNotFound {
				return err
			}
		}
		return nil
	})
}

// Text is a word in the asker's language.
type Text = hr.Text

// takeIn cuts what came up by person and files it. The reading happens
// before anything is written, so the database does not wait for it.
func (h *HR) takeIn(ctx context.Context, month civil.Date, files [][]byte, came []string, password string) (run civil.Date, err error) {
	defer func() { // whatever becomes of it, nothing that belongs to nobody stays
		if len(came) > 0 {
			err = errors.Join(err, h.sweep(ctx, came))
		}
	}()
	if len(files) == 0 {
		return month, fault.New(400, "no-file", "Es ist keine Datei dabei. | | Leg die PDF vom Lohnbüro ab.", "There is no file. | | Drop the PDF from the payroll office.")
	}
	for _, f := range files {
		if !bytes.HasPrefix(f, []byte("%PDF")) {
			return month, fault.New(415, "no-pdf", "Das ist keine PDF. | Abrechnungen kommen vom Lohnbüro als PDF, nur die kann ich nach Menschen trennen. | Nimm die PDF aus der Mail oder dem Portal.", "This is no PDF. | Payslips come from the payroll office as a PDF, only that can be split by person. | Take the PDF from the mail or the portal.")
		}
	}
	pages, err := pdf.Pages(ctx, files, password)
	switch {
	case errors.Is(err, pdf.ErrLocked) && password != "":
		return month, fault.New(422, "locked", "Dieses Passwort passt nicht. | Die PDF bleibt damit zu. | Prüf es noch einmal, oft steht es in einer eigenen Mail.", "This password does not fit. | The PDF stays locked. | Check it once more, it often comes in a mail of its own.")
	case errors.Is(err, pdf.ErrLocked):
		return month, fault.New(422, "locked", "Die PDF ist mit einem Passwort geschützt. | Ohne das kann ich sie nicht lesen. | Gib das Passwort ein, das Lohnbüro hat es dir genannt.", "The PDF is locked with a password. | Without it I cannot read it. | Enter the password, the payroll office told you.")
	case errors.Is(err, pdf.ErrLong):
		return month, fault.New(413, "too-long", "Das sind sehr viele Seiten. | Mehr als "+strconv.Itoa(pdf.MaxPages)+" auf einmal lese ich nicht. | Teil die Datei auf.", "That is a lot of pages. | I read no more than "+strconv.Itoa(pdf.MaxPages)+" at once. | Split the file.")
	case err != nil:
		return month, fault.New(422, "broken-pdf", "Diese Datei lässt sich nicht öffnen. | Sie ist beschädigt oder keine echte PDF. | Lade sie noch einmal beim Lohnbüro herunter.", "This file does not open. | It is damaged or no real PDF. | Download it from the payroll office once more.").With(err)
	}
	people, err := Look(ctx, h, func(d *hr.Do) ([]hr.Known, error) {
		if month.IsZero() {
			month = d.Day().AddMonths(-1).MonthStart()
		}
		return d.Known(d.Day())
	})
	if err != nil {
		return month, err
	}
	slips := hr.Split(pages, people)
	parts := make([][]int, len(slips))
	for i, s := range slips {
		parts[i] = s.Pages
	}
	cut, err := pdf.Cut(ctx, files, password, parts)
	if err != nil {
		return month, err
	}
	run = hr.RunOf(slips, month)
	cuts := make([]hr.Cut, len(slips))
	for i, s := range slips {
		at := cmp.Or(s.Month, run)
		f, err := h.k.Files.Put(ctx, "Abrechnung "+at.String()[:7]+".pdf", bytes.NewReader(cut[i]))
		if err != nil {
			return run, err
		}
		cuts[i] = hr.Cut{Slip: s, File: strconv.FormatInt(f.ID, 10)}
		came = append(came, cuts[i].File)
	}
	_, err = Work(ctx, h, func(d *hr.Do) (none, error) {
		drop, err := d.KeepPayslips(run, cuts)
		if err != nil {
			return none{}, err
		}
		store.Note(d.Ctx, ref("month", run.String()[:7]), run.String()[:7])
		came = append(came, drop...)
		return none{}, nil
	})
	return run, err
}

// sweep throws files away that belong to nothing any more, once taking the
// change back is no longer likely.
func (h *HR) sweep(ctx context.Context, files []string) error {
	return h.k.Jobs.Add(ctx, "loose-files", files[0], files, h.Clock().Add(8*24*time.Hour))
}

func (h *HR) tellPayslip(d *hr.Do, s hr.Payslip) error {
	p, _, err := d.Lead(s.Person)
	if err != nil || p.Sub == "" { // no account: it is printed
		return err
	}
	m, hi := hr.MonthName(s.Month), hr.First(p.Name)
	l := hr.Letter{To: p, Page: "/payslips/" + s.ID, Button: Text{DE: "Abrechnung ansehen", EN: "Look at the payslip"},
		Subject: Text{DE: "Deine Abrechnung für " + m.DE + " ist da", EN: "Your payslip for " + m.EN + " is here"},
		Body: Text{DE: "Hallo " + hi + ",\n\ndeine Abrechnung für " + m.DE + " liegt in deiner Akte. Dort kannst du sie lesen, speichern und drucken.",
			EN: "Hello " + hi + ",\n\nyour payslip for " + m.EN + " is in your file. You can read, keep and print it there."}}
	if s.Again {
		l.Subject = Text{DE: "Deine Abrechnung für " + m.DE + " wurde berichtigt", EN: "Your payslip for " + m.EN + " was corrected"}
		l.Body = Text{DE: "Hallo " + hi + ",\n\ndas Lohnbüro hat deine Abrechnung für " + m.DE + " berichtigt. Die neue liegt neben der alten in deiner Akte.",
			EN: "Hello " + hi + ",\n\nthe payroll office has corrected your payslip for " + m.EN + ". The new one is next to the old one in your file."}
	}
	return h.letter(d, "payslip-"+s.ID, d.Lang(), l)
}

func noAdviser() error {
	return fault.New(409, "no-adviser", "Ich weiß noch nicht, wer euren Lohn abrechnet. | Es ist keine Mailadresse dafür eingetragen. | Trag sie in den Einstellungen ein, dann schicke ich alles dorthin.",
		"I do not know yet who runs your payroll. | There is no mail address for it. | Enter it in the settings and I send everything there.").Then("namePayroll")
}

// inletLine is the private link of a month, as a sentence of a mail.
func (h *HR) inletLine(d *hr.Do, lang string, run civil.Date) (string, error) {
	token, until, err := d.Inlet(run)
	return fmt.Sprintf(words1(lang, "Die fertigen Abrechnungen können Sie hier hochladen, verschlüsselt und ohne Anmeldung:\n%s\nDer Link gilt nur für diesen Monat, bis zum %s.", "You can upload the finished payslips here, encrypted and without signing in:\n%s\nThe link is only for this month and works until %s."),
		h.url("/slips/"+token), words1(lang, until.Time().Format("2.1.2006"), until.Time().Format("2 January 2006"))), err
}

// payslipPages are the addresses beside the operations: a payslip's pages as
// pictures, the ones to print, and the payroll office's way in.
func (h *HR) payslipPages(k *app.Kit, mux *http.ServeMux) {
	mux.HandleFunc("GET /api/payslips/{id}/{page}", h.signed(func(w http.ResponseWriter, r *http.Request) error {
		s, err := Look(r.Context(), h, func(d *hr.Do) (hr.Payslip, error) { return d.Payslip(r.PathValue("id")) })
		if err != nil {
			return err
		}
		n, _ := strconv.Atoi(r.PathValue("page"))
		b, err := h.payslipFile(r.Context(), s)
		if err != nil {
			return err
		}
		pic, err := pdf.Picture(r.Context(), b, n-1)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=600")
		_, _ = w.Write(pic)
		return nil
	}))
	mux.HandleFunc("GET /api/payslips/{month}", h.signed(func(w http.ResponseWriter, r *http.Request) error {
		month, _ := strings.CutSuffix(r.PathValue("month"), ".pdf")
		all, err := Look(r.Context(), h, func(d *hr.Do) (hr.Payslips, error) { return d.Payslips(monthOf(month)) })
		if err != nil {
			return err
		}
		var files [][]byte
		for _, s := range all.Slips {
			if s.Print && s.Given != "" {
				b, err := h.payslipFile(r.Context(), s)
				if err != nil {
					return err
				}
				files = append(files, b)
			}
		}
		if len(files) == 0 {
			return fault.New(404, "none-to-print", "Hier ist nichts zu drucken. | Alle, die eine Abrechnung bekommen haben, lesen sie mit ihrem Konto. | ", "There is nothing to print. | Everyone who got a payslip reads it with their account. | ")
		}
		b, err := pdf.Join(r.Context(), files)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Security-Policy", "sandbox")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", `inline; filename="Abrechnungen `+all.Month.String()[:7]+`.pdf"`)
		_, _ = w.Write(b)
		return nil
	}))
	mux.HandleFunc("GET /slips/{token}", k.Limit(30, h.inlet))
	mux.HandleFunc("POST /slips/{token}", k.Limit(10, h.inlet))
}

// tellSlip reads a payslip and the one before it. One that cannot be read is no failure: the answer says so.
func (h *HR) tellSlip(d *hr.Do, s *hr.Payslip) error {
	s.URL = h.url("/payslips/" + s.ID)
	before, err := d.SlipBefore(*s)
	if err != nil {
		return err
	}
	pages := [][]string{nil, nil}
	if now, err := h.payslipFile(d.Ctx, *s); err == nil {
		var was []byte
		if before.ID != "" {
			was, _ = h.payslipFile(d.Ctx, before)
		}
		p, err := pdf.Pages(d.Ctx, [][]byte{now, was}[:1+min(1, len(was))], "")
		if err != nil && was != nil { // the one before may be the broken one
			p, err = pdf.Pages(d.Ctx, [][]byte{now}, "")
		}
		if err == nil {
			copy(pages, p)
		}
	}
	s.Tell(before, pages[0], pages[1])
	return nil
}

func (h *HR) payslipFile(ctx context.Context, s hr.Payslip) ([]byte, error) {
	id, err := strconv.ParseInt(s.File, 10, 64)
	if err != nil {
		return nil, err
	}
	_, b, err := h.k.Files.Read(ctx, id)
	return b, err
}

// signed lets only people with an account at an address.
func (h *HR) signed(f func(w http.ResponseWriter, r *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.k.Auth.Person(r)
		if err == nil {
			err = f(w, r.WithContext(who.With(r.Context(), p)))
		}
		if err != nil {
			h.k.Fail(w, r, err)
		}
	}
}

// inletMost is the most one upload brings.
const inletMost = 60 << 20

// inlet is where the payroll office drops the payslips of a month. Who has
// the link learns nothing here, only that the files have arrived.
func (h *HR) inlet(w http.ResponseWriter, r *http.Request) {
	v := h.view(r)
	v.Hidden, v.Home = true, r.URL.Path
	ctx, _ := h.stranger(r.Context(), v.Lang, "takePayslips", t("Abrechnungen vom Lohnbüro angekommen", "Payslips came from the payroll office"))
	token := r.PathValue("token")
	run, err := Look(ctx, h, func(d *hr.Do) (civil.Date, error) { return d.InletRun(token) })
	if err != nil {
		h.sorry(w, v, err)
		return
	}
	v.Month = hr.MonthName(run).In(v.Lang) + " " + strconv.Itoa(run.Year())
	v.Title = v.T("Abrechnungen für ", "Payslips for ") + v.Month + " | " + v.Company
	if r.Method == http.MethodPost {
		if err := h.takeInlet(ctx, w, r, token, run); err != nil {
			f := fault.Of(err)
			if f.Status >= 500 {
				h.k.Log.Error("payslips by link", "error", err)
			}
			s := f.Say(v.Lang)
			v.Wrong = &s
			h.show(w, f.Status, "inlet", v)
			return
		}
		h.show(w, 200, "inlet-thanks", v)
		return
	}
	h.show(w, 200, "inlet", v)
}

func (h *HR) takeInlet(ctx context.Context, w http.ResponseWriter, r *http.Request, token string, run civil.Date) error {
	r.Body = http.MaxBytesReader(w, r.Body, inletMost)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		return fault.New(413, "too-big", "Das ist zu viel auf einmal. | Zusammen gehen bis zu 60 MB. | Teilen Sie die Dateien auf mehrere Male auf.", "This is too much at once. | Up to 60 MB together. | Send the files in several goes.").With(err)
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	var files [][]byte
	size := int64(0)
	for _, f := range r.MultipartForm.File["files"] {
		size += f.Size
	}
	if err := h.count(ctx, token, len(r.MultipartForm.File["files"]), size); err != nil {
		return err
	}
	for _, f := range r.MultipartForm.File["files"] {
		o, err := f.Open()
		if err != nil {
			return err
		}
		b, err := io.ReadAll(o)
		_ = o.Close()
		if err != nil {
			return err
		}
		files = append(files, b)
	}
	got, err := h.takeIn(ctx, run, files, nil, r.PostFormValue("password"))
	if err != nil {
		return err
	}
	_, err = Work(store.Begin(ctx, nil), h, func(d *hr.Do) (none, error) { return none{}, h.tellCame(d, got) })
	return err
}

// count is written at once, also when the upload fails: it guards against tries.
func (h *HR) count(ctx context.Context, token string, files int, size int64) error {
	_, err := Work(store.Begin(ctx, nil), h, func(d *hr.Do) (none, error) { return none{}, d.CountInlet(token, files, size) })
	return err
}

// tellCame writes to who looks after people that payslips are here.
func (h *HR) tellCame(d *hr.Do, run civil.Date) error {
	w, err := d.WaitPayslips(run)
	if err != nil || w.Title.DE == "" {
		return err
	}
	to, err := d.HRPeople()
	if err != nil {
		return err
	}
	for _, p := range to {
		hi := hr.First(p.Name)
		if err := h.letter(d, "payslips-"+run.String()[:7]+"-"+p.ID, d.Lang(), hr.Letter{To: p, Page: "/payroll/" + run.String()[:7], Button: Text{DE: "Ansehen und austeilen", EN: "Look and hand out"}, Subject: w.Title,
			Body: Text{DE: "Hallo " + hi + ",\n\nvom Lohnbüro kam Post. " + w.Why.DE, EN: "Hello " + hi + ",\n\nthe payroll office sent something. " + w.Why.EN}}); err != nil {
			return err
		}
	}
	return nil
}
