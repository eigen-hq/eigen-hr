package ops

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/dayplan"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/cell"
	"github.com/eigen-hq/eigen-kit/desk"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/files"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// mailOut is a mail that waits to go. Kept is written before it goes, so
// nothing is sent for a change that did not happen.
type mailOut struct {
	To, Name, Subject, Text string
	Files                   []mail.Attachment
	Data                    [][]byte // of the files, which do not travel in the JSON
	// From is a mailbox of the company to send from, As the name with it; empty: the app's own address.
	From, As string
	// ID and InReplyTo join the mail to its conversation, ReplyTo is who hears the answer.
	ID, InReplyTo string
	ReplyTo       mail.Who
	Calendar      []byte
}

// post lines a mail up; it goes once the change around it is kept.
func (h *HR) post(d *hr.Do, key string, m mailOut) error {
	if m.To == "" {
		return nil
	}
	if box, _ := d.Ctx.Value(trayKey{}).(*tray); box != nil {
		box.mails = append(box.mails, m)
	}
	for _, f := range m.Files {
		m.Data = append(m.Data, f.Data)
	}
	// One that did not get out before is out of date with this one.
	if _, err := d.DB.ExecContext(d.Ctx, `DELETE FROM kit_job WHERE kind = 'mail' AND key = ? AND state = 'failed'`, key); err != nil {
		return err
	}
	return h.k.Jobs.Add(d.Ctx, "mail", key, m, time.Time{})
}

// canMail refuses a step whose whole point is a mail where none can go out.
func (h *HR) canMail(ctx context.Context) error {
	if h.k.Demo || h.k.Cell.Post != nil {
		return nil
	}
	return h.k.Cell.Mail(ctx, mail.Out{})
}

// letter writes to someone who works here, in the company's language.
func (h *HR) letter(d *hr.Do, key, lang string, l hr.Letter) error {
	to := l.To.Reach()
	if l.Between {
		key = "between-" + key
	}
	if l.To.Sub == "" && l.To.ID != "" && l.Page != "" { // no account: their own link opens what is theirs
		l.Page = "/hello/" + h.key(l.To)
	}
	text := l.Body.In(lang)
	if l.Page != "" {
		text += "\n\n" + l.Button.In(lang) + ":\n" + h.url(l.Page)
	}
	m := mailOut{To: to, Name: l.To.Name, Subject: l.Subject.In(lang), Text: text}
	if to := l.Answer.Reach(); to != "" {
		m.As, m.ReplyTo = h.k.Company(d.Ctx), mail.Who{Name: l.Answer.Name, Address: to}
	}
	if l.Calendar != nil {
		m.enclose(l.Calendar)
	}
	return h.post(d, key, m)
}

func (h *HR) url(page string) string {
	if strings.HasPrefix(page, "http") {
		return page
	}
	return strings.TrimSuffix(h.k.Config.URL, "/") + page
}

func (h *HR) work() {
	k := h.k
	jobs.Handle(k.Jobs, "mail", 1, 8, func(ctx context.Context, m mailOut) error {
		for i := range m.Files {
			m.Files[i].Data = m.Data[i]
		}
		if k.Cell.Post == nil {
			k.Log.Info("there is no mail here, so one stays unsent") // not what it is about: more people read a log than a mail
			return nil
		}
		return h.send(ctx, m)
	})
	jobs.Handle(k.Jobs, "forget-files", 1, 5, func(ctx context.Context, l []int64) error {
		for _, id := range l {
			if err := k.Files.Forget(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
	jobs.Handle(k.Jobs, "read-application", 1, 3, func(ctx context.Context, in byID) error { return h.read(ctx, in.ID) })
	jobs.Handle(k.Jobs, "draft-answer", 1, 3, func(ctx context.Context, in byID) error { return h.draft(ctx, in.ID) })
	k.Desk.Decided = func(ctx context.Context, p desk.Proposal) error {
		if p.Kind == hr.WantedHire {
			return h.wantedDecided(ctx, p)
		}
		id, ok := strings.CutPrefix(p.Ref, "applicant/")
		if !ok || p.Kind != answerCard || p.State != "no" {
			return nil
		}
		_, err := Work(ctx, h, func(d *hr.Do) (none, error) { return none{}, d.Read(id) })
		return err
	}
	k.Jobs.Every("people", time.Minute, h.sync)
	k.Jobs.Every("mailboxes", 2*time.Minute, h.collect)
	k.Jobs.Every("unread", time.Hour, h.catchUp())
	k.Jobs.Daily("round", 7, -1, h.round)
	k.Jobs.Daily("forget", 3, -1, func(ctx context.Context) error {
		g, err := Work(ctx, h, func(d *hr.Do) (hr.Gone, error) {
			if err := d.OldPosts(); err != nil {
				return hr.Gone{}, err
			}
			if err := d.ForgetAsks(); err != nil {
				return hr.Gone{}, err
			}
			if err := h.forgetLists(d, true); err != nil {
				return hr.Gone{}, err
			}
			return d.Due()
		})
		if err != nil {
			return err
		}
		return h.drop(ctx, g)
	})
	h.accounts()
}

// send hands a mail over. One with a mailbox of the company as its sender
// also lies in that mailbox's sent folder, where the others see it.
func (h *HR) send(ctx context.Context, m mailOut) error {
	out := mail.Out{ID: m.ID, To: []mail.Who{{Name: m.Name, Address: m.To}}, Subject: m.Subject, Text: m.Text, InReplyTo: m.InReplyTo, Files: m.Files, Calendar: m.Calendar, Auto: m.As == ""}
	if m.ReplyTo.Address != "" {
		out.ReplyTo = []mail.Who{m.ReplyTo}
	}
	if m.From == "" {
		if m.As == "" {
			return h.k.Cell.Mail(ctx, out)
		}
		own := *h.k.Cell.Post
		own.Name = m.As
		_, err := own.Send(ctx, out)
		return err
	}
	box, err := h.k.Cell.SharedBox(m.From, cmp.Or(m.As, h.k.Company(ctx)))
	if err != nil {
		return err
	}
	raw, err := box.Send(ctx, out)
	if err != nil {
		return err
	}
	if err := box.File(ctx, raw, out.ID); err != nil {
		h.k.Log.Info("a sent mail lies in no sent folder", "mailbox", m.From, "error", err)
	}
	return nil
}

// sync takes over who the cell lets into the app, and who no longer.
func (h *HR) sync(ctx context.Context) error {
	ps, err := h.k.Auth.People(ctx)
	if err != nil || len(ps) == 0 {
		return err
	}
	known, err := Look(ctx, h, func(d *hr.Do) (map[string]hr.Account, error) { return d.Accounts() })
	if err != nil {
		return err
	}
	var news []hr.Account
	for _, p := range ps {
		a := hr.Account{Sub: p.Sub, Username: p.Username, Name: p.Name, Mail: p.Email, Active: true}
		was, ok := known[p.Sub]
		delete(known, p.Sub)
		if a.Username == "" {
			a.Username = was.Username
		}
		if !ok || was != a && (was.Mail != a.Mail || was.Username != a.Username || !was.Active) {
			news = append(news, a)
		}
	}
	if len(news) == 0 && len(known) == 0 {
		return nil
	}
	_, err = Work(ctx, h, func(d *hr.Do) (struct{}, error) {
		for _, a := range news {
			if _, err := d.KeepAccount(a); err != nil {
				return struct{}{}, err
			}
		}
		for sub := range known {
			if err := d.DropAccount(sub); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

// meet makes sure who asks has an entry, also in the minute their account is
// new.
func (h *HR) meet(ctx context.Context) error {
	p := who.From(ctx)
	if p.Sub == "" {
		return nil
	}
	if _, ok := h.met.Load(p.Sub); ok {
		return nil
	}
	err := Quiet(ctx, h, func(d *hr.Do) error {
		_, err := d.KeepAccount(hr.Account{Sub: p.Sub, Username: p.Username, Name: p.Name, Mail: p.Email, Active: true})
		return err
	})
	if err == nil {
		h.met.Store(p.Sub, true)
	}
	return err
}

// Quiet works outside the act under way, as the app itself.
func Quiet(ctx context.Context, h *HR, f func(d *hr.Do) error) error {
	ctx = who.With(store.Begin(ctx, nil), who.App(who.Rule, h.k.Lang()))
	_, err := Work(ctx, h, func(d *hr.Do) (struct{}, error) { return struct{}{}, f(d) })
	return err
}

func (h *HR) round(ctx context.Context) error {
	_, err := Work(ctx, h, func(d *hr.Do) (struct{}, error) {
		s, err := d.Settings()
		if err != nil {
			return struct{}{}, err
		}
		l, err := d.Round()
		for i, x := range l {
			if err == nil {
				err = h.letter(d, fmt.Sprintf("round-%s-%d", d.Now.Format("20060102150405"), i), s.Lang, x)
			}
		}
		return struct{}{}, err
	})
	return err
}

// drop deletes for good, from the tables, the log and the disk.
func (h *HR) drop(ctx context.Context, g hr.Gone) error {
	// A mail that never got out holds all it says, the payroll's whole month too.
	if _, _, err := h.k.DB.Exec(ctx, `DELETE FROM kit_job WHERE kind='mail' AND state='failed' AND at < ?`, store.Time(h.Clock().AddDate(0, 0, -30))); err != nil {
		return err
	}
	if g.Empty() {
		return nil
	}
	if _, err := h.k.DB.Erase(ctx, store.Gone{Rows: g.Rows, Refs: g.Refs, Words: g.Words}); err != nil {
		return err
	}
	for _, a := range g.Mails {
		if _, _, err := h.k.DB.Exec(ctx, `DELETE FROM kit_job WHERE kind='mail' AND state<>'running' AND payload ->> 'To' = ? COLLATE NOCASE`, a); err != nil {
			return err
		}
	}
	if err := h.k.DB.Silence(ctx, g.Quiet); err != nil {
		return err
	}
	slices.Sort(g.Files)
	for _, f := range slices.Compact(g.Files) {
		if id, err := strconv.ParseInt(f, 10, 64); err == nil {
			if err := h.k.Files.Forget(ctx, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// events is what the person's calendar held on those days; nothing yet, the
// proposals come from their habits.
func (h *HR) events(*hr.Do, string) map[civil.Date][]dayplan.Event { return nil }

// tellAll writes to each of them but the asker, who knows it already.
func (h *HR) tellAll(d *hr.Do, key string, who []hr.Person, write func(hr.Person) hr.Letter) error {
	for i, x := range who {
		if x.ID == d.By.ID {
			continue
		}
		if i > 0 {
			key += "-" + strconv.Itoa(i)
		}
		l := write(x)
		l.To = x
		if err := h.letter(d, key, d.Lang(), l); err != nil {
			return err
		}
	}
	return nil
}

func (h *HR) tellAsked(d *hr.Do, a hr.Absence) error {
	if a.State != "asked" {
		return nil
	}
	p, who, err := d.WhoAnswers(a.Person)
	if err != nil {
		return err
	}
	at := d.Stretch(a.First, a.Last)
	return h.tellAll(d, "asked-"+a.ID, who, func(lead hr.Person) hr.Letter {
		return hr.Letter{Page: "/", Button: hr.Text{DE: "Ansehen und antworten", EN: "Look and answer"},
			Subject: hr.Text{DE: hr.First(p.Name) + " möchte " + at.DE + " frei", EN: hr.First(p.Name) + " would like time off " + at.EN},
			Body: hr.Text{DE: "Hallo " + hr.First(lead.Name) + ",\n\n" + p.Name + " möchte " + at.DE + " frei. Es gibt etwas abzuwägen, deshalb entscheidest du. Was dagegen spricht und was ich empfehle, steht dabei.",
				EN: "Hello " + hr.First(lead.Name) + ",\n\n" + p.Name + " would like time off " + at.EN + ". There is something to weigh, so you decide. What speaks against it and what I recommend is next to it."}}
	})
}

func (h *HR) tellDecision(d *hr.Do, a hr.Absence) error {
	p, _, err := d.Lead(a.Person)
	if err != nil || p.ID == d.By.ID {
		return err
	}
	s, err := d.Settings()
	if err != nil {
		return err
	}
	at := d.Stretch(a.First, a.Last)
	l := hr.Letter{To: p, Page: "/leave", Button: hr.Text{DE: "Mein Urlaub", EN: "My leave"},
		Subject: hr.Text{DE: "Ja, du hast " + at.DE + " frei", EN: "Yes, you are off " + at.EN},
		Body:    hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\n" + d.By.Name + " hat zugesagt: Du hast " + at.DE + " frei. Es steht schon im Kalender.", EN: "Hello " + hr.First(p.Name) + ",\n\n" + d.By.Name + " said yes: you are off " + at.EN + ". It is in the calendar already."}}
	if a.State == "no" {
		l.Subject = hr.Text{DE: "Zu deinem Wunsch " + at.DE, EN: "About your wish " + at.EN}
		l.Button = hr.Text{DE: "Andere Tage ansehen", EN: "Look at other days"}
		l.Body = hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\n" + at.DE + " geht es leider nicht. " + d.By.Name + " schreibt:", EN: "Hello " + hr.First(p.Name) + ",\n\ntime off " + at.EN + " does not work, sadly. " + d.By.Name + " writes:"}
	}
	if a.Answer != "" {
		l.Body.DE += "\n\n" + a.Answer
		l.Body.EN += "\n\n" + a.Answer
	}
	return h.letter(d, "decided-"+a.ID, s.Lang, l)
}

func (h *HR) tellSick(d *hr.Do, x hr.SickState) error {
	p, who, err := d.WhoAnswers(x.Person)
	if err != nil {
		return err
	}
	de, en := "Wie lange, ist noch offen.", "How long is open."
	if !x.Last.IsZero() {
		at := d.Stretch(x.First, x.Last)
		de, en = "Eingetragen ist "+hr.NoStop(at.DE)+".", "Entered is "+at.EN+"."
	} else if len(x.Shifts) > 0 {
		at := hr.OnDays(x.Shifts)
		de, en = "Wie lange, ist noch offen, und im Plan steht "+hr.First(p.Name)+" noch "+hr.NoStop(at.DE)+". Sobald der letzte Tag eingetragen ist, werden die Schichten frei.", "How long is open, and "+hr.First(p.Name)+" is still in the plan "+at.EN+". Once the last day is entered, the shifts open."
	}
	return h.tellAll(d, "sick-"+x.ID, who, func(lead hr.Person) hr.Letter {
		return hr.Letter{Page: "/team", Button: hr.Text{DE: "Wer ist da", EN: "Who is here"},
			Subject: hr.Text{DE: p.Name + " ist krank", EN: p.Name + " is sick"},
			Body: hr.Text{DE: "Hallo " + hr.First(lead.Name) + ",\n\n" + p.Name + " hat sich krankgemeldet. " + de + " Alle anderen sehen nur, dass " + hr.First(p.Name) + " nicht da ist.",
				EN: "Hello " + hr.First(lead.Name) + ",\n\n" + p.Name + " called in sick. " + en + " Everyone else only sees that " + hr.First(p.Name) + " is away."}}
	})
}

// whoKnows says who heard of a sickness: whoever is sick wants to know that
// first. Only to them, and only what really went out.
func (h *HR) whoKnows(d *hr.Do, x hr.SickState) (*hr.Text, error) {
	_, l, err := d.WhoAnswers(x.Person)
	if err != nil || x.Person != d.By.ID {
		return nil, err
	}
	l = slices.DeleteFunc(l, func(p hr.Person) bool { return p.ID == d.By.ID })
	names := make([]string, 0, len(l))
	for _, p := range l {
		names = append(names, p.Name)
	}
	switch {
	case len(l) == 0:
		return nil, nil
	case h.canMail(d.Ctx) != nil:
		de, en := "sieht", "sees"
		if len(l) > 1 {
			de, en = "sehen", "see"
		}
		return &hr.Text{DE: hr.And(names, "und") + " " + de + " es hier in der App. Eine Mail kann ich gerade nicht schicken.", EN: hr.And(names, "and") + " " + en + " it here in the app. I cannot send a mail right now."}, nil
	case len(l) > 1:
		return &hr.Text{DE: hr.And(names, "und") + " wissen Bescheid, ich habe ihnen geschrieben.", EN: hr.And(names, "and") + " know, I wrote to them."}, nil
	}
	return &hr.Text{DE: names[0] + " weiß Bescheid, die Mail ist raus.", EN: names[0] + " knows, the mail is out."}, nil
}

func (h *HR) tellPaper(d *hr.Do, x hr.Paper) error {
	p, _, err := d.Lead(x.Person)
	if err != nil {
		return err
	}
	s, err := d.Settings()
	if err != nil {
		return err
	}
	if p.Sub == "" {
		if err := h.canMail(d.Ctx); err != nil {
			return err
		}
	}
	l := hr.Letter{To: p, Page: "/papers/" + x.ID, Button: hr.Text{DE: "Ansehen", EN: "Have a look"},
		Subject: hr.Text{DE: "Für dich: " + x.Title, EN: "For you: " + x.Title},
		Body:    hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\nda ist ein Dokument für dich: " + x.Title + ". Du kannst es hier lesen und behalten.", EN: "Hello " + hr.First(p.Name) + ",\n\nthere is a paper for you: " + x.Title + ". You can read and keep it here."}}
	switch {
	case x.Kind == "reference":
		l.Subject = hr.Text{DE: "Zum Lesen: " + x.Title, EN: "To read: " + x.Title}
		l.Body = hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\nhier ist dein Zeugnis zum Lesen. Stimmt etwas nicht, antworte einfach auf diese Mail. Das Original bekommst du auf Papier, von Hand unterschrieben.",
			EN: "Hello " + hr.First(p.Name) + ",\n\nhere is your reference to read. If something is wrong, just answer this mail. You get the original on paper, signed by hand."}
	case (x.Kind == "contract" || x.Kind == "change") && x.OnPaper:
		why := d.HandWhy(x, true)
		l.Body = hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\nhier ist dein Vertrag zum Lesen: " + x.Title + ". " + why.DE + " Lies ihn in Ruhe, unterschrieben wird bei uns.",
			EN: "Hello " + hr.First(p.Name) + ",\n\nhere is your contract to read: " + x.Title + ". " + why.EN + " Read it in peace, it is signed at our place."}
	case x.Kind == "change":
		l.Body = hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\nhier steht, was sich an deinem Vertrag ändert: " + x.Title + ". Lies es in Ruhe durch. Wenn alles passt, sagst du dort mit einem Klick Ja. Stimmt etwas nicht, antworte einfach.",
			EN: "Hello " + hr.First(p.Name) + ",\n\nhere is what changes in your contract: " + x.Title + ". Read it in peace. If all is well, say yes there with one click. If something is wrong, just answer."}
	case x.Kind == "contract":
		l.Body = hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\nwir freuen uns auf dich. Hier ist dein Vertrag: " + x.Title + ". Lies ihn in Ruhe durch. Wenn alles passt, sagst du dort mit einem Klick Ja. Stimmt etwas nicht, antworte einfach.",
			EN: "Hello " + hr.First(p.Name) + ",\n\nwe are looking forward to you. Here is your contract: " + x.Title + ". Read it in peace. If all is well, say yes there with one click. If something is wrong, just answer."}
	}
	return h.letter(d, "paper-"+x.ID, s.Lang, l)
}

// tellBack tells somebody that a paper they were sent no longer holds.
func (h *HR) tellBack(d *hr.Do, x hr.Paper) error {
	p, _, err := d.Lead(x.Person)
	if err != nil {
		return err
	}
	if p.Sub == "" {
		if err := h.canMail(d.Ctx); err != nil {
			return err
		}
	}
	return h.letter(d, "paper-back-"+x.ID, d.Lang(), hr.Letter{To: p, Page: "/papers/" + x.ID, Button: hr.Text{DE: "Ansehen", EN: "Have a look"},
		Subject: hr.Text{DE: "Zurückgezogen: " + x.Title, EN: "Taken back: " + x.Title},
		Body: hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\nwir ziehen ein Dokument zurück, das du von uns bekommen hast: " + x.Title + ". Es gilt nicht mehr, und du musst nichts tun. Entschuldige das Hin und Her. Hast du Fragen dazu, antworte einfach auf diese Mail.",
			EN: "Hello " + hr.First(p.Name) + ",\n\nwe are taking back a paper you got from us: " + x.Title + ". It no longer holds, and there is nothing for you to do. We are sorry for the back and forth. If you have questions about it, just answer this mail."}})
}

// mayUndo says at once what an undo would refuse, before anybody is asked for a yes to it: what is out for good, with
// the way that is left, and terms somebody holds a paper about.
func (h *HR) mayUndo(ctx context.Context, e store.Entry) error {
	counter := e.Counter
	if o := h.k.R.Get(e.Op); o != nil && e.UndoOf == 0 {
		counter = cmp.Or(counter, o.Counter) // it may be older than the way back
	}
	if e.Undone == 0 && (e.Lasting != "" || counter != "") {
		head, why, next := t("Das lässt sich nicht zurücknehmen.", "This cannot be taken back."), t(words.Read(e.Lasting, "de"), words.Read(e.Lasting, "en")), t("Schreib am besten selbst kurz, was sich geändert hat.", "Best write a line yourself on what has changed.")
		if o := h.k.R.Get(counter); o != nil {
			head = t("Das nimmst du auf einem anderen Weg zurück.", "You take this back another way.")
			next = t("Dafür gibt es einen eigenen Weg: "+o.Doing().De+".", "There is a way of its own: "+o.Doing().En+".")
		}
		return fault.New(409, "lasting", head.De+" | "+why.De+" | "+next.De, head.En+" | "+why.En+" | "+next.En).Then(counter)
	}
	_, err := Look(ctx, h, func(d *hr.Do) (none, error) { return none{}, d.MayTakeBack(e.ID) })
	return err
}

// mailMonth sends the month to who runs the payroll.
func (h *HR) mailMonth(d *hr.Do, s hr.Settings, m hr.Month, note string) error {
	if s.Adviser == "" {
		return nil
	}
	if err := h.canMail(d.Ctx); err != nil {
		return err
	}
	fs, lacks, err := d.PayrollFiles(m)
	if err != nil {
		return err
	}
	if len(lacks) > 0 {
		return fault.New(409, "datev-gaps", "Für die DATEV-Datei fehlen noch Angaben. | Beraternummer, Mandantennummer und Lohnarten nennt dir dein Steuerbüro. | Trag sie in den Einstellungen ein, oder schick nur die Tabelle.",
			"The DATEV file still lacks something. | Your tax adviser tells you the adviser number, the client number and the wage types. | Enter them in the settings, or send only the table.").Then("keepRules")
	}
	at := m.First.String()[:7]
	name := words1(s.Lang, "Lohn ", "Payroll ") + at + " | " + cmp.Or(s.Company, h.k.Company(d.Ctx))
	back, err := h.inletLine(d, s.Lang, m.First)
	if err != nil {
		return err
	}
	out := mailOut{To: s.Adviser, Subject: name, Text: h.payrollText(d, s, m, note, back)}
	for _, f := range fs {
		out.Files = append(out.Files, mail.Attachment{Name: f.Name, Mime: f.Type, Data: f.Data})
	}
	return h.post(d, "month-"+at, out)
}

type told struct {
	To      string   `json:"to"`
	Missing []string `json:"missing,omitempty" jsonschema:"what the payroll still lacks; the mail says so"`
}

// tellPayroll writes to the payroll office about someone who comes or goes.
func (h *HR) tellPayroll(d *hr.Do, id, note string) (told, error) {
	s, err := d.Settings()
	if err != nil {
		return told{}, err
	}
	x, err := d.PaySheet(id)
	if err != nil {
		return told{}, err
	}
	if s.Adviser == "" {
		return told{}, noAdviser()
	}
	if err := h.canMail(d.Ctx); err != nil {
		return told{}, err
	}
	subject, text := t("Anmeldung: ", "New: "), t("Guten Tag,\n\nbitte melden Sie "+x.Name+" an:\n", "Hello,\n\nplease register "+x.Name+":\n")
	switch out := x.Step == "out/payroll"; {
	case out && x.Again:
		subject, text = t("Abmeldung, neuer Stand: ", "Leaving, changed: "), t("Guten Tag,\n\nder letzte Tag von "+x.Name+" hat sich geändert. Bitte nehmen Sie diese Angaben:\n", "Hello,\n\nthe last day of "+x.Name+" has changed. Please take these details:\n")
	case out:
		subject, text = t("Abmeldung: ", "Leaving: "), t("Guten Tag,\n\n"+x.Name+" verlässt uns. Bitte melden Sie ab:\n", "Hello,\n\n"+x.Name+" is leaving us. Please sign them off:\n")
	case x.Again:
		subject, text = t("Anmeldung, neuer Stand: ", "New, changed: "), t("Guten Tag,\n\nbei "+x.Name+" hat sich seit unserer Anmeldung etwas geändert. Bitte nehmen Sie diese Angaben:\n", "Hello,\n\nsomething has changed for "+x.Name+" since we asked you to register them. Please take these details:\n")
	}
	var b strings.Builder
	b.WriteString(text.In(s.Lang) + x.Lines.In(s.Lang))
	lacks := hr.Missing(x.Lacks)
	if lacks.DE != "" {
		b.WriteString(words1(s.Lang, "\n\nEs fehlt noch: "+lacks.DE+". Das kommt nach.", "\n\nStill missing: "+lacks.EN+". It will follow."))
		mind(d, hr.Text{DE: "Es fehlt noch: " + lacks.DE + ". Die Mail sagt, dass es nachkommt.", EN: "Still missing: " + lacks.EN + ". The mail says that it will follow."})
	}
	if note != "" {
		b.WriteString("\n\n" + note)
	}
	b.WriteString(words1(s.Lang, "\n\nVielen Dank\n", "\n\nThank you\n") + d.By.Name)
	if s.Company != "" {
		b.WriteString("\n" + s.Company)
	}
	if err := h.post(d, "payroll-"+x.Step+"-"+id, mailOut{To: s.Adviser, Subject: subject.In(s.Lang) + x.Name, Text: b.String()}); err != nil {
		return told{}, err
	}
	return told{To: s.Adviser, Missing: x.Lacks}, d.StepDone(id, x.Step, "")
}

func words1(lang, de, en string) string { return t(de, en).In(lang) }

func (h *HR) payrollText(d *hr.Do, s hr.Settings, m hr.Month, note, back string) string {
	var b strings.Builder
	w := func(de, en string) { b.WriteString(words1(s.Lang, de, en)) }
	w("Guten Tag,\n\nanbei die Angaben für die Lohnabrechnung ", "Hello,\n\nattached is what the payroll needs for ")
	b.WriteString(hr.MonthOf(m.First).In(s.Lang))
	fmt.Fprintf(&b, words1(s.Lang, ", %d Beschäftigte.", ", %d people."), len(m.Rows))
	if note != "" {
		b.WriteString("\n\n" + note)
	}
	if m.Says.DE != "" {
		w("\n\nNoch nicht vollständig: ", "\n\nNot complete yet: ")
		b.WriteString(m.Says.In(s.Lang))
	}
	if len(m.News) > 0 {
		w("\n\nNeu:", "\n\nNew:")
		for _, n := range m.News {
			b.WriteString("\n- " + n.Line().In(s.Lang))
		}
	}
	if len(m.Extras) > 0 {
		w("\n\nEinmalig:", "\n\nOne-off:")
		for _, e := range m.Extras {
			b.WriteString("\n- " + d.Name(e.Person) + ": " + e.Line().In(s.Lang))
		}
	}
	b.WriteString("\n\n" + back)
	w("\n\nFragen beantworte ich gern.\n\n", "\n\nHappy to answer questions.\n\n")
	b.WriteString(d.By.Name)
	return b.String()
}

// keeping runs a change to what contracts are written from. A yes to sending a draft that was written anew was to other
// words.
func (h *HR) keeping(d *hr.Do, change func() error) error {
	anew, err := d.Keeping(change)
	for _, id := range anew {
		err = errors.Join(err, h.k.Desk.Drop(d.Ctx, ref("paper", id), ""))
	}
	return err
}

// change corrects someone's file. When their pay goes to another account from
// now on, they hear of it: whoever it was, it does not happen unnoticed.
func (h *HR) change(d *hr.Do, c hr.Change) (hr.Person, error) {
	was, err := d.PaysTo(c.ID)
	if err != nil {
		return hr.Person{}, err
	}
	var p hr.Person
	err = h.keeping(d, func() (err error) { p, err = d.ChangePerson(c); return err })
	store.Note(d.Ctx, ref("person", p.ID), p.Name)
	if err != nil || c.IBAN == nil {
		return p, err
	}
	now, err := d.PaysTo(p.ID)
	if err != nil || now == was || now == "" {
		return p, err
	}
	s, err := d.Settings()
	if err != nil {
		return p, err
	}
	by := hr.Text{DE: "Eingetragen hat es " + d.By.Name + ".", EN: d.By.Name + " entered it."}
	switch {
	case d.By.Link != "":
		by = hr.Text{DE: "Eingetragen wurde es über deinen persönlichen Link.", EN: "It was entered over your personal link."}
	case d.By.ID == p.ID:
		by = hr.Text{DE: "Eingetragen wurde es mit deinem Konto.", EN: "It was entered with your account."}
	}
	ask := hr.Text{DE: "der Personalstelle", EN: "who looks after people"}
	var hrs []hr.Person
	for _, id := range s.HR {
		if x, _, err := d.Lead(id); err == nil && x.Active && x.ID != p.ID {
			hrs = append(hrs, x)
		}
	}
	if len(hrs) > 0 {
		ask = hr.Text{DE: hrs[0].Name, EN: hrs[0].Name}
	}
	at := d.Now.Format("20060102150405")
	l := hr.Letter{To: p, Page: "/people/me", Button: hr.Text{DE: "Ansehen", EN: "Have a look"},
		Subject: hr.Text{DE: "Dein Gehalt geht auf ein anderes Konto", EN: "Your pay goes to another account"},
		Body: hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\ndein Gehalt geht ab jetzt auf das Konto, das auf " + now + " endet. " + by.DE + "\n\nWarst du das nicht, sag bitte sofort " + ask.DE + " Bescheid.",
			EN: "Hello " + hr.First(p.Name) + ",\n\nfrom now on your pay goes to the account that ends in " + now + ". " + by.EN + "\n\nIf that was not you, please tell " + ask.EN + " at once."}}
	if was == "" {
		l.Subject = hr.Text{DE: "Auf dieses Konto geht dein Gehalt", EN: "Your pay goes to this account"}
	}
	if err := h.letter(d, "account-"+p.ID+"-"+at, s.Lang, l); err != nil || d.By.Link == "" || was == "" {
		return p, err
	}
	// Whoever holds the link is not certain: a word with them settles it.
	for _, x := range hrs {
		if err := h.letter(d, "account-"+p.ID+"-"+x.ID+"-"+at, s.Lang, hr.Letter{To: x, Page: "/people/" + p.ID, Button: hr.Text{DE: "Akte öffnen", EN: "Open the file"},
			Subject: hr.Text{DE: p.Name + " hat ein anderes Konto für das Gehalt", EN: p.Name + " has another account for the pay"},
			Body: hr.Text{DE: "Hallo " + hr.First(x.Name) + ",\n\nüber den persönlichen Link von " + p.Name + " wurde ein anderes Konto eingetragen, es endet auf " + now + ", das alte auf " + was + ". Ruf " + hr.First(p.Name) + " bitte kurz an, bevor das nächste Gehalt hinausgeht. So fällt es auf, wenn jemand anderes den Link hat.",
				EN: "Hello " + hr.First(x.Name) + ",\n\nover the personal link of " + p.Name + " another account was entered, it ends in " + now + ", the old one in " + was + ". Please give " + hr.First(p.Name) + " a call before the next pay goes out. That way it shows if someone else has the link."}}); err != nil {
			return p, err
		}
	}
	return p, nil
}

// tellNamed tells those who looked after people that others do now, or as well: nobody opens the files unnoticed.
func (h *HR) tellNamed(d *hr.Do, was []string, s hr.Settings) error {
	names := []string{}
	for _, id := range s.HR {
		names = append(names, d.Name(id))
	}
	now := strings.Join(names, ", ")
	for _, id := range was {
		p, _, err := d.Lead(id)
		if err != nil || id == d.By.ID || slices.Equal(was, s.HR) {
			continue
		}
		if err := h.letter(d, fmt.Sprintf("named-%s-%s", id, d.Now.Format("20060102150405")), s.Lang, hr.Letter{To: p, Page: "/settings", Button: hr.Text{DE: "Ansehen", EN: "Have a look"},
			Subject: hr.Text{DE: "Wer sich um das Personal kümmert, hat sich geändert", EN: "Who looks after people has changed"},
			Body: hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\n" + d.By.Name + " hat festgelegt, wer alle Personalakten sieht, auch Gehälter: " + cmp.Or(now, "die Admins der Plattform") + ".",
				EN: "Hello " + hr.First(p.Name) + ",\n\n" + d.By.Name + " set who sees every personnel file, pay included: " + cmp.Or(now, "the platform's admins") + "."}}); err != nil {
			return err
		}
	}
	return nil
}

// theirs lets nobody use a file that is not theirs: one they brought that belongs to nothing yet, or one that what it
// belongs to opens for them. Who looks after people leaves a trace.
func (h *HR) theirs(d *hr.Do, file int64) error {
	id, n := strconv.FormatInt(file, 10), 0
	if err := d.DB.QueryRowContext(d.Ctx, `SELECT count(*) FROM kit_file WHERE id = ? AND by_sub = ? AND by_sub <> ''`, file, who.From(d.Ctx).Sub).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		if ok, err := d.Nowhere(id); err != nil || ok {
			return err
		}
	}
	ok, err := d.MayFile(id)
	if err != nil {
		return err
	}
	if !ok {
		return fault.Missing("Diese Datei", "This file")
	}
	person, what, err := d.WhoseFile(id)
	if err != nil {
		return err
	}
	return h.looked(d, person, what)
}

// MayUse keeps an operation to those it can be for at all, so nobody's assistant carries it along in vain.
func (h *HR) MayUse(ctx context.Context, name string) error {
	if hr.Everyones(name) {
		return nil
	}
	_, err := Look(ctx, h, func(d *hr.Do) (none, error) { return none{}, d.MayUse(name) })
	return err
}

// MayFile and MayAct keep files and the log with those they concern.
func (h *HR) MayFile(ctx context.Context, f files.File) error {
	_, err := Look(ctx, h, func(d *hr.Do) (none, error) { return none{}, h.theirs(d, f.ID) })
	return err
}

// MayAct: who looks after people sees what was done; everyone else what they
// did themselves these days, so they can take it back.
func (h *HR) MayAct(ctx context.Context, e store.Entry) bool {
	p := who.From(ctx)
	d, err := h.do(ctx, looking{h.k.DB.Reader(ctx)})
	if err != nil {
		return false
	}
	if d.By.HR {
		return true
	}
	if p.Sub == "" || e.BySub != p.Sub || e.At <= store.Time(h.Clock().Add(-7*24*time.Hour)) {
		return false
	}
	op, about := e.Op, e.Ref
	if e.UndoOf != 0 { // taking something back counts as what was taken back
		if op, about, err = d.Act(e.UndoOf); err != nil {
			return false
		}
	}
	if !slices.Contains(theirs, op) && (!d.By.Admin || !slices.Contains(admins, op)) {
		return false
	}
	if (op == "changePerson" || op == "payTo") && about != ref("person", d.By.ID) || !d.StillTheirs(about) {
		return false
	}
	handed, err := d.Handed(e.ID)
	return err == nil && !handed
}

// theirs are the acts someone who does not look after people may read again
// and take back: what everyone does for themselves, for their team and for a
// job they fill. A new operation stands here once someone thought about it;
// until then only who looks after people takes it back. admins are the ones of
// who sets the app up.
var (
	theirs = []string{"tellDay", "confirmDays", "startWork", "stopWork", "askLeave", "decideLeave", "cancelAbsence", "saySick", "recovered", "noteAccident", "linkAccident", "learnFromAccident", "changePerson", "payTo", "tickStep", "addStep",
		"keepStandIn", "keepSevereDisability", "answerClosing", "tellChild", "childBorn", "childLost", "takeParentalLeave", "moveReturn", "sickChild", "careForRelative", "askHours", "takeWishBack", "decideWish", "agreeDays", "putOff",
		"keepNeed", "moveShift", "addShift", "dropShift", "rewritePlan", "passShift", "offerShift", "decideShift", "keepTimes", "workFromHome",
		"askForConfirmation", "closeConfirmation", "askHR", "askToHire", "readAnswer",
		"keepProof", "dropProof", "giveBriefing", "endBriefing", "holdBriefing", "confirmBriefing", "askAboutBriefing", "answerBriefing", "handOutThings", "confirmThings", "takeThingsBack", "seenLine", "showCourse",
		"keepProject", "markTimeBilled", "keepJob", "openJob", "closeJob", "readApplicant", "addApplicant", "moveApplicant", "noteApplicant", "changeApplicant", "declineProposal", "postponeProposal",
		// These cannot be taken back, and the log says so.
		"publishPlan", "askForCover", "takeShift", "remindAbout", "askForDaysBack", "agreePaper", "mailApplicant", "offerInterview", "remindInterview", "cancelInterview", "openClock", "closeClock", "newClockLink", "newClockCode"}
	admins = []string{"keepRules", "nameHR", "namePayroll", "connectJobMail"}
)

type account struct {
	Person   string `json:"person" jsonschema:"their id"`
	Username string `json:"username,omitempty" jsonschema:"left out: made from their name"`
}

type opened struct {
	Username string `json:"username"`
	Mailed   bool   `json:"mailed" jsonschema:"the invitation is on its way to their private address"`
	Password string `json:"password,omitempty" jsonschema:"only on the page: good for one sign-in, to hand over in person because no mail could go out"`
	Handover bool   `json:"handover,omitempty" jsonschema:"no mail could go out: someone who looks after people opens the file and hands the password over in person"`
	Asked    bool   `json:"asked,omitempty" jsonschema:"the asker may not manage accounts, so who runs the IT was asked by mail"`
	In       bool   `json:"in,omitempty" jsonschema:"they signed in before, so there was nothing to invite them to"`
}

// accounts opens and closes people's accounts on the platform, with the
// rights of the person who asks. What the account opens beyond what everyone
// has is the platform's to say, and so is what becomes of a mailbox.
func (h *HR) accounts() {
	k := h.k
	try := checks(h, func(d *hr.Do, in account) (hr.Person, error) { return d.ForNewAccount(in.Person) })
	op.Add(k.R, op.Op{Name: "openAccount", Kind: op.Reach, Rare: true, Title: t("Konto angelegt", "Created an account"), Does: t("Konto anlegen", "Create an account"), Lasting: t("Das Konto lebt auf der Plattform weiter.", "The account lives on the platform.").Both(),
		About: "Creates the account of someone who starts here on the platform and invites them at their private address, so every app is there on the first day. Calling it again sends a new invitation to someone who has not signed in yet."},
		func(ctx context.Context, in account) (opened, error) {
			p, err := Look(ctx, h, func(d *hr.Do) (hr.Person, error) { return d.ForNewAccount(in.Person) })
			if err != nil {
				return opened{}, err
			}
			name := cmp.Or(p.Username, in.Username, Username(p.Name))
			if p.Username == "" {
				body := map[string]any{"username": name, "name": p.Name}
				if to := cmp.Or(p.OwnMail, p.Mail); to != "" {
					body["email"] = to
				}
				err = h.platform(ctx, http.MethodPost, "/v0/users", body, nil)
				if h.notTheirs(err) {
					return opened{Asked: true}, h.askAccount(ctx, p, "in/account", err)
				}
				if err != nil {
					return opened{}, err
				}
				if err := h.knows(ctx, p, name); err != nil {
					return opened{}, err
				}
			}
			var invite invited
			err = h.platform(ctx, http.MethodPost, "/v0/users/"+name+"/invite", nil, &invite)
			switch {
			case fault.Of(err).Code == "has-a-way-in":
				return opened{Username: name, In: true}, h.tick(ctx, p, "in/account", name)
			case h.notTheirs(err):
				return opened{Asked: true}, h.askAccount(ctx, p, "in/account", err)
			case err != nil:
				return opened{}, err
			case invite.Mailed:
				return opened{Username: name, Mailed: true}, h.tick(ctx, p, "in/account", name)
			}
			// The step stays open until the password is handed over.
			out := opened{Username: name, Handover: true}
			if who.From(ctx).Via == who.Page && !op.Yes(ctx) { // a card keeps its answer, and an assistant may read it
				out.Password = invite.Password
			}
			return out, nil
		}, try, shows(h, func(d *hr.Do, in account) (hr.Text, error) {
			p, err := d.ForNewAccount(in.Person)
			if err != nil {
				return hr.Text{}, err
			}
			name, to, who := cmp.Or(p.Username, in.Username, Username(p.Name)), cmp.Or(p.OwnMail, p.Mail), hr.First(p.Name)
			out := hr.Text{DE: "Auf der Plattform entsteht das Konto " + name + ".", EN: "The account " + name + " comes into being on the platform."}
			if p.Username != "" {
				out = hr.Text{DE: "Das Konto " + name + " gibt es schon. Es geht noch einmal eine Einladung hinaus, die alte gilt dann nicht mehr.", EN: "The account " + name + " exists already. An invitation goes out once more, the old one no longer holds then."}
			}
			if to == "" {
				return hr.Text{DE: out.DE + " Eine Mailadresse von " + who + " steht nicht in der Akte. Du bekommst ein Passwort für den ersten Tag, das du selbst weitergibst.", EN: out.EN + " There is no mail address of " + who + " in the file. You get a password for the first day and hand it over yourself."}, nil
			}
			return hr.Text{DE: out.DE + " Die Plattform schickt die Einladung an " + to + ", mit ihren eigenen Worten. Damit richtet " + who + " die Anmeldung ein und kommt in alle Apps, die für alle da sind. Wer diese Mail lesen kann, kommt also hinein: Prüf die Adresse.",
				EN: out.EN + " The platform sends the invitation to " + to + ", in its own words. With it " + who + " sets up the sign-in and gets into every app that is there for everyone. So whoever can read that mail gets in: check the address."}, nil
		}), op.Card(func(ctx context.Context, in account) (string, string) {
			p, err := Look(ctx, h, func(d *hr.Do) (hr.Person, error) { return d.ForAccount(in.Person) })
			if err != nil {
				return "", ""
			}
			to := cmp.Or(p.OwnMail, p.Mail, "?") // whoever reads there gets into the company's apps
			return words1(who.From(ctx).Lang, "Konto für "+p.Name+" anlegen, Einladung an "+to, "Create an account for "+p.Name+", invitation to "+to), ref("person", in.Person)
		}))
	type shut struct {
		Person string `json:"person" jsonschema:"their id"`
	}
	leaves := func(p hr.Person) error {
		if !p.End.IsZero() {
			return nil
		}
		return fault.New(409, "no-end", "Für "+p.Name+" steht kein letzter Tag fest. | Das Konto soll an diesem Tag schließen. | Trag erst den Austritt ein.", p.Name+" has no last day. | The account closes on that day. | Enter first that they leave.").Then("endJob")
	}
	leaveTry := checks(h, func(d *hr.Do, in shut) (none, error) {
		p, err := d.ForAccount(in.Person)
		if err == nil {
			err = leaves(p)
		}
		return none{}, err
	})
	op.Add(k.R, op.Op{Name: "closeAccount", Kind: op.Reach, Rare: true, Title: t("Konto wird geschlossen", "Set the end of an account"), Does: t("Konto zum letzten Tag schließen", "Close an account on the last day"), Lasting: t("Der Termin steht auf der Plattform, dort lässt er sich verschieben.", "The date is on the platform, where it can be moved.").Both(),
		About: "Tells the platform to close someone's account at the end of their last day: it locks access and their computer by itself then. Their mail is kept; who reads it on is said on the platform."},
		func(ctx context.Context, in shut) (opened, error) {
			p, err := Look(ctx, h, func(d *hr.Do) (hr.Person, error) { return d.ForAccount(in.Person) })
			if err != nil {
				return opened{}, err
			}
			if err := leaves(p); err != nil {
				return opened{}, err
			}
			if p.Username == "" {
				return opened{}, h.tick(ctx, p, "out/account", "")
			}
			at := time.Date(p.End.Year(), p.End.Month(), p.End.Day(), 23, 59, 0, 0, k.Config.Zone)
			err = h.platform(ctx, http.MethodPut, "/v0/users/"+p.Username+"/leave", map[string]any{"at": at.UTC().Format(time.RFC3339)}, nil)
			if h.notTheirs(err) {
				return opened{Asked: true}, h.askAccount(ctx, p, "out/account", err)
			}
			if err != nil {
				return opened{}, err
			}
			return opened{Username: p.Username}, h.tick(ctx, p, "out/account", p.Username)
		}, leaveTry, shows(h, func(d *hr.Do, in shut) (hr.Text, error) {
			p, err := d.ForAccount(in.Person)
			at, who := hr.Long(p.End), hr.First(p.Name)
			return hr.Text{DE: "Am " + at.DE + " um Mitternacht kommt " + who + " in keine App mehr, und der Computer sperrt sich. Bis dahin ändert sich nichts. Die Mails bleiben erhalten; wer sie weiter liest, wird auf der Plattform festgelegt.",
				EN: "At midnight on " + at.EN + " " + who + " no longer gets into any app, and the computer locks. Until then nothing changes. The mail is kept; who reads it on is said on the platform."}, err
		}), op.Card(func(ctx context.Context, in shut) (string, string) {
			name, _ := Look(ctx, h, func(d *hr.Do) (string, error) { return d.Name(in.Person), nil })
			return words1(who.From(ctx).Lang, "Konto von "+name+" zum letzten Tag schließen", "Close the account of "+name+" on the last day"), ref("person", in.Person)
		}))
}

func (h *HR) tick(ctx context.Context, p hr.Person, step, said string) error {
	_, err := Work(ctx, h, func(d *hr.Do) (struct{}, error) {
		store.Note(d.Ctx, ref("person", p.ID), p.Name)
		return struct{}{}, d.StepDone(p.ID, step, said)
	})
	return err
}

// knows keeps the username of an account made here, so that it is theirs when
// the platform brings it, and a second try does not make another.
func (h *HR) knows(ctx context.Context, p hr.Person, name string) error {
	_, err := Work(ctx, h, func(d *hr.Do) (struct{}, error) {
		store.Note(d.Ctx, ref("person", p.ID), p.Name)
		return struct{}{}, d.KeepUsername(p.ID, name)
	})
	return err
}

// notTheirs tells whether the asker may not manage accounts, or this app
// does not run on a platform: then who runs the IT is asked.
func (h *HR) notTheirs(err error) bool {
	return err != nil && (fault.Of(err).Status == http.StatusForbidden || errors.Is(err, cell.ErrOff))
}

func (h *HR) askAccount(ctx context.Context, p hr.Person, step string, cause error) error {
	err := h.askIT(ctx, "it-"+p.ID, "/", hr.Text{DE: "Bitte kümmere dich um das Konto von " + p.Name, EN: "Please see to the account of " + p.Name},
		hr.Text{DE: "bittet dich um das Konto von " + p.Name + ". Es ist ein Klick, alles ist vorbereitet.", EN: "asks you to see to the account of " + p.Name + ". It is one click, everything is ready."})
	if errors.Is(err, errNobody) {
		return fault.New(409, "no-platform", "Das Konto konnte ich nicht anlegen. | Die Plattform lässt diese App noch keine Konten verwalten. | Leg es in der Console unter Menschen an, ich erkenne es dann von selbst.", "I could not see to the account. | The platform does not let this app manage accounts yet. | Do it in the console under People, I will notice by myself.").With(cause)
	}
	if err != nil {
		return err
	}
	_, err = Work(ctx, h, func(d *hr.Do) (none, error) { return none{}, d.AskIT(p.ID, step) })
	return err
}

var errNobody = errors.New("nobody runs the IT but who asks")

// askIT writes to the admins, because who asks may not do it on the platform.
// asks goes on after the asker's name.
func (h *HR) askIT(ctx context.Context, key, page string, subject, asks hr.Text) error {
	ps, err := h.k.Auth.People(ctx)
	if err != nil {
		return err
	}
	_, err = Work(ctx, h, func(d *hr.Do) (none, error) {
		s, err := d.Settings()
		n := 0
		for _, a := range ps {
			if err != nil || !a.Admin || a.Sub == who.From(ctx).Sub || a.Email == "" {
				continue
			}
			n++
			hi := hr.First(a.Name) + ",\n\n" + d.By.Name + " "
			err = h.letter(d, key+"-"+a.Sub, s.Lang, hr.Letter{To: hr.Person{Sub: a.Sub, Name: a.Name, Mail: a.Email}, Page: page, Button: hr.Text{DE: "Erledigen", EN: "Do it"},
				Subject: subject, Body: hr.Text{DE: "Hallo " + hi + asks.DE, EN: "Hello " + hi + asks.EN}})
		}
		if err == nil && n == 0 {
			err = errNobody
		}
		return none{}, err
	})
	return err
}

// Username is a name as an account: Lena Vögt is lena.voegt.
func Username(name string) string {
	fold := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "é", "e", "è", "e", "ê", "e", "á", "a", "à", "a", "â", "a", "å", "a", "ó", "o", "ò", "o", "ô", "o", "ø", "o", "í", "i", "î", "i", "ú", "u", "ç", "c", "ñ", "n", "ł", "l", "ş", "s", "š", "s", "ž", "z", "č", "c", "ć", "c", "ı", "i", "ğ", "g")
	var b strings.Builder
	for i, w := range strings.Fields(fold.Replace(strings.ToLower(name))) {
		if i > 0 {
			b.WriteByte('.')
		}
		for _, r := range w {
			if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-') {
				b.WriteRune(r)
			}
		}
	}
	s := strings.Trim(b.String(), ".-")
	if len(s) > 63 {
		s = strings.Trim(s[:63], ".-")
	}
	return s
}
