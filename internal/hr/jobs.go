package hr

import (
	"cmp"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Job is a place to fill.
type Job struct {
	ID     string   `json:"id"`
	Slug   string   `json:"slug"`
	Title  string   `json:"title"`
	Words  string   `json:"words"`
	Needs  []string `json:"needs"` // what the job asks for, one sentence each
	Place  string   `json:"place"`
	Hours  string   `json:"hours"`
	Pay    string   `json:"pay"` // as the ad says it: the range and what comes with it
	Team   string   `json:"team"`
	Lead   string   `json:"lead"`
	Leads  string   `json:"leadName,omitempty"`
	State  string   `json:"state"` // draft, open, closed; standing: for who names no job
	Opened string   `json:"opened,omitempty"`
	PayRange
	PayMore string     `json:"payMore,omitempty"` // what stands beside the range, such as extra pay at night
	Street  string     `json:"street,omitempty"`  // where the work is; empty: at the company's address
	Town    string     `json:"town,omitempty"`
	Until   civil.Date `json:"until,omitzero"` // the last day to apply
	Start   civil.Date `json:"start,omitzero" jsonschema:"from when somebody is wanted"`
	Seats   int        `json:"seats,omitempty" jsonschema:"how many people are wanted, where it is more than one"`
	// Asked is the lead who needs somebody, until who looks after people says
	// yes and publishes it.
	Asked string `json:"-"`
	Asks  string `json:"askedBy,omitempty" jsonschema:"the lead who needs somebody, by name: it takes the yes of who looks after people, which is openJob; closeJob is the no"`
	Says  Text   `json:"says,omitzero" jsonschema:"after writing it: where it lies now, and what is there already"`
	Page  string `json:"page,omitempty" jsonschema:"where anyone reads it and applies, once it is public"`
	// Stages counts the applicants by where they are.
	Stages map[string]int `json:"stages,omitempty"`
	// New names who still waits for a first answer, the longest first, and since when.
	New   []string `json:"new,omitempty"`
	Since string   `json:"since,omitempty"`
	// Notes: what may be wrong with the ad.
	Notes []AdNote `json:"notes,omitempty"`
}

const jobCols = `id, slug, title, words, needs, place, hours, pay, team, lead, state, opened, pay_from, pay_to, pay_per, street, town, until, start, seats, asked`

func scanJob(r scanner) (j Job, err error) {
	err = r.Scan(&j.ID, &j.Slug, &j.Title, &j.Words, js[[]string]{&j.Needs}, &j.Place, &j.Hours, &j.PayMore, &j.Team, &j.Lead, &j.State, &j.Opened, &j.From, &j.To, &j.Per, &j.Street, &j.Town, &j.Until, &j.Start, &j.Seats, &j.Asked)
	if j.Seats < 2 {
		j.Seats = 0 // one goes without saying
	}
	if j.From == 0 { // from before there were numbers
		j.PayRange, j.PayMore = readPay(j.PayMore)
	}
	j.said("de")
	return j, err
}

// Stages an application goes through. Only a person moves one on, or says no.
var Stages = []string{"new", "talk", "offer", "hired", "no"}

// fills says whether the asker looks at the applicants of a job.
func (d *Do) fills(j Job) bool { return d.By.HR || j.Lead != "" && j.Lead == d.By.ID }

var errNotFilling = fault(403, "not-yours", Text{"Diese Stelle besetzt jemand anderes.", "Someone else fills this job."},
	Text{"Entwürfe und Bewerbungen sehen nur, wer die Stelle besetzt, und wer sich um Personal kümmert.", "Drafts and applications are open to who fills the job and to who looks after people."},
	Text{"Frag jemanden, der sich um Personal kümmert.", "Ask someone who looks after people."}, "")

func (d *Do) job1(id string) (Job, error) {
	j, ok, err := one(d, scanJob, `SELECT `+jobCols+` FROM jobs WHERE id = ? OR slug = ?`, id, id)
	if err == nil && !ok {
		err = notFound("Diese Stelle", "This job")
	}
	return j, err
}

// Jobs are the places to fill the asker has to do with; everyone sees the
// open ones, because colleagues know the best people.
func (d *Do) Jobs() ([]Job, error) {
	all, err := list(d, scanJob, `SELECT `+jobCols+` FROM jobs ORDER BY state = 'closed', opened DESC, title`)
	if err != nil {
		return nil, err
	}
	counts, err := list(d, func(r scanner) (c struct {
		job, stage string
		n          int
	}, err error) {
		return c, r.Scan(&c.job, &c.stage, &c.n)
	}, `SELECT job, stage, count(*) FROM applicants GROUP BY job, stage`)
	if err != nil {
		return nil, err
	}
	fresh, err := list(d, func(r scanner) (a [3]string, err error) { return a, r.Scan(&a[0], &a[1], &a[2]) },
		`SELECT job, name, came FROM applicants WHERE stage = 'new' AND gone_on = '' ORDER BY came`)
	if err != nil {
		return nil, err
	}
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	called, err := d.names()
	if err != nil {
		return nil, err
	}
	out := []Job{}
	for _, j := range all {
		j.Leads, j.Asks = called[j.Lead], called[j.Asked]
		j.said(s.Lang)
		if !d.fills(j) {
			if j.State == "open" {
				out = append(out, j)
			}
			continue
		}
		j.Stages = map[string]int{}
		for _, c := range counts {
			if c.job == j.ID {
				j.Stages[c.stage] = c.n
			}
		}
		for _, a := range fresh {
			if a[0] == j.ID {
				j.New, j.Since = append(j.New, a[1]), cmp.Or(j.Since, a[2])
			}
		}
		j.Notes = d.checkAd(j, s)
		out = append(out, j)
	}
	return out, nil
}

// slug turns a title into the end of an address.
func slug(s string) string {
	s = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "Ä", "ae", "Ö", "oe", "Ü", "ue").Replace(s)
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String()[:min(b.Len(), 60)], "-")
}

// KeepJob writes or changes a job. It is on nobody's screen outside until it
// is opened.
func (d *Do) KeepJob(j Job) (Job, error) {
	switch {
	case d.By.HR:
	case j.ID == "": // a lead needs somebody: the draft waits for a yes
		if lead, err := d.IsLead(); err != nil || !lead {
			return j, cmp.Or(err, errNotYours)
		}
		me, err := d.person(d.By.ID)
		if err != nil {
			return j, err
		}
		j.Asked, j.Lead, j.Team = me.ID, me.ID, cmp.Or(j.Team, me.Team)
	default:
		was, err := d.job1(j.ID)
		if err != nil {
			return j, err
		}
		if !d.fills(was) {
			return j, errNotFilling
		}
		j.Lead = was.Lead
	}
	j.Title = strings.TrimSpace(j.Title)
	if j.Title == "" {
		return j, bad("no-title", Text{"Wen sucht ihr?", "Who are you looking for?"}, Text{"Ohne einen Titel findet die Stelle niemand.", "Nobody finds a job without a title."}, Text{"Nenn die Stelle, zum Beispiel Bäcker (m/w/d).", "Name the job, for example Baker (m/f/d)."})
	}
	var asked []string
	if j.ID != "" {
		was, err := d.job1(j.ID)
		if err != nil {
			return j, err
		}
		j.Slug, j.State, j.Opened, j.Asked, asked = was.Slug, was.State, was.Opened, was.Asked, was.Needs
	} else {
		j.ID, j.State = newID("j"), "draft"
		base := slug(strings.Split(j.Title, "(")[0])
		if base == "" {
			base = "job"
		}
		j.Slug = base
		for n := 2; ; n++ {
			if _, ok, err := one(d, text, `SELECT id FROM jobs WHERE slug = ?`, j.Slug); err != nil {
				return j, err
			} else if !ok {
				break
			}
			j.Slug = base + "-" + itoa(n)
		}
	}
	// The numbers someone gave count, otherwise those in the words.
	if p, more := readPay(j.Pay); j.From == 0 {
		j.PayRange, j.PayMore = p, more
	} else {
		j.PayMore = more
	}
	if j.To != 0 && j.To < j.From {
		j.From, j.To = j.To, j.From
	}
	if j.Per != "hour" && j.Per != "year" {
		j.Per = "month"
	}
	s, err := d.Settings()
	if err != nil {
		return j, err
	}
	j.said(s.Lang)
	j.Needs = slices.DeleteFunc(j.Needs, func(s string) bool { return strings.TrimSpace(s) == "" })
	if j.Needs == nil {
		j.Needs = []string{}
	}
	j.Notes = d.checkAd(j, s)
	if !slices.Equal(asked, j.Needs) { // what was read answers other needs
		if err := d.exec(`UPDATE applicants SET read = '', unread = '' WHERE job = ? AND stage NOT IN ('hired', 'no')`, j.ID); err != nil {
			return j, err
		}
	}
	if j.Asked != "" {
		j.Asks = d.Name(j.Asked)
	}
	if j.State == "draft" {
		if j.Says, err = d.saysOf(j); err != nil {
			return j, err
		}
	}
	return j, d.exec(`INSERT INTO jobs (`+jobCols+`, changed) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET start = excluded.start, seats = excluded.seats, pay_from = excluded.pay_from, pay_to = excluded.pay_to, pay_per = excluded.pay_per, street = excluded.street, town = excluded.town, until = excluded.until, title = excluded.title, words = excluded.words, needs = excluded.needs, place = excluded.place, hours = excluded.hours, pay = excluded.pay, team = excluded.team, lead = excluded.lead, state = excluded.state, opened = excluded.opened, changed = excluded.changed`,
		j.ID, j.Slug, j.Title, j.Words, asJSON(j.Needs), j.Place, j.Hours, j.PayMore, j.Team, j.Lead, j.State, j.Opened, j.From, j.To, j.Per, j.Street, j.Town, j.Until, j.Start, max(j.Seats, 1), j.Asked, d.stamp())
}

// name is what the job is called without the (m/w/d).
func (j Job) name() string { return strings.TrimSpace(strings.Split(j.Title, "(")[0]) }

// Facts are what an ad says at a glance: when, how many, how long, for how much.
func (j Job) Facts(today civil.Date) Text {
	de, en := []string{}, []string{}
	if j.Seats > 1 {
		de, en = append(de, itoa(j.Seats)+" Stellen"), append(en, itoa(j.Seats)+" openings")
	}
	switch b := j.begins(today); {
	case j.Start.After(today):
		de, en = append(de, "ab "+b.DE), append(en, "from "+b.EN)
	case !j.Start.IsZero():
		de, en = append(de, "ab sofort"), append(en, "right away")
	}
	for _, x := range []string{j.Hours, j.Pay} {
		if x != "" {
			de, en = append(de, x), append(en, x)
		}
	}
	return Text{join(de), join(en)}
}

// saysOf is what to know about a draft: whose yes it waits for, and whether the
// same is looked for already.
func (d *Do) saysOf(j Job) (Text, error) {
	out := Text{}
	if j.Asked != "" && !d.By.HR {
		out = Text{"Der Entwurf liegt jetzt beim Personal.", "The draft is with HR now."}
		if l := d.hrNames(); len(l) > 0 {
			out = Text{"Der Entwurf liegt jetzt bei " + and(l, "und") + ".", "The draft is with " + and(l, "and") + " now."}
		}
		if j.Pay == "" {
			out.DE += " Das Gehalt kommt dort dazu."
			out.EN += " The pay is added there."
		}
		out.DE += " Im Internet steht er erst mit einem Ja von dort. Du bekommst dann Bescheid."
		out.EN += " It is on the internet only with a yes from there. You then hear of it."
	}
	same, err := d.running(j)
	return Text{strings.TrimSpace(out.DE + " " + same.DE), strings.TrimSpace(out.EN + " " + same.EN)}, err
}

// running says that the same job is out there already, with how many people
// who applied and still wait.
func (d *Do) running(j Job) (Text, error) {
	l, err := list(d, scanJob, `SELECT `+jobCols+` FROM jobs WHERE state = 'open' AND id <> ?`, j.ID)
	i := slices.IndexFunc(l, func(x Job) bool { return slug(x.name()) == slug(j.name()) })
	if err != nil || i < 0 {
		return Text{}, err
	}
	out := Text{"Für " + l[i].name() + " läuft schon eine Anzeige", "There is an ad for " + l[i].name() + " already"}
	if d.fills(l[i]) { // who applied is not for everyone
		n, _, err := one(d, count, `SELECT count(*) FROM applicants WHERE job = ? AND stage NOT IN ('no', 'hired')`, l[i].ID)
		if err != nil {
			return Text{}, err
		}
		switch n {
		case 0:
			out.DE, out.EN = out.DE+", noch ohne Bewerbung", out.EN+", with no application yet"
		case 1:
			out.DE, out.EN = out.DE+", mit einer Bewerbung", out.EN+", with one application"
		default:
			out.DE, out.EN = out.DE+", mit "+itoa(n)+" Bewerbungen", out.EN+", with "+itoa(n)+" applications"
		}
	}
	return Text{out.DE + ".", out.EN + "."}, nil
}

// JobLead is who chooses for a job; empty for a new one.
func (d *Do) JobLead(id string) (string, error) {
	lead, _, err := one(d, text, `SELECT lead FROM jobs WHERE id = ?`, id)
	return lead, err
}

// IsOpen says whether anyone outside can read a job.
func (d *Do) IsOpen(id string) (bool, error) {
	n, _, err := one(d, count, `SELECT count(*) FROM jobs WHERE id = ? AND state = 'open'`, id)
	return n > 0, err
}

// OpenJob puts a job on the page anyone can read; CloseJob takes it off.
func (d *Do) OpenJob(id string) (Job, error) {
	j, err := d.job1(id)
	if err != nil {
		return j, err
	}
	if !d.fills(j) {
		return j, errNotFilling
	}
	if j.Asked != "" && !d.By.HR {
		next := d.askThem()
		if j.State == "draft" {
			next = Text{"Dein Entwurf liegt dort schon. Sobald die Anzeige draußen ist, bekommst du Bescheid.", "Your draft is with them already. As soon as the ad is out, you hear of it."}
		}
		return j, fault(403, "needs-hr", Text{"Dafür braucht es ein Ja vom Personal.", "This takes a yes from HR."}, Text{"Ob jemand dazukommt, entscheidet, wer sich um Personal kümmert.", "Whether somebody joins is up to who looks after people."}, next, "")
	}
	if strings.TrimSpace(j.Words) == "" {
		return j, fault(409, "no-words", Text{"Die Anzeige ist noch leer.", "The ad is still empty."}, Text{"Wer sie liest, will wissen, was auf ihn zukommt.", "Who reads it wants to know what to expect."}, Text{"Schreib ein paar Sätze, oder lass sie dir entwerfen.", "Write a few sentences, or have them drafted."}, "keepJob")
	}
	if !j.Until.IsZero() && j.Until.Before(d.today()) {
		j.Until = civil.Date{} // it is looked for again
	}
	s, err := d.Settings()
	if err != nil {
		return j, err
	}
	j.State, j.Notes = "open", d.checkAd(j, s)
	if j.Opened == "" {
		j.Opened = d.stamp()
	}
	if err := d.exec(`UPDATE jobs SET state = 'open', opened = ?, until = ?, asked = '', changed = ? WHERE id = ?`, j.Opened, j.Until, d.stamp(), j.ID); err != nil {
		return j, err
	}
	return j, d.exec(`UPDATE applicants SET gone_on = '' WHERE job = ? AND stage NOT IN ('no', 'hired') AND gone_on <> ''`, j.ID)
}

func (d *Do) CloseJob(id string) (Job, error) {
	j, err := d.job1(id)
	if err != nil {
		return j, err
	}
	if !d.fills(j) {
		return j, errNotFilling
	}
	j.State = "closed"
	if err := d.exec(`UPDATE jobs SET state = 'closed', changed = ? WHERE id = ?`, d.stamp(), j.ID); err != nil {
		return j, err
	}
	// From here on nobody decides on them any more, so their time runs too.
	return j, d.exec(`UPDATE applicants SET gone_on = ? WHERE job = ? AND stage NOT IN ('no', 'hired') AND gone_on = ''`, law.ApplicationTo(d.today()), j.ID)
}

// unanswered sets the day applications go that nobody decided on: those of a
// job that is closed, and those nothing moved in for a year.
func (d *Do) unanswered() error {
	return d.exec(`UPDATE applicants SET gone_on = ? WHERE stage NOT IN ('no', 'hired') AND gone_on = ''
		AND (moved < ? OR job IN (SELECT id FROM jobs WHERE state = 'closed'))`, law.ApplicationTo(d.today()), d.Now.AddDate(-1, 0, 0).UTC().Format(time.RFC3339))
}

// AdNote is a word in an ad that can cost the company money or good people.
type AdNote struct {
	Code string     `json:"code"` // gender, age, native, photo, history, pay, range, wage, hours, address
	Word string     `json:"word,omitempty"`
	Says Text       `json:"says,omitzero"`
	on   civil.Date // wage: the day it is measured by, when that is not today
}

var adWords = []struct{ code, word string }{
	{"age", "junges team"}, {"age", "junge mitarbeiter"}, {"age", "digital native"}, {"age", "berufsanfänger"}, {"age", "young team"}, {"age", "jung und dynamisch"},
	{"native", "muttersprach"}, {"native", "native speaker"}, {"native", "akzentfrei"},
	{"photo", "mit foto"}, {"photo", "lichtbild"}, {"photo", "with photo"}, {"photo", "familienstand"}, {"photo", "geburtsdatum"},
	{"history", "bisheriges gehalt"}, {"history", "bisherigen gehalt"}, {"history", "aktuelles gehalt"}, {"history", "aktuellen gehalt"}, {"history", "letztes gehalt"}, {"history", "letzten gehalt"}, {"history", "jetziges gehalt"}, {"history", "jetzigen gehalt"},
	{"history", "gehaltsnachweis"}, {"history", "lohnabrechnung"}, {"history", "gehaltsabrechnung"}, {"history", "current salary"}, {"history", "salary history"}, {"history", "previous salary"},
}

// CheckAd reads an ad for what the equal treatment act (AGG) forbids and for
// what is missing.
func CheckAd(j Job) []AdNote {
	out := []AdNote{}
	t := strings.ToLower(j.Title)
	marks := []string{"m/w/d", "w/m/d", "d/m/w", "gn", "all genders", "m/f/d", "f/m/d", "m/w/x", "*in", ":in", "_in"}
	neutral := strings.Contains(t, "kraft") || strings.Contains(t, "leitung") || strings.Contains(t, "assistenz") || strings.Contains(t, "hilfe") || strings.Contains(t, "person")
	if !neutral && !slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(t, m) }) {
		out = append(out, AdNote{Code: "gender", Word: j.Title})
	}
	all := strings.ToLower(j.Words + "\n" + strings.Join(j.Needs, "\n"))
	for _, w := range adWords {
		if strings.Contains(all, w.word) {
			out = append(out, AdNote{Code: w.code, Word: w.word})
		}
	}
	return out
}

// checkAd adds what is missing for the ad to be found, with what the company knows already.
func (d *Do) checkAd(j Job, s Settings) []AdNote {
	out := append(CheckAd(j), adPay(j, d.today())...)
	if j.Asked != "" && !d.By.HR { // a lead sees no pay: who looks after people adds it
		out = slices.DeleteFunc(out, func(n AdNote) bool { return n.Code == "pay" })
	}
	if len(j.Employment()) == 0 {
		out = append(out, AdNote{Code: "hours"})
	}
	if _, _, _, ok := j.at(s).Address(); !ok {
		out = append(out, AdNote{Code: "address"})
	}
	for i := range out {
		out[i].Says = out[i].words()
	}
	return out
}

// at fills in where the work is: at the company, unless the job says otherwise.
func (j Job) at(s Settings) Job {
	if j.Street == "" && j.Town == "" {
		j.Street, j.Town = s.Street, s.Town
	}
	return j
}

// Applicant is someone who wants to work here.
type Applicant struct {
	ID       string     `json:"id"`
	Job      string     `json:"job"`
	Name     string     `json:"name"`
	Mail     string     `json:"mail"`
	Phone    string     `json:"phone,omitempty"`
	Words    string     `json:"words,omitempty"`
	JobTitle string     `json:"jobTitle,omitempty" jsonschema:"set when they were looked for across jobs"`
	Files    []Attached `json:"files"`
	Read     []NeedMet  `json:"read"`
	Unread   string     `json:"unread,omitempty" jsonschema:"why nothing was read out of it yet: no-words (its files say at closed why), no-model, later (the model does not answer, the app tries again by itself) or refused (the model cannot cope with it: a person reads it)"`
	Stage    string     `json:"stage"`
	Came     string     `json:"came"`
	Moved    string     `json:"moved"`
	By       string     `json:"by,omitempty"` // who moved them there
	TalkAt   string     `json:"talkAt,omitempty"`
	Keep     bool       `json:"keep,omitempty"`
	GoneOn   civil.Date `json:"goneOn,omitzero"` // everything about them is deleted then
	Source   string     `json:"source,omitempty"`
	Person   string     `json:"person,omitempty"` // the file, once they are hired
	// Address is the mailbox of ours they wrote to, Wrote when they answered
	// last, until someone here saw to it. Letter is their last Message-ID.
	Address string `json:"address,omitempty"`
	Letter  string `json:"-"`
	Wrote   string `json:"wrote,omitempty"`
	// Unsure is mail when the mail server could not confirm who sent the
	// application.
	Unsure string `json:"unsure,omitempty" jsonschema:"mail: the mail server could not confirm the sender, so nobody knows whether it is really from them"`
	// Lost is when a mail to them went out that did not arrive, until someone
	// reaches them another way.
	Lost string      `json:"lost,omitempty"`
	Said []Remark    `json:"said,omitempty"`
	Fair *FairNotice `json:"fair,omitempty"`
	Meet *Meet       `json:"meet,omitempty" jsonschema:"the date for an interview: the times that were offered, or the one that is set"`
}

// Attached is a file that came along, with the text in it.
type Attached struct {
	ID   string `json:"id,omitempty" jsonschema:"the number of the uploaded file"`
	Name string `json:"name"`
	Text string `json:"text,omitempty" jsonschema:"the words in it"`
	// ByEye says that a model copied the words off a picture.
	ByEye bool `json:"byEye,omitempty" jsonschema:"the words were read off a picture, so a letter can be wrong: the original counts"`
	// Closed is why nobody could read it here, so that what it says is not
	// taken for missing.
	Closed string `json:"closed,omitempty" jsonschema:"why it could not be read: locked (it wants a password), big, broken, or picture (the model does not read pictures). What it may say about the job is not known then: open the original"`
	// Unsure says that it came later in the applicant's name, and nobody
	// checked who sent it.
	Unsure bool `json:"unsure,omitempty" jsonschema:"it came later in the applicant's name, and who sent it was not checked"`
}

// NeedMet is what an application says about one thing the job asks for: the
// applicant's own words, never a grade.
type NeedMet struct {
	Need  string `json:"need"`
	Quote string `json:"quote,omitempty"` // empty: nothing in it
	Other bool   `json:"other,omitempty" jsonschema:"the quote speaks of it without saying that they have it: something near it, or that they do not. Ask them"`
	From  string `json:"from,omitempty"` // letter, or a file's name
}

// Remark is a note, or a mail to or from the applicant.
type Remark struct {
	ID    string `json:"id"`
	By    string `json:"by"`
	At    string `json:"at"`
	Mail  bool   `json:"mail,omitempty"`
	Words string `json:"words"`
	// Unsure is form or mail when nobody could check that it is really from
	// the applicant.
	Unsure string `json:"unsure,omitempty" jsonschema:"set when it came in the applicant's name but the sender was not checked: form (over the page for applications) or mail"`
}

// FairNotice says what a person decides here and by when it is polite.
type FairNotice struct {
	Days int `json:"days"` // waiting for a word
}

const applicantCols = `id, job, name, mail, phone, words, files, read, stage, came, moved, moved_by, talk_at, keep, gone_on, source, person, address, letter, wrote, unread, unsure`

func scanApplicant(r scanner) (a Applicant, err error) {
	a.Files, a.Read = []Attached{}, []NeedMet{}
	return a, r.Scan(&a.ID, &a.Job, &a.Name, &a.Mail, &a.Phone, &a.Words, js[[]Attached]{&a.Files}, js[[]NeedMet]{&a.Read}, &a.Stage, &a.Came, &a.Moved, &a.By, &a.TalkAt, &a.Keep, &a.GoneOn, &a.Source, &a.Person, &a.Address, &a.Letter, &a.Wrote, &a.Unread, &a.Unsure)
}

func (d *Do) saveApplicant(a Applicant) error {
	read := ""
	if len(a.Read) > 0 {
		read = asJSON(a.Read)
	}
	return d.exec(`INSERT INTO applicants (`+applicantCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET job = excluded.job, name = excluded.name, mail = excluded.mail, phone = excluded.phone, words = excluded.words, files = excluded.files, read = excluded.read, stage = excluded.stage, moved = excluded.moved, moved_by = excluded.moved_by, talk_at = excluded.talk_at, keep = excluded.keep, gone_on = excluded.gone_on, person = excluded.person, address = excluded.address, letter = excluded.letter, wrote = excluded.wrote, unread = excluded.unread`,
		a.ID, a.Job, a.Name, a.Mail, a.Phone, a.Words, asJSON(a.Files), read, a.Stage, a.Came, a.Moved, a.By, a.TalkAt, a.Keep, a.GoneOn, a.Source, a.Person, a.Address, a.Letter, a.Wrote, a.Unread, a.Unsure)
}

// Applicants of a job in the order they came: there is no ranking.
func (d *Do) Applicants(job string) ([]Applicant, error) {
	j, err := d.job1(job)
	if err != nil {
		return nil, err
	}
	if !d.fills(j) {
		return nil, errNotFilling
	}
	l, err := list(d, scanApplicant, `SELECT `+applicantCols+` FROM applicants WHERE job = ? ORDER BY came`, j.ID)
	for i := range l {
		l[i].Words = ""
		for k := range l[i].Files {
			l[i].Files[k].Text = ""
		}
		l[i].Fair = d.fair(l[i])
		if l[i].Lost, err = d.lost(l[i].ID); err != nil {
			return nil, err
		}
	}
	return l, cmp.Or(err, d.meets(l))
}

// Found are applications somebody looked for, and what to say when there is none.
type Found struct {
	Applicants []Applicant `json:"applicants"`
	Mails      []Post      `json:"mails,omitempty" jsonschema:"mails of the last weeks from somebody of that name that were taken for no application"`
	Says       Text        `json:"says,omitzero" jsonschema:"where it was looked and what stands where"`
	Reply      string      `json:"reply,omitempty" jsonschema:"a text for somebody who asks what is stored about them when nothing is: for the person to copy once they have looked outside the app too, nothing sends it"`
}

// FindApplicants looks in every job the asker chooses for, closed ones too: by the beginning of a name or by an
// address, and if that is nobody's by the words of the letters and files. A text that says nothing is stored comes only
// for a full name or an address, and only if there is no file of somebody who works or worked here either.
func (d *Do) FindApplicants(who string, erase bool) (out Found, err error) {
	jobs, err := list(d, scanJob, `SELECT `+jobCols+` FROM jobs ORDER BY rowid`)
	if err != nil {
		return out, err
	}
	who = strings.TrimSpace(who)
	out.Applicants = []Applicant{}
	words, may := strings.Fields(fold(who)), d.By.HR
	mail := strings.Contains(who, "@") && !strings.ContainsAny(who, " \t")
	is := func(name, addr string) bool {
		if len(who) > 2 && strings.Contains(strings.ToLower(addr), strings.ToLower(who)) {
			return true
		}
		have := strings.Fields(fold(name))
		return !slices.ContainsFunc(words, func(w string) bool {
			return !slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, w) })
		})
	}
	inside, where, closed := []Applicant{}, []Text{}, 0
	for _, j := range jobs {
		if !d.fills(j) {
			continue
		}
		may = true
		l, err := d.Applicants(j.ID)
		if err != nil {
			return out, err
		}
		whole, err := list(d, scanApplicant, `SELECT `+applicantCols+` FROM applicants WHERE job = ? ORDER BY came`, j.ID)
		if err != nil {
			return out, err
		}
		for i, a := range l {
			a.JobTitle = j.Title
			if is(a.Name, a.Mail) {
				out.Applicants = append(out.Applicants, a)
				continue
			}
			texts := []Attached{{Text: whole[i].Words}}
			for _, f := range append(texts, whole[i].Files...) {
				if f.Closed != "" {
					closed++
				}
				if q := around(f.Text, words); q != "" {
					at := Text{"im Anschreiben", "in the letter"}
					if f.Name != "" {
						at = Text{"in „" + f.Name + "“", "in “" + f.Name + "”"}
					}
					inside, where = append(inside, a), append(where, Text{a.Name + ", " + at.DE + ": „" + q + "“", a.Name + ", " + at.EN + ": “" + q + "”"})
					break
				}
			}
		}
	}
	if !may {
		return out, errNotFilling
	}
	if len(out.Applicants) > 0 || who == "" {
		return out, nil
	}
	yours := Text{"", ""}
	if !d.By.HR {
		yours = Text{" Andere Stellen als deine siehst du nicht.", " You do not see other jobs than yours."}
	}
	if len(inside) > 0 {
		if out.Applicants = inside; len(where) > 8 {
			where = where[:8]
		}
		out.Says = Text{"„" + who + "“ steht in keinem Namen, aber in Unterlagen." + yours.DE, "“" + who + "” is in no name, but in what was sent." + yours.EN}
		for _, w := range where {
			out.Says = Text{out.Says.DE + "\n" + w.DE, out.Says.EN + "\n" + w.EN}
		}
		return out, nil
	}
	if d.By.HR {
		if out.Mails, err = list(d, scanPost, `SELECT `+postCols+` FROM x_post WHERE kind = 'other' ORDER BY at DESC`); err != nil {
			return out, err
		}
		if out.Mails = slices.DeleteFunc(out.Mails, func(p Post) bool { return !is(p.Name, p.Mail) }); len(out.Mails) > 0 {
			out.Says = Text{"Eine Bewerbung von „" + who + "“ finde ich nicht, aber eine Mail, die ich für keine Bewerbung gehalten habe.", "I find no application by “" + who + "”, but a mail that I took for none."}
			return out, nil
		}
	}
	out.Says = Text{"„" + who + "“ steht in keiner Bewerbung. Nachgesehen habe ich in Namen, Adressen, Anschreiben und Dateien, auch bei geschlossenen Stellen." + yours.DE,
		"“" + who + "” is in no application. I looked at names, addresses, letters and files, closed jobs too." + yours.EN}
	if closed > 0 {
		n := Text{itoa(closed) + " Dateien konnte ich nicht lesen.", "I could not read " + itoa(closed) + " files."}
		if closed == 1 {
			n = Text{"Eine Datei konnte ich nicht lesen.", "I could not read one file."}
		}
		out.Says = also(out.Says, n)
	}
	if !d.By.HR || !mail && len(words) < 2 {
		return out, nil
	}
	// The name may be that of somebody who works here or did.
	people, err := list(d, scanPerson, `SELECT `+personCols+` FROM people ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return out, err
	}
	for _, p := range people {
		if is(p.Name, p.Mail+" "+p.OwnMail) {
			out.Says = also(out.Says, Text{"Aber es gibt eine Akte: " + p.Name + ". Was darin steht, gibst du dort heraus.", "But there is a file: " + p.Name + ". You hand out from there what it says."})
			return out, nil
		}
	}
	// Two more places know people without a file: an accident of somebody from outside, and a lead's wish to hire.
	type named struct{ name, mail, where string }
	others, err := list(d, func(r scanner) (x named, err error) { return x, r.Scan(&x.name, &x.mail, &x.where) },
		`SELECT outsider, '', 'accident' FROM accidents WHERE outsider <> '' UNION ALL SELECT json_extract(input, '$.name'), coalesce(json_extract(input, '$.ownMail'), ''), 'wish' FROM proposal WHERE kind = ?`, WantedHire)
	if err != nil {
		return out, err
	}
	for _, x := range others {
		if !is(x.name, x.mail) {
			continue
		}
		if x.where == "accident" {
			out.Says = also(out.Says, Text{"Aber es gibt einen Eintrag über einen Unfall: " + x.name + ". Auch der gehört in die Antwort.", "But there is a record of an accident: " + x.name + ". It belongs in the answer too."})
		} else {
			out.Says = also(out.Says, Text{"Aber eine Leitung wollte " + x.name + " einstellen. Auch was dort steht, gehört in die Antwort.", "But a lead wanted to hire " + x.name + ". What it says there belongs in the answer too."})
		}
		return out, nil
	}
	// Whoever asks gets an answer within a month, also that there is nothing (GDPR 12 (3), 15 (1)).
	out.Says = also(out.Says, Text{"Eine Akte gibt es auch nicht. Nach einer Absage lösche ich Bewerbungen nach acht Monaten, mit Einwilligung nach 24. Wer fragt, was ihr speichert, oder es löschen lässt, braucht trotzdem innerhalb eines Monats eine Antwort. Ein Text dafür liegt bereit. Er sagt, dass ihr auch in euren Mails, Ordnern und Lieferscheinen nachgesehen habt. Die kenne ich nicht, also schau dort zuerst nach.",
		"There is no file either. After a no I delete applications after eight months, with their consent after 24. Whoever asks what you store, or to have it deleted, still needs an answer within a month. A text for it is ready. It says that you looked in your mails, folders and delivery notes too. I do not know those, so look there first."})
	s, err := d.Settings()
	bye := strings.Trim(d.By.Name+"\n"+s.Company, "\n")
	reply := Text{"Hallo,\n\ndanke für deine Nachricht. Wir haben in unserem Personalprogramm und in unseren Mails und Unterlagen nachgesehen: Über dich ist bei uns nichts gespeichert.",
		"Hello,\n\nthank you for writing. We have looked in our HR program and in our mails and records: nothing about you is stored with us."}
	if erase {
		reply = also(reply, Text{"Es gibt also nichts zu löschen.", "So there is nothing to delete."})
	}
	out.Reply = Text{reply.DE + "\n\nViele Grüße\n" + bye, reply.EN + "\n\nKind regards\n" + bye}.In(d.Lang())
	return out, err
}

// around is where a text has all of these words, each as the beginning of one of its own, with a few words on both
// sides of the first. Shorter than three letters they stand everywhere.
func around(text string, words []string) string {
	have := strings.Fields(text)
	at := -1
	for i, w := range words {
		n := slices.IndexFunc(have, func(h string) bool { return strings.HasPrefix(strings.ReplaceAll(fold(h), " ", ""), w) })
		if n < 0 || len(w) < 3 {
			return ""
		}
		if i == 0 {
			at = n
		}
	}
	if at < 0 {
		return ""
	}
	from, to := max(0, at-6), min(len(have), at+7)
	q := strings.Join(have[from:to], " ")
	if from > 0 {
		q = "… " + q
	}
	if to < len(have) {
		q += " …"
	}
	return q
}

func (d *Do) fair(a Applicant) *FairNotice {
	if a.Stage == "hired" || a.Stage == "no" {
		return nil
	}
	at, err := civil.Parse(a.Moved[:min(10, len(a.Moved))])
	if err != nil {
		return nil
	}
	if n := d.today().Sub(at); n >= 7 {
		return &FairNotice{Days: n}
	}
	return nil
}

// Applicant opens one application.
func (d *Do) Applicant(id string) (Applicant, error) {
	a, ok, err := one(d, scanApplicant, `SELECT `+applicantCols+` FROM applicants WHERE id = ?`, id)
	if err != nil {
		return a, err
	}
	if !ok {
		return a, notFound("Diese Bewerbung", "This application")
	}
	j, err := d.job1(a.Job)
	if err != nil {
		return a, err
	}
	if !d.fills(j) {
		return Applicant{}, errNotFilling
	}
	a.Fair = d.fair(a)
	if a.Lost, err = d.lost(a.ID); err != nil {
		return a, err
	}
	a.Said, err = list(d, func(r scanner) (m Remark, err error) {
		return m, r.Scan(&m.ID, &m.By, &m.At, &m.Mail, &m.Words, &m.Unsure)
	}, `SELECT id, by, at, mail, words, unsure FROM remarks WHERE applicant = ? ORDER BY at`, id)
	if err != nil {
		return a, err
	}
	l := []Applicant{a}
	err = d.meets(l)
	return l[0], err
}

// Application is what someone sends in, from the page or by hand.
type Application struct {
	Job   string     `json:"job"`
	Name  string     `json:"name"`
	Mail  string     `json:"mail,omitempty"`
	Phone string     `json:"phone,omitempty"`
	Words string     `json:"words,omitempty" jsonschema:"what they wrote, word for word"`
	Keep  bool       `json:"keep,omitempty" jsonschema:"they agreed to be kept for later jobs"`
	Files []Attached `json:"files,omitempty"`
	// Address, Letter and Came are set for one that came by mail.
	Address string `json:"-"`
	Letter  string `json:"-"`
	Came    string `json:"-"`
	Source  string `json:"-"`
	// Unsure is set when the mail server could not confirm the sender.
	Unsure string `json:"-"`
}

// Apply takes an application in. page says it came from outside, where nobody
// is signed in; then the job has to be open.
func (d *Do) Apply(x Application, page bool) (Applicant, error) {
	j, err := d.job1(x.Job)
	if err != nil {
		return Applicant{}, err
	}
	if page && j.State != "open" && x.Address == "" {
		return Applicant{}, fault(409, "closed", Text{"Diese Stelle ist nicht mehr offen.", "This job is no longer open."}, Text{"Sie wurde besetzt oder zurückgezogen.", "It was filled or taken back."}, Text{"Schau, ob eine andere passt.", "See whether another one fits."}, "")
	}
	if !page && !d.fills(j) {
		return Applicant{}, errNotFilling
	}
	x.Name, x.Mail = strings.TrimSpace(x.Name), strings.TrimSpace(x.Mail)
	if x.Name == "" || page && x.Address == "" && !strings.Contains(x.Mail, "@") {
		return Applicant{}, bad("who", Text{"Wie erreichen wir dich?", "How do we reach you?"}, Text{"Ohne Namen und Mailadresse können wir nicht antworten.", "Without a name and a mail address we cannot answer."}, Text{"Trag beides ein, mehr muss es nicht sein.", "Enter both, it need not be more."})
	}
	if _, err := mail.ParseAddress(x.Mail); page && x.Address == "" && err != nil {
		return Applicant{}, bad("no-address", Text{"Diese Mailadresse stimmt nicht.", "This mail address is not right."}, Text{"Es fehlt etwas, zum Beispiel das @ oder das Ende.", "Something is missing, such as the @ or its end."}, Text{"Sieh sie noch einmal durch.", "Look it over once more."})
	}
	// The same person for the same job again adds to what they sent.
	a, ok, err := one(d, scanApplicant, `SELECT `+applicantCols+` FROM applicants WHERE job = ? AND mail <> '' AND mail = ? COLLATE NOCASE AND stage <> 'no'`, j.ID, x.Mail)
	if err != nil {
		return a, err
	}
	if ok && page {
		// Anyone can type an address into the form. So what comes again stands
		// beside the application as what it is, and never changes what they
		// agreed to.
		how := x.Unsure
		if x.Address == "" {
			how = "form"
		}
		return d.wrote(a, x.Words, cmp.Or(x.Address, a.Address), cmp.Or(x.Letter, a.Letter), x.Files, how)
	}
	a = Applicant{ID: newID("b"), Job: j.ID, Name: x.Name, Mail: x.Mail, Phone: strings.TrimSpace(x.Phone), Words: strings.TrimSpace(x.Words), Files: x.Files, Keep: x.Keep, Read: []NeedMet{}, Stage: "new", Came: d.stamp(), Moved: d.stamp(), Source: "page", Unsure: x.Unsure}
	if !page {
		a.Source = d.By.ID
	}
	if x.Address != "" {
		a.Address, a.Letter, a.Came, a.Moved, a.Source = x.Address, x.Letter, x.Came, x.Came, cmp.Or(x.Source, "mail")
	}
	if a.Files == nil {
		a.Files = []Attached{}
	}
	return a, d.saveApplicant(a)
}

func plain(s string) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " "))
}

// KeepReading stores what an application says to each need of the job. Every
// quote has to stand in the application word for word: what does not is
// dropped, so nothing made up stays.
func (d *Do) KeepReading(id string, read []NeedMet) (Applicant, error) {
	a, err := d.Applicant(id)
	if err != nil {
		return a, err
	}
	j, err := d.job1(a.Job)
	if err != nil {
		return a, err
	}
	sources := []Attached{{Name: "letter", Text: a.Words}}
	sources = append(sources, a.Files...)
	a.Read, a.Unread = make([]NeedMet, len(j.Needs)), ""
	for i, need := range j.Needs {
		a.Read[i].Need = need
		for _, r := range read {
			if q := plain(r.Quote); r.Need == need && len(q) >= 3 {
				for _, s := range sources {
					if strings.Contains(" "+plain(s.Text)+" ", " "+q+" ") {
						a.Read[i].Quote, a.Read[i].From, a.Read[i].Other = strings.TrimSpace(r.Quote), s.Name, r.Other
						break
					}
				}
			}
		}
	}
	return a, d.saveApplicant(a)
}

// KeepUnread notes why nothing could be read out of an application. One that
// was read meanwhile stays read.
func (d *Do) KeepUnread(id, why string) error {
	return d.exec(`UPDATE applicants SET unread = ? WHERE id = ? AND read = '' AND unread <> ?`, why, id, why)
}

// Unread are the applications someone still decides on that nothing was read
// out of, though their job says what it needs. One without words stays with
// the people; one the model refused counts only with refused.
func (d *Do) Unread(refused bool) ([]string, error) {
	return list(d, text, `SELECT a.id FROM applicants a JOIN jobs j ON j.id = a.job
		WHERE a.read = '' AND a.stage NOT IN ('hired', 'no') AND j.needs <> '[]' AND a.unread <> 'no-words' AND (? OR a.unread <> 'refused') ORDER BY a.came`, refused)
}

// Move brings an application to another stage. Only a person does that: an
// agent may propose it, and nobody is turned down by a rule.
type Move struct {
	ID    string `json:"id"`
	Stage string `json:"stage" jsonschema:"new, talk, offer or no; the one they are in to say that an answer of theirs was read"`
	Job   string `json:"job,omitempty" jsonschema:"another job they fit better, by its id: what they sent is read again for it"`
	Why   string `json:"why,omitempty" jsonschema:"for the file, never shown to the applicant"`
}

func (d *Do) MoveApplicant(m Move) (Applicant, error) {
	a, err := d.Applicant(m.ID)
	if err != nil {
		return a, err
	}
	if !slices.Contains(Stages, m.Stage) || m.Stage == "hired" {
		return a, bad("stage", Text{"Wohin soll die Bewerbung?", "Where should the application go?"}, Text{"Möglich sind neu, Gespräch, Angebot und Absage. Eingestellt wird mit den Vertragsdaten.", "It can be new, talk, offer or no. Hiring needs the terms."}, Text{"Wähle eine Stufe.", "Pick a stage."})
	}
	if a.Stage == "hired" {
		return a, fault(409, "hired", Text{a.Name + " ist schon eingestellt.", a.Name + " is hired already."}, Text{"Alles Weitere steht in der Personalakte.", "The rest is in their file."}, Text{"Öffne die Akte.", "Open the file."}, "getPerson")
	}
	a.Stage, a.Moved, a.By, a.Wrote = m.Stage, d.stamp(), d.By.ID, ""
	if m.Job != "" && m.Job != a.Job {
		j, err := d.job1(m.Job)
		if err != nil {
			return a, err
		}
		if !d.fills(j) {
			return a, errNotFilling
		}
		a.Job, a.Read, a.Unread = j.ID, []NeedMet{}, ""
	}
	if x := a.Meet; x != nil && x.State == "set" && !x.Over && (m.Stage == "no" || m.Stage == "new") {
		next, op := Text{"Sag ihn zuerst ab, dann weiß " + first(a.Name) + " Bescheid.", "Call it off first, so " + first(a.Name) + " knows."}, "cancelInterview"
		if m.Stage == "no" && a.Mail != "" { // one mail says both
			next, op = Text{"Schreib " + first(a.Name) + " die Absage, dann fällt der Termin in einem Zug mit weg.", "Write " + first(a.Name) + " the no, then the date goes with it in one step."}, "mailApplicant"
		}
		return a, fault(409, "meet-set", Text{first(a.Name) + " kommt noch zum Gespräch: " + d.when(x.At).DE + ".", first(a.Name) + " still comes for the interview: " + d.when(x.At).EN + "."}, Text{"Den Termin haben beide im Kalender.", "Both have the date in their calendar."}, next, op)
	}
	if m.Stage != "talk" { // decided one way or the other: no date is waited for
		if err := d.endMeet(&a); err != nil {
			return a, err
		}
	}
	a.GoneOn = civil.Date{}
	if m.Stage == "no" {
		if a.GoneOn = law.ApplicationTo(d.today()); a.Keep {
			a.GoneOn = d.today().AddMonths(24)
		}
	}
	if err := d.reached(a.ID); err != nil {
		return a, err
	}
	if err := d.saveApplicant(a); err != nil {
		return a, err
	}
	if m.Why != "" {
		if _, err := d.Remark(a.ID, m.Why, false); err != nil {
			return a, err
		}
	}
	return d.Applicant(a.ID)
}

// Remark adds a note to an application, or a mail that went out.
func (d *Do) Remark(id, words string, mail bool) (Remark, error) {
	if _, err := d.Applicant(id); err != nil {
		return Remark{}, err
	}
	m := Remark{ID: newID("r"), By: d.By.ID, At: d.stamp(), Mail: mail, Words: strings.TrimSpace(words)}
	if m.Words == "" {
		return m, bad("empty", Text{"Da steht noch nichts.", "There is nothing in it yet."}, Text{"Eine leere Notiz hilft niemandem.", "An empty note helps nobody."}, Text{"Schreib einen Satz.", "Write a sentence."})
	}
	if err := d.reached(id); err != nil {
		return m, err
	}
	if mail { // whoever writes to them has read what they wrote
		if err := d.Read(id); err != nil {
			return m, err
		}
	}
	return m, d.exec(`INSERT INTO remarks (id, applicant, by, at, mail, words) VALUES (?, ?, ?, ?, ?, ?)`, m.ID, id, m.By, m.At, m.Mail, m.Words)
}

// HireApplicant turns an applicant into a colleague: what they sent goes into
// their file, and the plan for the first day begins.
func (d *Do) HireApplicant(id string, h Hire) (File, error) {
	if !d.By.HR {
		return File{}, errNotYours
	}
	a, err := d.Applicant(id)
	if err != nil {
		return File{}, err
	}
	if a.Stage == "hired" {
		return d.File(a.Person)
	}
	j, err := d.job1(a.Job)
	if err != nil {
		return File{}, err
	}
	fill := func(dst *string, v string) {
		if *dst == "" {
			*dst = v
		}
	}
	fill(&h.Name, a.Name)
	fill(&h.OwnMail, a.Mail)
	fill(&h.Phone, a.Phone)
	fill(&h.Title, strings.TrimSpace(strings.Split(j.Title, "(")[0]))
	fill(&h.Team, j.Team)
	fill(&h.Lead, j.Lead)
	f, err := d.Hire(h)
	if err != nil {
		return f, err
	}
	says := f.Says
	if err := d.endMeet(&a); err != nil {
		return f, err
	}
	a.Stage, a.Moved, a.By, a.Person, a.GoneOn = "hired", d.stamp(), d.By.ID, f.Person.ID, law.ApplicationTo(d.today())
	if err := d.saveApplicant(a); err != nil {
		return f, err
	}
	for _, x := range a.Files {
		if _, err := d.KeepPaper(Paper{Person: f.Person.ID, Kind: "other", Title: x.Name, File: x.ID, Seen: true}); err != nil {
			return f, err
		}
	}
	f, err = d.File(f.Person.ID)
	f.Says = says
	return f, err
}

// PublicJob is what anyone may read.
type PublicJob struct {
	Slug   string   `json:"slug"`
	Title  string   `json:"title"`
	Words  string   `json:"words"`
	Needs  []string `json:"needs"`
	Place  string   `json:"place"`
	Hours  string   `json:"hours"`
	Pay    string   `json:"pay"`
	Opened string   `json:"opened"`
	PayRange
	Until      civil.Date `json:"until,omitzero"`
	Start      civil.Date `json:"start,omitzero"`
	Begins     Text       `json:"begins,omitzero"`
	Seats      int        `json:"seats,omitempty"`
	Employment []string   `json:"employment"`
	Street     string     `json:"street"`
	Postcode   string     `json:"postcode"` // empty: the address is not complete
	Town       string     `json:"town"`
}

// PublicJobs are the open jobs for people outside.
func (d *Do) PublicJobs() ([]PublicJob, error) {
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	return list(d, func(r scanner) (PublicJob, error) {
		j, err := scanJob(r)
		j = j.at(s)
		j.said(s.Lang)
		p := PublicJob{Slug: j.Slug, Title: j.Title, Words: j.Words, Needs: j.Needs, Place: j.Place, Hours: j.Hours, Pay: j.Pay, Opened: j.Opened, PayRange: j.PayRange, Until: j.Until, Start: j.Start, Begins: j.begins(d.today()), Seats: j.Seats, Employment: j.Employment()}
		p.Street, p.Postcode, p.Town, _ = j.Address()
		return p, err
	}, `SELECT `+jobCols+` FROM jobs WHERE state = 'open' AND (until = '' OR until >= ?) ORDER BY opened DESC`, d.today())
}
