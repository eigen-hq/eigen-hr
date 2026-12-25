package ops

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/jobs"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// A date for an interview that finds itself: times go out, the applicant
// picks one over their own link, and the rest happens by itself.

type offerIn struct {
	hr.Offer
	Subject string `json:"subject,omitempty" jsonschema:"left out: the one findInterviewTimes has ready"`
	Words   string `json:"words,omitempty" jsonschema:"how the mail begins, in the language they applied in; the times, their private link and the goodbye follow by themselves. Left out: the words findInterviewTimes has ready"`
	Told    bool   `json:"told,omitempty" jsonschema:"no mail goes out: they know the agreed time already, or a person hands them the link to pick one, over a messenger for example"`
}

type cancelIn struct {
	ID      string `json:"id" jsonschema:"the application"`
	Subject string `json:"subject,omitempty"`
	Words   string `json:"words,omitempty" jsonschema:"the whole mail; left out: a short, kind word that the date is off and they hear from the company"`
	Told    bool   `json:"told,omitempty" jsonschema:"they know it already, on the phone for example: no mail goes out"`
}

type soon struct{ ID, At string }

func (h *HR) interviews() {
	jobs.Handle(h.k.Jobs, "meet-soon", 1, 3, h.meetSoon)
	name := func(ctx context.Context, id string) string {
		a, _ := Look(ctx, h, func(d *hr.Do) (hr.Applicant, error) { return d.Applicant(id) })
		return a.Name
	}
	// Whoever says yes sees where the mail goes.
	whom := func(ctx context.Context, id string) string {
		a, _ := Look(ctx, h, func(d *hr.Do) (hr.Applicant, error) { return d.Applicant(id) })
		return a.Name + " (" + a.Mail + ")"
	}
	lasting := t("Die Mail ist verschickt.", "The mail is out.").Both()
	add(h, op.Op{Name: "findInterviewTimes", Kind: op.Read, Title: t("Zeiten fürs Gespräch gesucht", "Looked for interview times"),
		About: "Finds good times to meet an applicant in the next working days: inside the hours or shifts of who meets them, not on time off, holidays or over another interview, spread over days and over morning and afternoon. Answers with the recommended ones, others that work, and the mail as it is ready to go. Send them with offerInterview."},
		func(d *hr.Do, in hr.MeetAsk) (hr.MeetLook, error) {
			a, err := d.Applicant(in.ID)
			if err != nil {
				return hr.MeetLook{}, err
			}
			out, err := d.LookMeet(in)
			if err != nil {
				return out, err
			}
			out.Subject, out.Words, err = h.meetWords(d, a, out.Kind, out.Minutes)
			return out, err
		})
	add(h, op.Op{Name: "offerInterview", Kind: op.Reach, Title: t("Zeiten fürs Gespräch geschickt", "Sent times for an interview"), Does: t("Zeiten fürs Gespräch schicken", "Send times for an interview"), Lasting: lasting,
		About: "Mails an applicant a few times for an interview or a trial day. They pick one over a private link; then it is in both calendars, both are reminded, and they can move or call it off by themselves. Left to itself it sends the times findInterviewTimes recommends. Called again it takes back what was offered or set before and sends new times. With agreed the one time holds at once."},
		func(d *hr.Do, in offerIn) (hr.Applicant, error) {
			if !in.Told {
				if err := h.canMail(d.Ctx); err != nil {
					return hr.Applicant{}, err
				}
			}
			if strings.Contains(in.Words, gapFrom) {
				return hr.Applicant{}, errGap
			}
			before, err := d.Applicant(in.ID)
			if err != nil {
				return before, err
			}
			store.Note(d.Ctx, ref("applicant", before.ID), before.Name)
			if before.Mail == "" && !in.Told {
				return before, fault.New(409, "no-mail", "Von "+before.Name+" habt ihr keine Mailadresse. | Ohne sie kann ich nichts schicken. | Gib den Link zum Aussuchen selbst weiter, oder ruf an und trag ein, was ihr ausgemacht habt.",
					"You have no mail address for "+before.Name+". | Without it I cannot send anything. | Hand them the link to pick a time yourself, or give them a call and enter what you agreed on.").Then("offerInterview")
			}
			a, was, err := d.OfferMeet(in.Offer)
			if err != nil {
				return a, err
			}
			if err := h.k.Desk.Drop(d.Ctx, ref("applicant", a.ID), answerCard); err != nil {
				return a, err
			}
			if was != nil && (!in.Agreed || was.Who != a.Meet.Who) {
				if err := h.freeMeeter(d, a, *was); err != nil {
					return a, err
				}
			}
			if in.Told {
				silent(d, a)
			}
			if in.Agreed {
				if err := h.meetSet(d, a, hr.Text{DE: a.Name + ": Termin steht", EN: a.Name + ": the date is set"}); err != nil || in.Told {
					return a, err
				}
				return a, h.confirmMeet(d, a, in.Words)
			}
			if in.Told {
				return h.andSaid(d, a, nil)
			}
			lang := h.tongueOf(d, a)
			subject, words, err := h.meetWords(d, before, a.Meet.Kind, a.Meet.Minutes)
			if err != nil {
				return a, err
			}
			o := mailOut{Subject: cmp.Or(strings.TrimSpace(in.Subject), subject), Text: cmp.Or(strings.TrimSpace(in.Words), words) + h.meetTimes(d, a, a.Meet.Times, lang) + h.meetBye(d, lang)}
			if was != nil {
				e, err := h.meetEntry(d, a, *was, lang, false)
				if err != nil {
					return a, err
				}
				e.off, e.seq = true, e.seq+1
				o.enclose(e.ics())
			}
			return h.andSaid(d, a, h.toKnown(d, a, "meet-"+a.Meet.ID, o))
		}, op.Card(func(ctx context.Context, in offerIn) (string, string) {
			n := name(ctx, in.ID)
			if in.Agreed {
				return t("Termin mit "+n+" eintragen", "Enter the date with "+n).In(who.From(ctx).Lang), ref("applicant", in.ID)
			}
			n = whom(ctx, in.ID)
			return t(n+" Zeiten fürs Gespräch schicken", "Send "+n+" times for an interview").In(who.From(ctx).Lang), ref("applicant", in.ID)
		}))
	type link struct {
		URL string `json:"url"`
	}
	add(h, op.Op{Name: "getInterviewLink", Kind: op.Read, Rare: true, Title: t("Link zum Aussuchen geholt", "Got the link to pick a time"), Closed: "Der Link öffnet die Seite eines Bewerbers ohne Anmeldung. The link opens an applicant's page without a sign-in.",
		About: "The private page an applicant picks a time on, to hand it to them another way than by mail."},
		func(d *hr.Do, in byID) (out link, err error) {
			a, err := d.Applicant(in.ID)
			if err == nil && a.Meet == nil {
				err = fault.New(409, "no-times", "Es sind noch keine Zeiten offen. | Der Link führt zu nichts, solange nichts zum Aussuchen da ist. | Biete zuerst Zeiten an.", "No times are open yet. | The link leads nowhere while there is nothing to pick. | Offer times first.").Then("offerInterview")
			}
			if err != nil {
				return out, err
			}
			return link{h.meetURL(a)}, nil
		})
	type remind struct {
		ID    string `json:"id" jsonschema:"the application"`
		Words string `json:"words,omitempty" jsonschema:"how the mail begins; left out: one friendly sentence"`
	}
	add(h, op.Op{Name: "remindInterview", Kind: op.Reach, Rare: true, Title: t("An die Zeiten erinnert", "Reminded of the times"), Does: t("An die Zeiten erinnern", "Remind of the times"), Lasting: lasting,
		About: "Asks an applicant once more, kindly, to pick one of the times that are still free. Once for each offer: after that a call or new times are better."},
		func(d *hr.Do, in remind) (hr.Applicant, error) {
			if err := h.canMail(d.Ctx); err != nil {
				return hr.Applicant{}, err
			}
			a, err := d.RemindMeet(in.ID)
			if err != nil {
				return a, err
			}
			store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
			lang := h.tongueOf(d, a)
			words := cmp.Or(strings.TrimSpace(in.Words), words1(lang, "Hallo "+hr.First(a.Name)+",\n\nvielleicht ist unsere Mail untergegangen: Wir möchten dich gern kennenlernen.", "Hello "+hr.First(a.Name)+",\n\nperhaps our mail got lost among others: we would like to meet you."))
			return h.andSaid(d, a, h.toKnown(d, a, "meet-again-"+a.Meet.ID, mailOut{Subject: words1(lang, "Magst du dir noch eine Zeit aussuchen?", "Would you still like to pick a time?"),
				Text: words + h.meetTimes(d, a, a.Meet.Still, lang) + h.meetBye(d, lang)}))
		}, op.Card(func(ctx context.Context, in remind) (string, string) {
			n := whom(ctx, in.ID)
			return t(n+" freundlich an die Zeiten erinnern", "Kindly remind "+n+" of the times").In(who.From(ctx).Lang), ref("applicant", in.ID)
		}))
	add(h, op.Op{Name: "cancelInterview", Kind: op.Reach, Title: t("Gespräch abgesagt", "Called an interview off"), Does: t("Gespräch absagen", "Call an interview off"), Lasting: lasting,
		About: "Calls off an interview that is set, or takes back times nobody picked. The applicant gets a mail and their calendar clears itself. To meet at another time instead, use offerInterview."},
		func(d *hr.Do, in cancelIn) (hr.Applicant, error) {
			if strings.Contains(in.Words, gapFrom) {
				return hr.Applicant{}, errGap
			}
			a, was, err := d.CancelMeet(in.ID)
			if err != nil {
				return a, err
			}
			store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
			if was.State == "set" {
				if err := h.freeMeeter(d, a, was); err != nil {
					return a, err
				}
			}
			if in.Told || a.Mail == "" {
				silent(d, a)
				return a, nil
			}
			if err := h.canMail(d.Ctx); err != nil {
				return a, err
			}
			lang := h.tongueOf(d, a)
			o := mailOut{Subject: cmp.Or(strings.TrimSpace(in.Subject), words1(lang, "Unser Termin fällt leider aus", "Our date is off, sadly")), Text: strings.TrimSpace(in.Words)}
			if o.Text == "" {
				o.Text = words1(lang, "Hallo "+hr.First(a.Name)+",\n\nunser Gespräch kann leider nicht stattfinden. Das tut uns leid. Wir melden uns bei dir, wie es weitergeht.", "Hello "+hr.First(a.Name)+",\n\nsadly our interview cannot take place. We are sorry. We will be in touch on how it goes on.") + h.meetBye(d, lang)
			}
			if was.State == "set" {
				e, err := h.meetEntry(d, a, was, lang, false)
				if err != nil {
					return a, err
				}
				e.off, e.seq = true, e.seq+1
				o.enclose(e.ics())
			}
			return h.andSaid(d, a, h.toKnown(d, a, "meet-off-"+was.ID, o))
		}, op.Card(func(ctx context.Context, in cancelIn) (string, string) {
			n := name(ctx, in.ID)
			if !in.Told {
				n = whom(ctx, in.ID)
			}
			return t("Gespräch mit "+n+" absagen", "Call off the interview with "+n).In(who.From(ctx).Lang), ref("applicant", in.ID)
		}))
}

// silent says before the yes that an applicant hears of it from a person and not from here.
func silent(d *hr.Do, a hr.Applicant) {
	n := hr.First(a.Name)
	mind(d, hr.Text{DE: "An " + n + " geht keine Mail.", EN: n + " gets no mail."})
}

// andSaid reads an application once more after a mail, so that the answer shows it and which times are free now.
func (h *HR) andSaid(d *hr.Do, a hr.Applicant, err error) (hr.Applicant, error) {
	if err != nil {
		return a, err
	}
	return d.Applicant(a.ID)
}

// turnDown closes an application with a no. A date that is set leaves both calendars: off is the entry for theirs.
func (h *HR) turnDown(d *hr.Do, a hr.Applicant, why string) (off *calEntry, says hr.Text, err error) {
	if err := h.byPerson(d); err != nil {
		return nil, says, err
	}
	n := hr.First(a.Name)
	says = hr.Text{DE: "Damit ist " + n + " abgesagt.", EN: "This turns " + n + " down."}
	if a.Meet != nil && !a.Meet.Over {
		_, was, err := d.CancelMeet(a.ID)
		if err != nil {
			return nil, says, err
		}
		if was.State == "set" {
			if err := h.freeMeeter(d, a, was); err != nil {
				return nil, says, err
			}
			e, err := h.meetEntry(d, a, was, h.tongueOf(d, a), false)
			if err != nil {
				return nil, says, err
			}
			e.off, e.seq = true, e.seq+1
			off = &e
			at := d.Moment(was.At)
			says = hr.Text{DE: says.DE + " Der Termin fällt weg, auch in beiden Kalendern: " + at.DE + ".", EN: says.EN + " The date is off, in both calendars too: " + at.EN + "."}
		} else {
			says = hr.Text{DE: says.DE + " Die Zeiten zum Aussuchen sind nicht mehr offen.", EN: says.EN + " The times to pick are no longer open."}
		}
	}
	moved, err := d.MoveApplicant(hr.Move{ID: a.ID, Stage: "no", Why: why})
	if err != nil {
		return nil, says, err
	}
	gone := hr.Long(moved.GoneOn)
	return off, hr.Text{DE: says.DE + " Die Bewerbung löscht sich am " + gone.DE + " von selbst.", EN: says.EN + " The application deletes itself on " + gone.EN + "."}, nil
}

// tongueOf is the language an applicant wrote in, else the company's.
func (h *HR) tongueOf(d *hr.Do, a hr.Applicant) string { return tongue(a.Words, d.Lang()) }

// meetWords is how the mail with the times begins: it takes up what was
// before it, so nobody is greeted twice as if it were the first time.
func (h *HR) meetWords(d *hr.Do, a hr.Applicant, kind string, minutes int) (subject, words string, err error) {
	title, err := d.JobTitle(a.Job)
	if err != nil {
		return "", "", err
	}
	lang, name, lasts := h.tongueOf(d, a), hr.First(a.Name), hr.Lasts(minutes)
	s := t("Lernen wir uns kennen? "+title, "Shall we meet? "+title)
	w := t("danke für deine Bewerbung als "+title+". Wir haben sie gern gelesen und möchten dich kennenlernen.", "thank you for applying as "+title+". We enjoyed reading it and would like to meet you.")
	switch m := a.Meet; {
	case m == nil:
	case m.Over:
		s = t("Sehen wir uns noch einmal? "+title, "Shall we meet once more? "+title)
		w = t("es war schön, dich kennenzulernen. Wir möchten dich gern noch einmal sehen.", "it was good to meet you. We would like to see you once more.")
	case m.State == "set":
		at := d.Moment(m.At)
		s = t("Unser Termin muss umziehen", "Our date has to move")
		w = t("es tut uns leid: Unser Termin am "+at.DE+" klappt bei uns nun doch nicht. Magst du dir eine andere Zeit aussuchen?", "we are sorry: our date on "+at.EN+" does not work for us after all. Would you pick another time?")
	case m.State == "none":
		s = t("Neue Zeiten für unser Gespräch", "New times for our interview")
		w = t("danke, dass du Bescheid gesagt hast. Hier sind neue Zeiten.", "thank you for telling us. Here are new times.")
	default:
		s = t("Neue Zeiten für unser Gespräch", "New times for our interview")
		w = t("hier sind neue Zeiten für unser Gespräch. Wir würden dich gern kennenlernen.", "here are new times for our interview. We would like to meet you.")
	}
	how := map[string]struct{ de, en string }{
		"here":  {" Das Gespräch dauert etwa " + lasts.DE + ".", " The interview takes about " + lasts.EN + "."},
		"phone": {" Wir rufen dich an, das Gespräch dauert etwa " + lasts.DE + ".", " We call you, the interview takes about " + lasts.EN + "."},
		"video": {" Wir sprechen per Video, etwa " + lasts.DE + ". Den Link bekommst du mit dem Termin.", " We talk by video, for about " + lasts.EN + ". The link comes with the date."},
		"trial": {" Komm für etwa " + lasts.DE + " zu uns und sieh dir an, wie wir arbeiten.", " Come to us for about " + lasts.EN + " and see how we work."},
	}[kind]
	return s.In(lang), t("Hallo "+name+",\n\n"+w.De+how.de, "Hello "+name+",\n\n"+w.En+how.en).In(lang), nil
}

// meetTimes is the part of the mail nobody has to write: the times and the
// link that takes one.
func (h *HR) meetTimes(d *hr.Do, a hr.Applicant, times []string, lang string) string {
	var b strings.Builder
	b.WriteString(words1(lang, "\n\nDiese Zeiten haben wir für dich frei:\n", "\n\nThese times are free for you:\n"))
	for _, s := range times {
		b.WriteString("- " + d.Moment(s).In(lang) + "\n")
	}
	if p := a.Meet.Place; p != "" && a.Meet.Kind != "video" {
		b.WriteString(words1(lang, "Ort: ", "Place: ") + p + "\n")
	}
	if n := a.Meet.Name; n != "" && n != d.By.Name { // who writes is who they meet, else they are told
		b.WriteString(words1(lang, "Mit: ", "With: ") + n + "\n")
	}
	b.WriteString(words1(lang, "\nHier suchst du dir eine aus, ein Klick genügt:\n", "\nPick one here, one click is enough:\n") + h.meetURL(a))
	b.WriteString(words1(lang, "\n\nPasst keine, sag uns dort, wann es besser geht. Der Link gehört nur dir.", "\n\nIf none fits, tell us there when would be better. The link is yours alone."))
	return b.String()
}

func (h *HR) meetBye(d *hr.Do, lang string) string {
	s, _ := d.Settings()
	return words1(lang, "\n\nViele Grüße\n", "\n\nKind regards\n") + strings.Trim(d.By.Name+"\n"+cmp.Or(s.Company, h.k.Company(d.Ctx)), "\n")
}

// toKnown mails an applicant in the name of who asks, and keeps the words
// with the application.
func (h *HR) toKnown(d *hr.Do, a hr.Applicant, key string, o mailOut) error {
	link := h.meetURL(a) // theirs alone: it does not stand in the file
	if _, err := d.Remark(a.ID, o.Subject+"\n\n"+strings.ReplaceAll(o.Text, link, h.url("/meet/…")), true); err != nil {
		return err
	}
	s, err := d.Settings()
	if err != nil {
		return err
	}
	p, company := who.From(d.Ctx), cmp.Or(s.Company, h.k.Company(d.Ctx))
	o.As, o.ReplyTo = cmp.Or(asked(d.Ctx, company), company), mail.Who{Name: p.Name, Address: p.Email}
	return h.toApplicant(d, key, a, o)
}

// meetEntry is the date for one of the two calendars: the applicant's, or
// that of who meets them.
func (h *HR) meetEntry(d *hr.Do, a hr.Applicant, m hr.Meet, lang string, ours bool) (calEntry, error) {
	s, err := d.Settings()
	if err != nil {
		return calEntry{}, err
	}
	p, _, err := d.Lead(m.Who)
	if err != nil {
		return calEntry{}, err
	}
	from, err := d.WriteFrom(a)
	if err != nil {
		return calEntry{}, err
	}
	company := cmp.Or(s.Company, h.k.Company(d.Ctx))
	at, _ := time.Parse(time.RFC3339, m.At)
	e := calEntry{id: m.ID, seq: m.Seq, start: at, minutes: m.Minutes, place: m.Place, from: mail.Who{Name: company, Address: cmp.Or(from, p.Reach())}, guest: mail.Who{Name: a.Name, Address: a.Mail}}
	trial := m.Kind == "trial"
	if ours {
		e.guest, e.words = mail.Who{Name: p.Name, Address: p.Reach()}, h.url("/applicants/"+a.ID)
		e.title = words1(lang, "Gespräch mit "+a.Name, "Interview with "+a.Name)
		if trial {
			e.title = words1(lang, a.Name+" zum Probearbeiten", "Trial day of "+a.Name)
		}
		if m.Kind == "phone" {
			e.place = a.Phone
		}
		return e, nil
	}
	e.title = words1(lang, "Gespräch bei ", "Interview at ") + company
	if trial {
		e.title = words1(lang, "Probearbeiten bei ", "Trial day at ") + company
	}
	e.words = words1(lang, "Mit "+p.Name+". Verschieben oder absagen: ", "With "+p.Name+". Move it or call it off: ") + h.meetURL(a)
	if m.Kind == "phone" {
		e.place = words1(lang, "Wir rufen dich an", "We call you")
	}
	return e, nil
}

// meetSet does what follows once a date holds: who meets the applicant hears
// of it with the entry for their calendar, and the applicant is reminded.
func (h *HR) meetSet(d *hr.Do, a hr.Applicant, subject hr.Text) error {
	m := *a.Meet
	begins, _ := time.Parse(time.RFC3339, m.At)
	day, _ := d.Local(begins)
	eve := d.Evening(day.Add(-1))
	if eve.After(h.Clock()) && a.Mail != "" {
		if err := h.k.Jobs.Add(d.Ctx, "meet-soon", m.ID+"-"+m.At, soon{a.ID, m.At}, eve); err != nil {
			return err
		}
	}
	lang := d.Lang()
	e, err := h.meetEntry(d, a, m, lang, true)
	if err != nil {
		return err
	}
	at, where, ask := d.Moment(m.At), m.Where(a), hr.ToAsk(a)
	body := func(lang, start, end string) string {
		s := start + " " + at.In(lang) + ", " + where.In(lang) + ", " + hr.Lasts(m.Minutes).In(lang) + ". " + end
		if ask.DE != "" {
			s += "\n\n" + ask.In(lang)
		}
		return s
	}
	return h.tellMeeter(d, a, m, "set-"+strconv.Itoa(m.Seq), hr.Letter{Subject: subject, Button: hr.Text{DE: "Zur Bewerbung", EN: "To the application"}, Page: "/applicants/" + a.ID, Calendar: e.ics(),
		Body: hr.Text{DE: body("de", "euer Gespräch steht:", "Der Kalendereintrag hängt an, und ich erinnere euch beide."), EN: body("en", "your interview is set:", "The calendar entry is attached, and I remind you both.")}})
}

func (h *HR) tellMeeter(d *hr.Do, a hr.Applicant, m hr.Meet, key string, l hr.Letter) error {
	p, _, err := d.Lead(m.Who)
	if err != nil || p.Sub == "" {
		return err
	}
	l.To, l.Body = p, hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\n" + l.Body.DE, EN: "Hello " + hr.First(p.Name) + ",\n\n" + l.Body.EN}
	return h.letter(d, "meet-"+m.ID+"-"+key, d.Lang(), l)
}

// freeMeeter takes a date somebody else took back out of the calendar of who
// was to meet the applicant.
func (h *HR) freeMeeter(d *hr.Do, a hr.Applicant, was hr.Meet) error {
	e, err := h.meetEntry(d, a, was, d.Lang(), true)
	if err != nil {
		return err
	}
	e.off, e.seq = true, e.seq+1
	at := d.Moment(was.At)
	return h.tellMeeter(d, a, was, "off-"+strconv.Itoa(was.Seq), hr.Letter{Subject: hr.Text{DE: "Fällt aus: Gespräch mit " + a.Name, EN: "Called off: interview with " + a.Name}, Page: "/applicants/" + a.ID, Button: hr.Text{DE: "Zur Bewerbung", EN: "To the application"}, Calendar: e.ics(),
		Body: hr.Text{DE: "das Gespräch mit " + a.Name + " am " + at.DE + " fällt aus. Der Anhang nimmt es aus deinem Kalender.", EN: "the interview with " + a.Name + " on " + at.EN + " is off. The attachment takes it out of your calendar."}})
}

// confirmMeet mails the applicant that the date holds, with the entry for
// their calendar and the way to move it.
func (h *HR) confirmMeet(d *hr.Do, a hr.Applicant, words string) error {
	lang, m := h.tongueOf(d, a), *a.Meet
	e, err := h.meetEntry(d, a, m, lang, false)
	if err != nil {
		return err
	}
	o := mailOut{Subject: words1(lang, "Dein Termin: ", "Your date: ") + d.Moment(m.At).In(lang),
		Text: cmp.Or(strings.TrimSpace(words), words1(lang, "Hallo "+hr.First(a.Name)+",\n\ndein Termin steht, wir freuen uns auf dich.", "Hello "+hr.First(a.Name)+",\n\nyour date is set, we look forward to meeting you.")) + h.meetFacts(d, a, lang)}
	o.enclose(e.ics())
	return h.toGuest(d, a, "meet-"+m.ID+"-"+strconv.Itoa(m.Seq), o)
}

func (h *HR) meetFacts(d *hr.Do, a hr.Applicant, lang string) string {
	m := a.Meet
	s := words1(lang, "\n\nWann: ", "\n\nWhen: ") + d.Moment(m.At).In(lang) + ", " + hr.Lasts(m.Minutes).In(lang)
	switch m.Kind {
	case "phone":
		s += words1(lang, "\nWo: Wir rufen dich an", "\nWhere: we call you")
		if a.Phone != "" {
			s += words1(lang, " unter ", " at ") + a.Phone
		}
	case "video":
		s += words1(lang, "\nWo: per Video, ", "\nWhere: by video, ") + m.Place
	default:
		s += words1(lang, "\nWo: ", "\nWhere: ") + m.Place
	}
	set, _ := d.Settings()
	return s + words1(lang, "\nMit: ", "\nWith: ") + m.Name + words1(lang, "\n\nKommt etwas dazwischen? Hier kannst du den Termin verschieben oder absagen:\n", "\n\nSomething came up? Move the date or call it off here:\n") + h.meetURL(a) +
		words1(lang, "\n\nViele Grüße\n", "\n\nKind regards\n") + cmp.Or(set.Company, h.k.Company(d.Ctx))
}

// toGuest mails an applicant what the app says by itself. An answer reaches
// who meets them.
func (h *HR) toGuest(d *hr.Do, a hr.Applicant, key string, o mailOut) error {
	if a.Mail == "" {
		return nil
	}
	if p, _, err := d.Lead(a.Meet.Who); err == nil {
		o.ReplyTo = mail.Who{Name: p.Name, Address: p.Reach()}
	}
	return h.toApplicant(d, key, a, o)
}

// meetSoon reminds an applicant the evening before, if the date still holds.
func (h *HR) meetSoon(ctx context.Context, in soon) error {
	return Quiet(ctx, h, func(d *hr.Do) error {
		a, ok, err := d.Awaited(in.ID, in.At)
		if err != nil || !ok {
			return err
		}
		lang := h.tongueOf(d, a)
		return h.toGuest(d, a, "meet-soon-"+a.Meet.ID+"-"+in.At, mailOut{Subject: words1(lang, "Bis morgen", "See you tomorrow"),
			Text: words1(lang, "Hallo "+hr.First(a.Name)+",\n\nmorgen lernen wir uns kennen. Wir freuen uns auf dich.", "Hello "+hr.First(a.Name)+",\n\ntomorrow we meet. We look forward to it.") + h.meetFacts(d, a, lang)})
	})
}

// meetKey opens an applicant's own page. It holds for the address it went to
// and as long as their application is open; nobody can guess it.
func (h *HR) meetKey(a hr.Applicant) string {
	m := hmac.New(sha256.New, []byte(h.k.Config.Secret))
	m.Write([]byte("meet/" + a.ID + "/" + strings.ToLower(a.Mail)))
	return a.ID + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:18])
}

func (h *HR) meetURL(a hr.Applicant) string { return h.url("/meet/" + h.meetKey(a)) }

func (h *HR) meetPages(k *app.Kit, mux *http.ServeMux) {
	mux.HandleFunc("GET /meet/{key}", k.Limit(60, h.guestPage))
	mux.HandleFunc("POST /meet/{key}", k.Limit(20, h.guestPage))
}

// leaf is a time as the page shows it: a sheet of a calendar and the clock.
type leaf struct{ At, Weekday, Day, Month, From, To, Date string }

type meetView struct {
	State, First, Job, With, Kind, Place, Phone, Lasts, Today string
	Set                                                       leaf
	Times                                                     []leaf
	Move, Over                                                bool
	Wants                                                     hr.Fits
}

// guestPage is where an applicant picks a time, moves it or calls it off.
// Opening it changes nothing, so a mail program that looks ahead does no harm.
func (h *HR) guestPage(w http.ResponseWriter, r *http.Request) {
	v := h.view(r)
	v.Hidden, v.Home = true, r.URL.Path
	id, _, _ := strings.Cut(r.PathValue("key"), ".")
	a, err := Look(r.Context(), h, func(d *hr.Do) (hr.Applicant, error) { a, _, err := d.Linked(id); return a, err })
	if err != nil {
		h.sorry(w, v, err)
		return
	}
	link := a.Reached()
	if a.ID == "" || !hmac.Equal([]byte(r.PathValue("key")), []byte(h.meetKey(a))) {
		link = "" // opens nothing, and says no more than that
	}
	as := func(d *hr.Do) *hr.Do {
		d.By = hr.Actor{Name: a.Name, Link: link}
		return d
	}
	status := http.StatusOK
	if r.Method == http.MethodPost && link != "" {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		if err = r.ParseForm(); err == nil {
			err = h.guestPost(r, v.Lang, a, as)
		}
		if err == nil {
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			return
		}
		f := fault.Of(err)
		s := f.Say(v.Lang)
		v.Wrong, status = &s, f.Status
	}
	var ics []byte
	x, err := Look(r.Context(), h, func(d *hr.Do) (meetView, error) {
		g, err := as(d).Guest(id)
		if err != nil {
			return meetView{}, err
		}
		if g.Meet != nil && g.Meet.State == "set" && r.URL.Query().Get("ics") != "" {
			e, err := h.meetEntry(d, g.Applicant, *g.Meet, v.Lang, false)
			e.guest = mail.Who{}
			ics = e.ics()
			return meetView{}, err
		}
		return meetSeen(d, g, v.Lang), nil
	})
	if err != nil {
		h.sorry(w, v, err)
		return
	}
	if ics != nil {
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+v.T("termin", "interview")+`.ics"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(ics)
		return
	}
	v.Meet, v.Title = x, v.T("Dein Gespräch", "Your interview")+" | "+v.Company
	h.show(w, status, "meet", v)
}

func meetSeen(d *hr.Do, g hr.Guest, lang string) meetView {
	x := meetView{First: hr.First(g.Applicant.Name), Job: g.Job, Today: d.Day().String()}
	m := g.Meet
	if m == nil {
		return x
	}
	page := func(s string) leaf {
		at, _ := time.Parse(time.RFC3339, s)
		day, from := d.Local(at)
		_, to := d.Local(at.Add(time.Duration(m.Minutes) * time.Minute))
		l := leaf{At: s, Day: day.Time().Format("2"), From: hr.Text{DE: hr.Clocked(from) + " Uhr", EN: hr.Clocked(from)}.In(lang), To: hr.Clocked(to), Date: d.Moment(s).In(lang)}
		l.Date = l.Date[:strings.LastIndex(l.Date, ",")]
		l.Weekday, _, _ = strings.Cut(l.Date, ",")
		l.Month = hr.MonthName(day).In(lang)
		return l
	}
	x.State, x.With, x.Kind, x.Place, x.Lasts, x.Move, x.Over, x.Wants = m.State, m.Name, m.Kind, m.Place, hr.Lasts(m.Minutes).In(lang), g.Move, m.Over, m.Wants
	if n := []rune(g.Applicant.Phone); len(n) > 4 { // enough to know it by, for who holds the link
		x.Phone = "•••• " + string(n[len(n)-3:])
	}
	if m.State == "set" {
		x.Set = page(m.At)
	}
	for _, s := range m.Still {
		x.Times = append(x.Times, page(s))
	}
	return x
}

func (h *HR) guestPost(r *http.Request, lang string, a hr.Applicant, as func(*hr.Do) *hr.Do) error {
	f := func(k string, n int) string { return cut(strings.TrimSpace(r.PostForm.Get(k)), n) }
	title, words := t("Termin ausgesucht", "Picked a time"), f("words", 600)
	switch {
	case f("none", 9) != "":
		title = t("Andere Zeiten gewünscht", "Asked for other times")
	case f("off", 9) != "":
		title = t("Gespräch abgesagt", "Called the interview off")
	}
	ctx, act := h.stranger(r.Context(), lang, "pickInterview", title)
	act.Lasting = "Das hat der Bewerber selbst entschieden. The applicant decided this."
	_, err := Work(ctx, h, func(d *hr.Do) (none, error) {
		as(d)
		store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
		if at := f("at", 40); at != "" {
			g, how, err := d.PickMeet(a.ID, at, f("phone", 40))
			if err != nil || how == "" {
				return none{}, err
			}
			w := d.Moment(at)
			s := hr.Text{DE: a.Name + ": " + w.DE, EN: a.Name + ": " + w.EN}
			if how == "moved" {
				s = hr.Text{DE: a.Name + " hat verschoben auf " + w.DE, EN: a.Name + " moved it to " + w.EN}
			}
			if err := h.meetSet(d, g.Applicant, s); err != nil {
				return none{}, err
			}
			return none{}, h.confirmMeet(d, g.Applicant, "")
		}
		var g hr.Guest
		var was *hr.Meet
		var err error
		var l hr.Letter
		if f("off", 9) != "" {
			if g, was, err = d.CallOff(a.ID, words); err == nil { // an answer that looks forward to them is out of place now
				err = h.k.Desk.Drop(d.Ctx, ref("applicant", a.ID), answerCard)
			}
			l = hr.Letter{Subject: hr.Text{DE: a.Name + " hat das Gespräch abgesagt", EN: a.Name + " called the interview off"}, Page: "/applicants/" + a.ID, Button: hr.Text{DE: "Zur Bewerbung", EN: "To the application"},
				Body: hr.Text{DE: a.Name + " kommt doch nicht zum Gespräch.", EN: a.Name + " does not come to the interview after all."}}
		} else {
			from, _ := civil.Parse(f("from", 10))
			g, was, err = d.NoneFits(a.ID, hr.Fits{Part: f("part", 20), From: from, Words: words})
			l = hr.Letter{Subject: hr.Text{DE: a.Name + " passt keine der Zeiten", EN: "None of the times fits " + a.Name}, Page: "/applicants/" + a.ID + "?meet=1", Button: hr.Text{DE: "Neue Zeiten ansehen", EN: "See new times"},
				Body: hr.Text{DE: "die Zeiten passen " + a.Name + " leider nicht. Ich habe neue herausgesucht, du musst sie nur noch losschicken.", EN: "the times do not fit " + a.Name + ", sadly. I looked for new ones, you only have to send them."}}
		}
		if err != nil {
			return none{}, err
		}
		if words != "" {
			l.Body = hr.Text{DE: l.Body.DE + "\n\n„" + words + "“", EN: l.Body.EN + "\n\n“" + words + "”"}
		}
		if was != nil { // it stands in two calendars
			if err := h.clearMeet(d, g.Applicant, *was, &l); err != nil {
				return none{}, err
			}
		}
		return none{}, h.tellMeeter(d, a, *g.Meet, g.Meet.State+"-"+strconv.Itoa(g.Meet.Seq), l)
	})
	return err
}

// clearMeet takes a date the applicant gave up out of both calendars: theirs
// by a mail of its own, ours with the letter that tells of it.
func (h *HR) clearMeet(d *hr.Do, a hr.Applicant, was hr.Meet, l *hr.Letter) error {
	lang, at := h.tongueOf(d, a), d.Moment(was.At)
	ours, err := h.meetEntry(d, a, was, d.Lang(), true)
	if err != nil {
		return err
	}
	theirs, err := h.meetEntry(d, a, was, lang, false)
	if err != nil {
		return err
	}
	ours.off, ours.seq, theirs.off, theirs.seq = true, was.Seq+1, true, was.Seq+1
	l.Calendar = ours.ics()
	a.Meet = &was
	s, _ := d.Settings()
	o := mailOut{Subject: words1(lang, "Abgesagt: ", "Called off: ") + at.In(lang), Text: words1(lang, "Hallo "+hr.First(a.Name)+",\n\ndanke, dass du Bescheid gesagt hast. Der Termin am "+at.DE+" fällt aus.\n\nViele Grüße\n", "Hello "+hr.First(a.Name)+",\n\nthank you for telling us. The date on "+at.EN+" is off.\n\nKind regards\n") + cmp.Or(s.Company, h.k.Company(d.Ctx))}
	o.enclose(theirs.ics())
	return h.toGuest(d, a, "meet-off-"+was.ID+"-"+strconv.Itoa(theirs.seq), o)
}
