package ops

import (
	"context"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// family are the big moments: a child, time with it, a day at home for
// someone who needs it, and other hours.
func (h *HR) family() {
	add(h, op.Op{Name: "getFamily", Kind: op.Read, Rare: true, Title: t("Kind, Pflege und Stunden ansehen", "See child, care and hours"),
		About: "What somebody told about a child (when it is due or was born, when the mother does not work around the birth, the last day to ask for parental leave), their parental leave, the first day back, their wishes for other hours and where they stand, and who pays for days at home with a sick child, with the days used this year (sick). Who leads them reads only what they were told. Without a person: the asker's own."},
		func(d *hr.Do, in byPerson) (hr.Family, error) { return d.Family(in.Person) })
	type expecting struct {
		Due  civil.Date `json:"due" jsonschema:"the expected birthday"`
		Role string     `json:"role" jsonschema:"mother: the asker is expecting the child herself; parent: their partner is"`
	}
	add(h, op.Op{Name: "lookAtChild", Kind: op.Read, Rare: true, Title: t("Termine rund um ein Kind ausrechnen", "Work out the dates around a child"),
		About: "What holds for the asker around a child on its way, without telling anybody: the protection before and after the birth, the last day to ask for parental leave, what starts once they tell, and by when that makes sense. Nothing is kept or logged. Use it whenever somebody only wants to know, and say that it stays between you."},
		func(d *hr.Do, in expecting) (hr.ChildLook, error) { return d.LookAtChild(in.Due, in.Role) })
	add(h, op.Op{Name: "tellChild", Kind: op.Write, Rare: true, Title: t("Von einem Kind erzählt", "Told of a child"), Does: t("Von einem Kind erzählen", "Tell of a child"),
		About: "Somebody says that they are having a child, or that the expected day changed. Only when they told it by themselves and want it known here; who only asks for dates gets lookAtChild. Never ask whether someone is pregnant. Be glad with them. It needs the expected day and whether they are having it themselves (role mother) or their partner (parent). Who looks after people learns of it, everyone else does not; ask once whether who leads them may know, and leave leadKnows out if they do not say. Answers with rests (when a mother does not work around the birth), parentalBy (the last day to ask for parental leave from the first possible day on) and, for a day that changed, says and before."},
		func(d *hr.Do, in hr.TellChild) (hr.Told, error) {
			quietly(d, in.Person)
			x, err := d.TellChild(in)
			if err != nil {
				return x, err
			}
			return x, h.tellNews(d, x)
		})
	add(h, op.Op{Name: "childBorn", Kind: op.Write, Rare: true, Title: t("Eine Geburt eingetragen", "Entered a birth"), Does: t("Eine Geburt eintragen", "Enter a birth"),
		About: "The child is here: moves the protection and the parental leave to the real birthday. Congratulate them warmly and briefly. For twins, a child that came early or has a disability longer gives twelve weeks after the birth; offer it without asking which."},
		func(d *hr.Do, in hr.Birth) (hr.Told, error) {
			quietly(d, in.Person)
			x, err := d.ChildBorn(in)
			if err != nil || !x.News {
				return x, err
			}
			p, _, err := d.Lead(x.Person)
			if err != nil {
				return x, err
			}
			by := t("Nichts eilt. Den Rest sage ich dir, wenn es so weit ist.", "Nothing is urgent. I tell you the rest when it is time.")
			if x.Role == "mother" {
				by = t("Der Mutterschutz geht bis zum "+hr.Long(x.Rests.To).DE+". Das Lohnbüro braucht das Datum, die Mail ist vorbereitet.", "The protection goes until "+hr.Long(x.Rests.To).EN+". The payroll office needs the date, the mail is ready.")
			}
			return x, h.toHR(d, "born-"+x.ID, "/people/"+p.ID, t("Gute Nachrichten von "+hr.First(p.Name), "Good news from "+hr.First(p.Name)), t("das Kind von "+p.Name+" ist am "+hr.Long(x.Born).DE+" zur Welt gekommen. "+by.De, p.Name+" had the child on "+hr.Long(x.Born).EN+". "+by.En))
		})
	add(h, op.Op{Name: "childLost", Kind: op.Write, Rare: true, Title: t("Etwas zurückgenommen", "Took something back"), Does: t("Etwas zurücknehmen", "Take something back"),
		About: "Somebody lost their child, during the pregnancy or after the birth. Say that you are sorry, in one or two quiet sentences, no more. Ask nothing: not when, not how, not which week. Call this at once: it takes back everything that was prepared, and gives a woman the time at home the law has for her, without a doctor's note (rest: her last day of it; none: a doctor can sign her off, a word is enough). Do not say week numbers or rules. If leadKnew, offer to tell who leads them, so that nobody asks (tellLead). works only if she says by herself that she would rather work."},
		func(d *hr.Do, in hr.Loss) (hr.Quiet, error) {
			quietly(d, in.Person)
			q, err := d.ChildLost(in)
			if err != nil {
				return q, err
			}
			return q, h.tellLoss(d, q, in)
		})
	add(h, op.Op{Name: "lookAtParentalLeave", Kind: op.Read, Rare: true, Title: t("Elternzeit ausrechnen", "Work out parental leave"),
		About: "Answers what parental leave between certain days comes to, without entering it: from which day it holds for certain (holds, later than from when it was asked for too late), the best days to ask for it (best: sooner, they are not protected from a notice yet), to which day the answer binds, and the first day back. Say what stands in says."},
		func(d *hr.Do, in hr.ParentalAsk) (hr.ParentalLook, error) { return d.LookAtParental(in) })
	add(h, op.Op{Name: "takeParentalLeave", Kind: op.Reach, Rare: true, Title: t("Elternzeit genommen", "Took parental leave"), Does: t("Elternzeit nehmen", "Take parental leave"),
		About: "Enters parental leave. It is a right, nobody has to agree; the certificate is drafted at once. A child still on its way has to be told of first (tellChild). The part before holds, and a fourth section, waits for a yes (wishes). Look with lookAtParentalLeave first and say what it answers. Before the best days to ask, their yes can be for the first of them (acceptProposal with at); refuse nobody who wants it now. For fewer hours instead of being away use askHours, to come back sooner or later moveReturn."},
		func(d *hr.Do, in hr.ParentalAsk) (hr.ParentalLook, error) {
			quietly(d, in.Person)
			if l, err := d.LookAtParental(in); err == nil {
				for _, x := range l.Says { // before their yes
					mind(d, x)
				}
			}
			x, err := d.TakeParental(in)
			if err != nil {
				return x, err
			}
			return x, h.tellParental(d, in.Person, x)
		}, op.Card(func(ctx context.Context, in hr.ParentalAsk) (string, string) {
			var de, en []string
			_, err := Look(ctx, h, func(d *hr.Do) (hr.ParentalLook, error) {
				x, err := d.LookAtParental(in)
				for _, s := range x.Sections {
					at := d.Stretch(s.From, s.To)
					de, en = append(de, at.DE), append(en, at.EN)
				}
				return x, err
			})
			if err != nil || len(de) == 0 {
				return "", ""
			}
			// It binds for two years (section 16 (1) BEEG), so a person says it.
			return t("Elternzeit nehmen: "+strings.Join(de, ", "), "Take parental leave: "+strings.Join(en, ", ")).In(who.From(ctx).Lang), ""
		}))
	type back struct {
		Person string     `json:"person,omitempty"`
		Back   civil.Date `json:"back" jsonschema:"the first day they would like to work again"`
	}
	add(h, op.Op{Name: "moveReturn", Kind: op.Write, Rare: true, Title: t("Um einen anderen ersten Tag gebeten", "Asked for another first day back"), Does: t("Um einen anderen ersten Tag bitten", "Ask for another first day back"),
		About: "Asks to come back from parental leave sooner or later than agreed. It needs a yes from who looks after people."},
		func(d *hr.Do, in back) (hr.Wish, error) {
			quietly(d, in.Person)
			w, err := d.MoveReturn(in.Person, in.Back)
			if err != nil {
				return w, err
			}
			return w, h.tellWish(d, w)
		})
	add(h, op.Op{Name: "sickChild", Kind: op.Write, Title: t("Kind krank gemeldet", "Told of a sick child"), Does: t("Kind krank melden", "Tell of a sick child"),
		About: "Somebody stays at home because their child is sick. Enter it at once, wish the child well, do not ask what it has. Days they are off anyway are left out, and says tells which. Answers to when the company pays (paidTo; from then on the health insurer does), and who pays and the days used this year (year.says). Whether such days are paid is answered by getFamily (sick.says) without entering anything."},
		func(d *hr.Do, in hr.SickChild) (hr.AtHome, error) {
			quietly(d, in.Person)
			a, err := d.SickChild(in)
			if err != nil {
				return a, err
			}
			for _, x := range append([]hr.Absence{a.Absence}, a.More...) {
				if err := h.tellAway(d, x); err != nil {
					return a, err
				}
			}
			return a, nil
		})
	add(h, op.Op{Name: "careForRelative", Kind: op.Write, Rare: true, Title: t("Zeit für die Pflege genommen", "Took time for care"), Does: t("Zeit für die Pflege nehmen", "Take time for care"),
		About: "Somebody needs time for a close relative who needs care or is dying. Up to ten working days at once, without a yes; a longer time is a right in larger companies and a wish in small ones (wish: it waits for an answer). Do not ask what happened. The care insurer of the relative pays an allowance for the ten days when they apply for it."},
		func(d *hr.Do, in hr.Care) (hr.AtHome, error) {
			quietly(d, in.Person)
			a, err := d.CareFor(in)
			if err != nil {
				return a, err
			}
			if a.Wish != nil {
				if err := h.tellWish(d, *a.Wish); err != nil {
					return a, err
				}
			}
			if a.State != "yes" {
				return a, nil
			}
			return a, h.tellAway(d, a.Absence)
		})
	add(h, op.Op{Name: "lookAtHours", Kind: op.Read, Rare: true, Title: t("Andere Stunden ausrechnen", "Work out other hours"),
		About: "Answers what other working hours would mean, fewer or more, for good or for a time, without asking for them: whether it is a right or only a wish (says), a wish that waits already (open: takeWishBack comes first), from when it is certain, until when an answer is due, and pay and leave before and after."},
		func(d *hr.Do, in hr.Hours) (hr.HoursLook, error) { return d.LookAtHours(in) })
	add(h, op.Op{Name: "askHours", Kind: op.Write, Rare: true, Title: t("Andere Stunden gewünscht", "Asked for other hours"), Does: t("Andere Stunden wünschen", "Ask for other hours"),
		About: "Asks for other working hours, such as 30 hours from March on with Fridays off (then give week), also part-time during parental leave. The app finds the right behind it and lays it before who decides, with the last day for an answer. Say what says in lookAtHours answered."},
		func(d *hr.Do, in hr.Hours) (hr.Wish, error) {
			quietly(d, in.Person)
			w, err := d.AskHours(in)
			if err != nil {
				return w, err
			}
			return w, h.tellWish(d, w)
		})
	type decide struct {
		ID     string `json:"id" jsonschema:"the wish's id"`
		Yes    bool   `json:"yes"`
		Answer string `json:"answer,omitempty" jsonschema:"a word to the person; a no needs the reason, best with another suggestion"`
	}
	add(h, op.Op{Name: "decideWish", Kind: op.Write, Rare: true, Decides: true, Title: t("Einen Wunsch beantwortet", "Answered a wish"), Does: t("Einen Wunsch beantworten", "Answer a wish"),
		About: "Says yes or no to a wish for other hours, parental leave or care that waits for an answer. A yes changes the terms from that day on and drafts the change of the contract. Only when they said which."},
		func(d *hr.Do, in decide) (hr.Decision, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Decision{}, err
			}
			x, err := d.DecideWish(in.ID, in.Yes, in.Answer)
			if err != nil {
				return x, err
			}
			quietly(d, x.Person)
			name := d.Name(x.Person)
			if err := agreed(d, in.Yes, t(name+", "+x.Says.DE+": zusagen", "Say yes to "+name+": "+x.Says.EN), t(name+", "+x.Says.DE+": absagen", "Say no to "+name+": "+x.Says.EN), in.Answer); err != nil {
				return x, err
			}
			return x, h.tellAnswer(d, x.Wish)
		})
	add(h, op.Op{Name: "takeWishBack", Kind: op.Write, Rare: true, Title: t("Einen Wunsch zurückgenommen", "Took a wish back"), Does: t("Einen Wunsch zurücknehmen", "Take a wish back"),
		About: "Takes one's own wish back while nobody has answered it."},
		func(d *hr.Do, in byID) (hr.Wish, error) {
			w, err := d.TakeWishBack(in.ID)
			quietly(d, w.Person)
			return w, err
		})
	type letter struct {
		Person string `json:"person"`
		Which  string `json:"which" jsonschema:"authority: the notice to the state's authority that a pregnant woman works here; talk: the letter to her with what holds now and the offer of a talk; certificate: of a parental leave"`
		Office string `json:"office,omitempty" jsonschema:"for authority, the name of the one that looks after the company's town, when getPaper names several"`
	}
	add(h, op.Op{Name: "draftFamilyLetter", Kind: op.Write, Rare: true, Title: t("Brief entworfen", "Drafted a letter"), Does: t("Brief entwerfen", "Draft a letter"),
		About: "Drafts a letter the company owes around a child. It stays a draft; the one to the authority is entered in the state's form or printed, by hand. getPaper says where (safety)."},
		func(d *hr.Do, in letter) (hr.Paper, error) {
			quietly(d, in.Person)
			p, err := d.FamilyLetter(in.Person, in.Which, in.Office)
			return h.placed(p), err
		})
	add(h, op.Op{Name: "tellPayrollOfChild", Kind: op.Reach, Rare: true, Title: t("Dem Lohnbüro Bescheid gesagt", "Told the payroll office"), Does: t("Dem Lohnbüro Bescheid sagen", "Tell the payroll office"), Lasting: t("Das Lohnbüro hat die Mail schon.", "The payroll office has the mail already.").Both(),
		About: "Writes to the payroll office from when to when someone is protected around a birth, so that it works out the top-up and gets it refunded by the health insurer."},
		func(d *hr.Do, in byPerson) (told, error) {
			quietly(d, in.Person)
			return h.tellPayrollOfChild(d, in.Person)
		}, op.Card(func(ctx context.Context, in byPerson) (string, string) {
			n, err := Look(ctx, h, func(d *hr.Do) (string, error) {
				if !d.By.HR {
					return "", nil // it says no, and not whose child it is about
				}
				return d.Name(in.Person), nil
			})
			if err != nil || n == "" {
				return "", ""
			}
			to := h.adviser(ctx)
			return t("Dem Lohnbüro die Schutzzeit von "+n+" melden, an "+to, "Tell the payroll office of the protected time of "+n+", at "+to).In(who.From(ctx).Lang), ref("person", in.Person)
		}))
}

// quietly names the person for the log without their id: every open page hears
// which tables a change touched and whom it was about.
func quietly(d *hr.Do, id string) { store.Note(d.Ctx, "", d.Name(d.Or(id))) }

// toHR writes to everyone who looks after people but the asker. A subject
// never says what it is about: it stands on lock screens and in logs.
func (h *HR) toHR(d *hr.Do, key, page string, subject, text words.T) error {
	l, err := d.HRPeople()
	if err != nil {
		return err
	}
	s, err := d.Settings()
	if err != nil {
		return err
	}
	for _, p := range l {
		if p.ID == d.By.ID {
			continue
		}
		if err := h.letter(d, key+"-"+p.ID, s.Lang, hr.Letter{To: p, Page: page, Button: hr.Text{DE: "Ansehen", EN: "Have a look"}, Subject: hr.Text{DE: subject.De, EN: subject.En},
			Body: hr.Text{DE: "Hallo " + hr.First(p.Name) + ",\n\n" + text.De, EN: "Hello " + hr.First(p.Name) + ",\n\n" + text.En}}); err != nil {
			return err
		}
	}
	return nil
}

// toLead writes to who leads someone, unless they did it themselves.
func (h *HR) toLead(d *hr.Do, person, key, page string, subject, text func(p, lead hr.Person) words.T) error {
	p, lead, err := d.Lead(person)
	if err != nil || lead.ID == "" || lead.ID == d.By.ID {
		return err
	}
	s, err := d.Settings()
	if err != nil {
		return err
	}
	a, b := subject(p, lead), text(p, lead)
	return h.letter(d, key, s.Lang, hr.Letter{To: lead, Page: page, Button: hr.Text{DE: "Ansehen", EN: "Have a look"}, Subject: hr.Text{DE: a.De, EN: a.En},
		Body: hr.Text{DE: "Hallo " + hr.First(lead.Name) + ",\n\n" + b.De, EN: "Hello " + hr.First(lead.Name) + ",\n\n" + b.En}})
}

func (h *HR) tellNews(d *hr.Do, x hr.Told) error {
	p, lead, err := d.Lead(x.Person)
	if err != nil {
		return err
	}
	name := hr.First(p.Name)
	if x.News {
		quiet := t("Außer dir weiß es hier niemand. Bitte behalte es für dich, bis "+name+" es selbst erzählt.", "Nobody here knows but you. Please keep it to yourself until "+name+" tells it.")
		if x.LeadKnows && lead.ID != "" {
			quiet = t("Auch "+hr.First(lead.Name)+" weiß Bescheid, sonst niemand.", hr.First(lead.Name)+" knows too, nobody else.")
		}
		text := t(p.Name+" bekommt ein Kind, voraussichtlich am "+hr.Long(x.Due).DE+". "+quiet.De, p.Name+" is having a child, expected on "+hr.Long(x.Due).EN+". "+quiet.En)
		if x.Role == "mother" {
			text.De += "\n\nVom " + hr.Long(x.Rests.From).DE + " bis " + hr.Long(x.Rests.To).DE + " ist " + name + " im Mutterschutz. Zwei Dinge sind jetzt gleich dran: der Behörde Bescheid sagen und den Arbeitsplatz prüfen. Beide Briefe sind fertig, du musst sie nur ansehen."
			text.En += "\n\nFrom " + hr.Long(x.Rests.From).EN + " to " + hr.Long(x.Rests.To).EN + " " + name + " is protected and does not work. Two things are up at once: telling the authority and checking the workplace. Both letters are ready, you only need to look at them."
		}
		if err := h.toHR(d, "child-"+x.ID, "/", t("Vertraulich: Nachricht von "+name, "In confidence: a word from "+name), text); err != nil {
			return err
		}
	}
	if !x.ToLead {
		return nil
	}
	return h.toLead(d, x.Person, "child-lead-"+x.ID, "/people/"+p.ID, func(p, _ hr.Person) words.T {
		return t(name+" möchte, dass du etwas weißt", name+" wants you to know something")
	}, func(p, _ hr.Person) words.T {
		out := t(name+" möchte, dass du es weißt: Um den "+hr.Long(x.Due).DE+" kommt ein Kind. Bitte behalte es für dich.", name+" wants you to know: a child is coming around "+hr.Long(x.Due).EN+". Please keep it to yourself.")
		if x.Role == "mother" {
			out.De += "\n\nAb dem " + hr.Long(x.Rests.From).DE + " ist " + name + " zu Hause. Bis dahin gilt: höchstens achteinhalb Stunden am Tag, nicht vor 6 und nicht nach 20 Uhr, nicht am Sonntag, nichts Schweres heben."
			out.En += "\n\nFrom " + hr.Long(x.Rests.From).EN + " on " + name + " is at home. Until then: eight and a half hours a day at most, not before 6 and not after 20:00, not on Sundays, no heavy lifting."
		}
		return out
	})
}

// tellLoss says as little as it can to as few as it can.
func (h *HR) tellLoss(d *hr.Do, q hr.Quiet, in hr.Loss) error {
	p, _, err := d.Lead(q.Person)
	if err != nil {
		return err
	}
	name := hr.First(p.Name)
	if in.TellLead {
		return h.toLead(d, p.ID, "quiet-lead-"+p.ID, "", func(hr.Person, hr.Person) words.T { return t("Eine Bitte wegen "+name, "A word about "+name) }, func(hr.Person, hr.Person) words.T {
			out := t(name+" hat das Kind verloren. Bitte frag nicht danach und sag es nicht weiter. Wenn "+name+" darüber reden möchte, wirst du es merken.", name+" has lost the child. Please do not ask about it and do not pass it on. If "+name+" wants to talk about it, you will notice.")
			if !q.Rest.IsZero() {
				out.De += "\n\n" + name + " ist bis zum " + hr.Long(q.Rest).DE + " zu Hause."
				out.En += "\n\n" + name + " is at home until " + hr.Long(q.Rest).EN + "."
			}
			return out
		})
	}
	if !q.Cancelled || in.Works {
		return nil
	}
	text := t(p.Name+" hat das Kind verloren. Alles, was vorbereitet war, habe ich zurückgenommen.", p.Name+" has lost the child. I took back everything that was prepared.")
	if !q.Rest.IsZero() {
		text.De += " " + name + " ist bis zum " + hr.Long(q.Rest).DE + " zu Hause, mit vollem Gehalt und ohne Krankschreibung."
		text.En += " " + name + " is at home until " + hr.Long(q.Rest).EN + ", with full pay and without a doctor's note."
	}
	text.De += "\n\nBitte sprich " + name + " nicht darauf an und sag es niemandem weiter. Wenn " + name + " reden möchte, hör einfach zu."
	text.En += "\n\nPlease do not bring it up with " + name + " and do not pass it on. If " + name + " wants to talk, just listen."
	return h.toHR(d, "quiet-"+p.ID, "", t("Bitte vertraulich: "+name, "In confidence: "+name), text)
}

func (h *HR) tellParental(d *hr.Do, person string, x hr.ParentalLook) error {
	p, _, err := d.Lead(d.Or(person))
	if err != nil {
		return err
	}
	de, en := []string{}, []string{}
	for _, s := range x.Sections {
		at := d.Stretch(s.From, s.To)
		de, en = append(de, at.DE), append(en, at.EN)
	}
	when := t(strings.Join(de, " und "), strings.Join(en, " and "))
	text := t(p.Name+" nimmt Elternzeit, "+hr.NoStop(when.De)+". Zustimmen muss niemand, die Bescheinigung ist fertig.", p.Name+" takes parental leave "+when.En+". Nobody has to agree, the certificate is ready.")
	if len(x.Wishes) > 0 {
		text.De += "\n\nFür einen Teil davon braucht es euer Ja. Was ich empfehle, steht dabei."
		text.En += "\n\nPart of it needs your yes. What I recommend is next to it."
	}
	key := "parental-" + p.ID + "-" + d.Now.Format("20060102150405")
	if err := h.toHR(d, key, "/", t(hr.First(p.Name)+" plant Zeit zu Hause", hr.First(p.Name)+" plans time at home"), text); err != nil {
		return err
	}
	return h.toLead(d, p.ID, key+"-lead", "/", func(p, _ hr.Person) words.T {
		return t(hr.First(p.Name)+" ist länger nicht da", hr.First(p.Name)+" will be away for longer")
	}, func(p, _ hr.Person) words.T {
		return t(p.Name+" ist "+when.De+" nicht da. Wie ihr die Zeit überbrückt, habe ich dir aufgeschrieben.", p.Name+" is away "+when.En+". I wrote down how to bridge the time.")
	})
}

// tellAway says that someone is away, and not why.
func (h *HR) tellAway(d *hr.Do, a hr.Absence) error {
	at := d.Stretch(a.First, a.Last)
	return h.toLead(d, a.Person, "away-"+a.ID+"-"+a.Last.String(), "/team", func(p, _ hr.Person) words.T {
		return t(hr.First(p.Name)+" ist "+at.DE+" nicht da", hr.First(p.Name)+" is away "+at.EN)
	}, func(p, _ hr.Person) words.T {
		return t(p.Name+" kann "+at.DE+" nicht kommen. Es ist kurzfristig und ließ sich nicht anders legen.", p.Name+" cannot come "+at.EN+". It is short notice and could not be helped.")
	})
}

// tellCure says to who leads them only that they are away, and to who looks
// after people that there is an approval to be shown (section 9 (2) EntgFG).
func (h *HR) tellCure(d *hr.Do, a hr.Absence) error {
	at, key := d.Stretch(a.First, a.Last), "cure-"+a.ID+"-"+a.First.String()+"-"+a.Last.String()
	p, _, err := d.Lead(a.Person)
	if err != nil {
		return err
	}
	name := hr.First(p.Name)
	if err := h.toHR(d, key, "/people/"+p.ID, t("Vertraulich: Nachricht von "+name, "In confidence: a word from "+name),
		t(p.Name+" ist "+at.DE+" zur Kur oder Reha. Sie ist bewilligt. Lass dir die Bewilligung zeigen, aufheben musst du sie nicht. Das Gehalt läuft wie bei einer Krankmeldung weiter, das Lohnbüro liest es mit dem Monat. Alle anderen sehen nur, dass "+name+" nicht da ist.",
			p.Name+" goes to a cure or rehab "+at.EN+". It is approved. Have the approval shown to you, you do not have to keep it. Pay goes on as with a sick note, the payroll office reads it with the month. Everyone else only sees that "+name+" is away.")); err != nil {
		return err
	}
	return h.toLead(d, p.ID, key+"-lead", "/team", func(p, _ hr.Person) words.T {
		return t(name+" ist "+at.DE+" nicht da", name+" is away "+at.EN)
	}, func(p, _ hr.Person) words.T {
		return t(p.Name+" ist "+at.DE+" nicht da. Das steht fest, du musst nichts entscheiden. Schichten in der Zeit sind frei, du kannst sie neu besetzen.", p.Name+" is away "+at.EN+". It is settled, there is nothing for you to decide. Shifts in that time are open, you can fill them anew.")
	})
}

// tellWish tells who decides that a wish is there.
func (h *HR) tellWish(d *hr.Do, w hr.Wish) error {
	line, by := w.Says, hr.Long(w.AnswerBy)
	subject := func(p, _ hr.Person) words.T {
		return t(hr.First(p.Name)+" hat einen Wunsch", hr.First(p.Name)+" has a wish")
	}
	text := func(p, _ hr.Person) words.T {
		return t(p.Name+" möchte "+line.DE+". Eine Antwort ist bis zum "+by.DE+" fällig. Was dafür und dagegen spricht und was ich empfehle, steht dabei.", p.Name+" would like "+line.EN+". An answer is due by "+by.EN+". What speaks for and against it and what I recommend is next to it.")
	}
	p, lead, err := d.Lead(w.Person)
	if err != nil {
		return err
	}
	if lead.ID != "" && w.Kind == "hours" && !strings.HasPrefix(w.Rule, "beeg") {
		return h.toLead(d, p.ID, "wish-"+w.ID, "/", subject, text)
	}
	return h.toHR(d, "wish-"+w.ID, "/", subject(p, lead), text(p, lead))
}

func (h *HR) tellAnswer(d *hr.Do, w hr.Wish) error {
	p, _, err := d.Lead(w.Person)
	if err != nil || p.ID == d.By.ID {
		return err
	}
	s, err := d.Settings()
	if err != nil {
		return err
	}
	line, name := w.Says, hr.First(p.Name)
	l := hr.Letter{To: p, Page: "/leave", Button: hr.Text{DE: "Ansehen", EN: "Have a look"}, Subject: hr.Text{DE: "Ja zu deinem Wunsch", EN: "Yes to your wish"},
		Body: hr.Text{DE: "Hallo " + name + ",\n\ndu hast gefragt: " + line.DE + ". " + d.By.Name + " sagt Ja.", EN: "Hello " + name + ",\n\nyou asked for: " + line.EN + ". " + d.By.Name + " says yes."}}
	if w.State == "yes" && w.Week != nil {
		l.Body.DE += " Die Änderung bekommst du noch schriftlich."
		l.Body.EN += " You will get the change in writing."
	}
	if w.State == "no" {
		l.Subject = hr.Text{DE: "Zu deinem Wunsch", EN: "About your wish"}
		l.Body = hr.Text{DE: "Hallo " + name + ",\n\ndu hast gefragt: " + line.DE + ". Das geht leider nicht. " + d.By.Name + " schreibt:", EN: "Hello " + name + ",\n\nyou asked for: " + line.EN + ". It does not work, sadly. " + d.By.Name + " writes:"}
	}
	if w.Answer != "" {
		l.Body.DE += "\n\n" + w.Answer
		l.Body.EN += "\n\n" + w.Answer
	}
	return h.letter(d, "answer-"+w.ID, s.Lang, l)
}

// tellPayrollOfChild asks the payroll office for the top-up of the maternity
// pay and its refund.
func (h *HR) tellPayrollOfChild(d *hr.Do, person string) (told, error) {
	lines, steps, err := d.ChildSheet(person)
	if err != nil {
		return told{}, err
	}
	s, err := d.Settings()
	if err != nil {
		return told{}, err
	}
	if s.Adviser == "" {
		return told{}, fault.New(409, "no-adviser", "Ich weiß noch nicht, wer euren Lohn abrechnet. | Es ist keine Mailadresse dafür eingetragen. | Trag sie in den Einstellungen ein, dann schicke ich alles dorthin.",
			"I do not know yet who runs your payroll. | There is no mail address for it. | Enter it in the settings and I send everything there.").Then("namePayroll")
	}
	if err := h.canMail(d.Ctx); err != nil {
		return told{}, err
	}
	text := t("Guten Tag,\n\nbitte berücksichtigen Sie in der Lohnabrechnung:\n"+lines.DE+"\n\nBitte rechnen Sie den Zuschuss zum Mutterschaftsgeld aus und beantragen Sie die Erstattung bei der Krankenkasse (Umlage U2).\n\nVielen Dank\n"+d.By.Name,
		"Hello,\n\nplease take this into the payroll:\n"+lines.EN+"\n\nPlease work out the top-up of the maternity pay and claim its refund from the health insurer (levy U2).\n\nThank you\n"+d.By.Name)
	body := text.In(s.Lang)
	if s.Company != "" {
		body += "\n" + s.Company
	}
	if err := h.post(d, "payroll-child-"+person+"-"+d.Now.Format("20060102150405"), mailOut{To: s.Adviser, Subject: t("Für die Lohnabrechnung: ", "For the payroll: ").In(s.Lang) + d.Name(person), Text: body}); err != nil {
		return told{}, err
	}
	return told{To: s.Adviser}, d.StepsDone(person, steps...)
}
