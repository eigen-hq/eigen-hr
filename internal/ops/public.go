package ops

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yuin/goldmark"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// What people see without an account: the jobs, applying, and their own
// welcome page before the first day. Plain HTML without a script.

//go:embed public
var public embed.FS

// rich turns Markdown into HTML; HTML inside it stays text.
func rich(s string) template.HTML {
	var b bytes.Buffer
	if err := goldmark.Convert([]byte(s), &b); err != nil {
		return template.HTML(template.HTMLEscapeString(s)) //nolint:gosec // escaped
	}
	return template.HTML(b.String()) //nolint:gosec // goldmark leaves raw HTML out
}

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"rich":  rich,
	"first": hr.First,
	"facts": func(j hr.PublicJob) []string {
		return slices.DeleteFunc([]string{j.Place, j.Hours, j.Pay}, func(s string) bool { return s == "" })
	},
	"day": func(d civil.Date) string { return d.Time().Format("2.1.2006") },
	"mask": func(s, none string) string {
		if len(s) < 6 {
			return none
		}
		return strings.Repeat("•", 4) + " " + s[len(s)-4:]
	},
}).ParseFS(public, "public/pages.html"))

type view struct {
	Lang, Title, About, Company, Address, Home string
	Back, Hidden                               bool
	Jobs                                       []hr.PublicJob
	Job                                        hr.PublicJob
	Hello                                      hr.Hello
	Missing, Renew                             bool
	In                                         map[string]string
	Wrong                                      *fault.Said
	LD                                         template.JS
}

func (v view) T(de, en string) string { return words1(v.Lang, de, en) }

// linkLasts is how long the link in a mail opens someone's page. After that
// the page sends a new one.
const linkLasts = 180

// key is a link nobody can guess that opens one person's own page. It holds
// for the address it was sent to: with a new one the old link ends.
func (h *HR) key(p hr.Person) string {
	return h.keyTo(p, civil.On(h.Clock()).Add(linkLasts))
}

func (h *HR) keyTo(p hr.Person, until civil.Date) string {
	at := strings.ReplaceAll(until.String(), "-", "")
	m := hmac.New(sha256.New, []byte(h.k.Config.Secret))
	m.Write([]byte("hello/" + p.ID + "/" + at + "/" + strings.ToLower(p.Reach())))
	return p.ID + "." + at + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:18])
}

// opens is whose page a link opens, and whether it still does.
func (h *HR) opens(ctx context.Context, key string) (p hr.Person, ok bool) {
	part := strings.Split(key, ".")
	p, err := Look(ctx, h, func(d *hr.Do) (hr.Person, error) { p, _, err := d.Lead(part[0]); return p, err })
	if err != nil || len(part) != 3 || len(part[1]) != 8 {
		return p, false
	}
	until, err := civil.Parse(part[1][:4] + "-" + part[1][4:6] + "-" + part[1][6:])
	return p, err == nil && !until.Before(civil.On(h.Clock())) && hmac.Equal([]byte(key), []byte(h.keyTo(p, until)))
}

// newLink mails someone a new link to their page, to the address in their
// file and at most once in ten minutes. Whoever asked learns nothing by it.
func (h *HR) newLink(ctx context.Context, p hr.Person) error {
	if p.ID == "" || p.Reach() == "" || p.Stage(civil.On(h.Clock())) == "left" && p.End.Add(90).Before(civil.On(h.Clock())) {
		return nil
	}
	if at, ok := h.links.Load(p.ID); ok && h.Clock().Sub(at.(time.Time)) < 10*time.Minute {
		return nil
	}
	h.links.Store(p.ID, h.Clock())
	return Quiet(ctx, h, func(d *hr.Do) error {
		s, err := d.Settings()
		if err != nil {
			return err
		}
		return h.letter(d, "link-"+p.ID, s.Lang, hr.Letter{To: p, Page: "/", Button: hr.Text{DE: "Zu deiner Seite", EN: "To your page"},
			Subject: hr.Text{DE: "Dein neuer Link", EN: "Your new link"},
			Body: hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\nhier ist ein neuer Link zu deiner Seite. Er gehört nur dir, gib ihn nicht weiter. Hast du ihn nicht bestellt, musst du nichts tun.",
				EN: "Hello " + hr.First(p.Name) + ",\n\nhere is a new link to your page. It is yours alone, do not pass it on. If you did not ask for it, there is nothing to do."}})
	})
}

// stranger is someone without an account, as far as the log goes.
func (h *HR) stranger(ctx context.Context, lang, op string, title words.T) (context.Context, *store.Act) {
	a := &store.Act{Op: op, Title: title}
	return store.Begin(who.With(ctx, who.App(who.Rule, lang)), a), a
}

func (h *HR) Public(k *app.Kit, mux *http.ServeMux) {
	h.clockPages(k, mux)
	mux.HandleFunc("GET /join/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		if name != "page.css" && name != "jakarta.woff2" {
			k.Limit(120, h.job)(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFileFS(w, r, public, "public/"+name)
	})
	mux.HandleFunc("GET /join", k.Limit(120, func(w http.ResponseWriter, r *http.Request) {
		v := h.view(r)
		l, err := Look(r.Context(), h, func(d *hr.Do) ([]hr.PublicJob, error) { return d.PublicJobs() })
		if err != nil {
			h.sorry(w, v, err)
			return
		}
		v.Jobs, v.Title = l, v.T("Arbeite mit uns", "Work with us")+" | "+v.Company
		h.show(w, 200, "jobs", v)
	}))
	mux.HandleFunc("POST /join/{file}", k.Limit(6, h.apply))
	mux.HandleFunc("GET /hello/{key}", k.Limit(60, h.hello))
	mux.HandleFunc("POST /hello/{key}", k.Limit(20, h.hello))
}

func (h *HR) view(r *http.Request) view {
	v := view{Lang: words.Pick(r.Header.Get("Accept-Language")), In: map[string]string{}, Home: "/join"}
	s, _ := Look(r.Context(), h, func(d *hr.Do) (hr.Settings, error) { return d.Settings() })
	if r.Header.Get("Accept-Language") == "" {
		v.Lang = s.Lang
	}
	v.Company = cmp.Or(s.Company, h.k.Company(r.Context()), "Eigen HR")
	v.Address = v.Company
	if s.Town != "" {
		v.Address += ", " + s.Street + ", " + s.Town
	}
	return v
}

func (h *HR) show(w http.ResponseWriter, status int, name string, v view) {
	var b bytes.Buffer
	if err := pages.ExecuteTemplate(&b, name, v); err != nil {
		h.k.Log.Error("page", "name", name, "error", err)
		http.Error(w, "this page does not work right now", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = b.WriteTo(w)
}

func (h *HR) sorry(w http.ResponseWriter, v view, err error) {
	f := fault.Of(err)
	if f.Status >= 500 {
		h.k.Log.Error("public page", "error", err)
	}
	s := f.Say(v.Lang)
	v.Wrong, v.Title, v.Hidden = &s, s.Error, true
	h.show(w, f.Status, "sorry", v)
}

var noJob = fault.New(404, "no-job", "Diese Stelle ist nicht mehr offen. | Sie wurde besetzt oder zurückgezogen. | Vielleicht passt eine andere: oben geht es zu allen Stellen.", "This job is no longer open. | It was filled or taken back. | Perhaps another one fits: all jobs are linked above.")

func (h *HR) openJob(ctx context.Context, slug string) (hr.PublicJob, error) {
	l, err := Look(ctx, h, func(d *hr.Do) ([]hr.PublicJob, error) { return d.PublicJobs() })
	for _, j := range l {
		if j.Slug == slug {
			return j, nil
		}
	}
	return hr.PublicJob{}, cmp.Or(err, error(noJob))
}

func (h *HR) job(w http.ResponseWriter, r *http.Request) {
	v := h.view(r)
	v.Back = true
	j, err := h.openJob(r.Context(), r.PathValue("file"))
	if err != nil {
		h.sorry(w, v, err)
		return
	}
	h.showJob(w, 200, v, j)
}

func (h *HR) showJob(w http.ResponseWriter, status int, v view, j hr.PublicJob) {
	v.Job, v.Title, v.About = j, j.Title+" | "+v.Company, cut(strings.Join(strings.Fields(j.Words), " "), 160)
	// Search engines for jobs read this (schema.org), so the ad is found without a job board.
	ld := map[string]any{"@context": "https://schema.org", "@type": "JobPosting", "title": j.Title, "description": string(rich(j.Words)), "datePosted": j.Opened, "directApply": true,
		"hiringOrganization": map[string]any{"@type": "Organization", "name": v.Company}, "url": h.url("/join/" + j.Slug)}
	if j.Place != "" {
		ld["jobLocation"] = map[string]any{"@type": "Place", "address": j.Place}
	}
	raw, _ := json.Marshal(ld)
	v.LD = template.JS(raw) //nolint:gosec // Marshal escapes < and >
	h.show(w, status, "job", v)
}

// apply takes an application in from the page.
func (h *HR) apply(w http.ResponseWriter, r *http.Request) {
	v := h.view(r)
	v.Back = true
	ctx, _ := h.stranger(r.Context(), v.Lang, "addApplicant", t("Bewerbung kam an", "An application came in"))
	j, err := h.openJob(ctx, r.PathValue("file"))
	if err != nil {
		h.sorry(w, v, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 21<<20)
	err = r.ParseMultipartForm(4 << 20)
	for _, f := range []string{"name", "mail", "phone", "words"} {
		v.In[f] = r.PostFormValue(f)
	}
	fail := func(err error) {
		s := fault.Of(err).Say(v.Lang)
		v.Wrong = &s
		h.showJob(w, fault.Of(err).Status, v, j)
	}
	if err != nil {
		fail(fault.New(413, "too-big", "Deine Unterlagen sind zu groß. | Zusammen gehen bis zu 20 MB. | Schick uns nur das Wichtigste, den Rest bringst du zum Gespräch mit.", "Your papers are too big. | Up to 20 MB together. | Send only what matters most and bring the rest to the talk.").With(err))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	if r.PostFormValue("website") != "" { // a field no person sees
		h.show(w, 200, "thanks", v)
		return
	}
	kept, took := []int64{}, false
	defer func() { // a form that was not taken leaves nothing here
		for _, id := range kept {
			if !took {
				_ = h.k.Files.Forget(context.WithoutCancel(ctx), id)
			}
		}
	}()
	x := hr.Application{Name: cut(v.In["name"], 120), Mail: cut(v.In["mail"], 200), Phone: cut(v.In["phone"], 60), Words: cut(v.In["words"], 8000), Keep: r.PostFormValue("keep") != ""}
	for i, f := range r.MultipartForm.File["files"] {
		if i == 6 {
			break
		}
		if n := strings.ToLower(f.Filename); !slices.ContainsFunc([]string{".pdf", ".docx", ".odt", ".txt"}, func(e string) bool { return strings.HasSuffix(n, e) }) {
			fail(fault.New(415, "file-kind", "„"+f.Filename+"“ kann ich nicht öffnen. | Ich lese PDF, Word (docx), Writer (odt) und reinen Text. | Speichere die Datei als PDF und schick sie noch einmal.", "I cannot open “"+f.Filename+"”. | I read PDF, Word (docx), Writer (odt) and plain text. | Save the file as a PDF and send it again."))
			return
		}
		o, err := f.Open()
		if err != nil {
			fail(err)
			return
		}
		put, err := h.k.Files.Put(ctx, f.Filename, o)
		_ = o.Close()
		if err != nil {
			fail(err)
			return
		}
		kept = append(kept, put.ID)
		x.Files = append(x.Files, hr.Attached{ID: strconv.FormatInt(put.ID, 10), Name: put.Name})
	}
	_, err = Work(ctx, h, func(d *hr.Do) (hr.Applicant, error) {
		d.By = hr.Actor{} // a stranger, not the app
		id, err := d.JobAt(j.Slug)
		if err != nil {
			return hr.Applicant{}, err
		}
		x.Job = id
		a, err := d.Apply(x, true)
		if err != nil {
			return a, err
		}
		store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
		if err := h.toApplicant(d, "thanks-"+a.ID, a, mailOut{Subject: v.T("Deine Bewerbung ist angekommen: ", "Your application has arrived: ") + j.Title,
			Text: v.T("Hallo,\n\ndanke für deine Bewerbung als "+j.Title+". Ein Mensch liest sie und meldet sich in den nächsten Tagen bei dir, so oder so.\n\nMöchtest du etwas ergänzen, schick das Formular einfach noch einmal ab, es kommt dann dazu:\n"+h.url("/join/"+j.Slug)+"\n\nViele Grüße\n"+v.Company,
				"Hello,\n\nthank you for applying as "+j.Title+". A person reads it and gets back to you in the next days, either way.\n\nTo add something, just send the form again, it is added to it:\n"+h.url("/join/"+j.Slug)+"\n\nKind regards\n"+v.Company)}); err != nil {
			return a, err
		}
		return a, h.k.Jobs.Add(d.Ctx, "read-application", a.ID, byID{a.ID}, time.Time{})
	})
	if err != nil {
		fail(err)
		return
	}
	took = true
	v.Title = v.T("Danke", "Thank you") + " | " + v.Company
	h.show(w, 200, "thanks", v)
}

// hello is a person's own page before the first day: their contract, and what
// the pay needs.
func (h *HR) hello(w http.ResponseWriter, r *http.Request) {
	v := h.view(r)
	v.Hidden, v.Home = true, r.URL.Path
	who, ok := h.opens(r.Context(), r.PathValue("key"))
	if !ok {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if v.Renew = true; r.PostFormValue("new") != "" {
			if err := h.newLink(r.Context(), who); err != nil {
				h.sorry(w, v, err)
				return
			}
			v.Renew, v.Title = false, v.T("Schau in deine Mails", "Look at your mail")+" | "+v.Company
			h.show(w, 200, "sent", v)
			return
		}
		h.sorry(w, v, fault.New(404, "no-link", "Dieser Link öffnet nichts mehr. | Er gilt ein halbes Jahr und nur für die Adresse, an die er ging. Oder am Ende fehlt ein Stück. | Ich schicke dir gern einen neuen.", "This link opens nothing any more. | It works for half a year and only for the address it went to. Or its end is missing. | I can send you a new one."))
		return
	}
	as := func(d *hr.Do) *hr.Do {
		d.By = hr.Actor{ID: who.ID, Name: who.Name, Link: who.Reach()}
		return d
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		_ = r.ParseForm()
		err := h.helloPost(r, v.Lang, as)
		if err == nil {
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		}
		s := fault.Of(err).Say(v.Lang)
		v.Wrong = &s
	}
	x, err := Look(r.Context(), h, func(d *hr.Do) (hr.Hello, error) { return as(d).Hello() })
	if err != nil {
		h.sorry(w, v, err)
		return
	}
	if f := r.URL.Query().Get("file"); f != "" {
		n, _ := strconv.ParseInt(f, 10, 64)
		if slices.ContainsFunc(x.Papers, func(p hr.Paper) bool { return p.File == f }) {
			if err := h.k.Files.Serve(w, r, n); err != nil {
				h.sorry(w, v, err)
			}
			return
		}
	}
	for _, m := range x.Missing {
		v.Missing = v.Missing || slices.Contains([]string{"address", "born", "iban", "taxId", "socialNo", "insurer"}, m)
	}
	v.Hello, v.Title = x, v.T("Willkommen", "Welcome")+" | "+v.Company
	h.show(w, 200, "hello", v)
}

func (h *HR) helloPost(r *http.Request, lang string, as func(*hr.Do) *hr.Do) error {
	if id := r.PostForm.Get("agree"); id != "" {
		ctx, a := h.stranger(r.Context(), lang, "agreePaper", t("Zugestimmt", "Agreed"))
		a.Lasting = "Mit dem Ja gilt der Vertrag. With the yes the contract holds."
		_, err := Work(ctx, h, func(d *hr.Do) (hr.Paper, error) {
			if _, err := as(d).Hello(); err != nil {
				return hr.Paper{}, err
			}
			p, err := d.AgreePaper(id)
			store.Note(d.Ctx, ref("person", p.Person), d.By.Name)
			return p, err
		})
		return err
	}
	c := hr.Change{}
	str := func(key string) *string {
		v := strings.TrimSpace(r.PostForm.Get(key))
		if v == "" {
			return nil
		}
		v = cut(v, 200)
		return &v
	}
	c.Phone, c.Street, c.Town, c.IBAN, c.TaxID, c.SocialNo, c.Insurer = str("phone"), str("street"), str("town"), str("iban"), str("taxId"), str("socialNo"), str("insurer")
	if b, err := civil.Parse(r.PostForm.Get("born")); err == nil && !b.IsZero() {
		c.Born = &b
	}
	ctx, _ := h.stranger(r.Context(), lang, "changePerson", t("Angaben ergänzt", "Added details"))
	_, err := Work(ctx, h, func(d *hr.Do) (hr.Person, error) {
		if _, err := as(d).Hello(); err != nil {
			return hr.Person{}, err
		}
		c.ID = d.By.ID
		return h.change(d, c)
	})
	return err
}
