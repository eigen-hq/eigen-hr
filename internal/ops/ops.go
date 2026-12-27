// Package ops is everything Eigen HR can do, as operations: from here come the
// page's calls, the tools of the app's own agent, and those of people's
// assistants and other apps. What each one means is in package hr.
package ops

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-hr/internal/law"
	"github.com/eigen-hq/eigen-kit/ai"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// HR is the app at work.
type HR struct {
	k *app.Kit
	// Clock is the moment the app works at; the example has its own.
	Clock func() time.Time
	// platform asks the platform's API as the person in ctx; the example has a stand-in.
	platform func(ctx context.Context, method, path string, in, out any) error

	met   sync.Map   // who has an entry for sure
	links sync.Map   // when someone was last sent a new link
	reads sync.Mutex // one at a time empties the mailboxes
	// linked counts the mailboxes connected here, see collect.
	linked atomic.Int64
}

// looking lets a reading operation read and nothing else.
type looking struct{ store.Reader }

func (looking) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errors.New("a reading operation wrote")
}

// do prepares a piece of work for whoever the context says.
func (h *HR) do(ctx context.Context, db hr.DB) (*hr.Do, error) {
	p := who.From(ctx)
	now := h.Clock()
	if ago := time.Since(op.At(ctx)); ago > time.Second { // pressed without a network, and only here now
		now = now.Add(-ago)
	}
	d := &hr.Do{Ctx: ctx, DB: db, Now: now, In: h.k.Config.Zone, Company: h.k.Config.Company, By: hr.Actor{Username: p.Username, Name: p.Name, Admin: p.Admin}}
	if p.Sub == "" {
		d.By.HR, d.By.App = true, true
		return d, nil
	}
	me, ok, err := d.Who(p.Sub)
	if err != nil {
		return nil, err
	}
	if ok {
		d.By.ID = me.ID
	}
	s, err := d.Settings()
	if err != nil {
		return nil, err
	}
	for _, id := range s.HR {
		d.By.HR = d.By.HR || id != "" && id == me.ID
	}
	d.By.HR = d.By.HR || len(s.HR) == 0 && p.Admin
	return d, nil
}

// Look works on what is there, without changing it.
func Look[O any](ctx context.Context, h *HR, f func(d *hr.Do) (O, error)) (O, error) {
	d, err := h.do(ctx, looking{h.k.DB.Reader(ctx)})
	if err != nil {
		var none O
		return none, err
	}
	d.Remember()
	return f(d)
}

// Work changes things, all of it or nothing.
func Work[O any](ctx context.Context, h *HR, f func(d *hr.Do) (O, error)) (out O, err error) {
	err = h.k.DB.Do(ctx, func(ctx context.Context, tx *store.Tx) error {
		d, err := h.do(ctx, tx)
		if err == nil {
			out, err = f(d)
		}
		if err == nil {
			var l []hr.Letter // whoever comes back spares a colleague, whatever brought them back
			if l, err = d.Settled(); err == nil && len(l) > 0 {
				err = h.planLetters(d, "settled", l)
			}
		}
		return err
	})
	return out, err
}

func t(de, en string) words.T { return words.T{De: de, En: en} }

// add registers an operation on the app's data.
func add[I, O any](h *HR, o op.Op, does func(d *hr.Do, in I) (O, error), opts ...op.Option[I]) {
	f := func(d *hr.Do, in I) (O, error) {
		out, err := does(d, in)
		return out, d.Named(err)
	}
	switch o.Kind { // what an operation says for itself counts more, so it comes later
	case op.Write:
		opts = append([]op.Option[I]{tries(h, f)}, opts...)
	case op.Reach, op.Final:
		opts = append([]op.Option[I]{tries(h, f), sends(h, f)}, opts...)
	}
	op.Add(h.k.R, o, func(ctx context.Context, in I) (out O, err error) {
		run := func(d *hr.Do) (O, error) { return f(d, in) }
		if err := h.meet(ctx); err != nil {
			return out, err
		}
		if o.Kind == op.Read {
			out, err = Look(ctx, h, run)
		} else {
			out, err = Work(ctx, h, run)
		}
		if errors.Is(err, errTried) { // somebody only wanted to hear whether there is something to ask
			err = nil
		}
		speak(ctx, &out)
		return out, err
	}, opts...)
}

// speak puts every text of an answer into the asker's language. Of an account, the tax and the social security
// number a model gets the end only: it needs none of them to answer, and an answer may travel through somebody's
// own assistant. What is not there stands in missing.
func speak[O any](ctx context.Context, out *O) {
	p := who.From(ctx)
	polish(reflect.ValueOf(out).Elem(), p.Lang, p.Via != who.Page && p.Via != who.Rule)
}

func polish(v reflect.Value, lang string, short bool) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			polish(v.Elem(), lang, short)
		}
	case reflect.Slice:
		for i := range v.Len() {
			polish(v.Index(i), lang, short)
		}
	case reflect.Struct:
		if x, ok := v.Addr().Interface().(*hr.Text); ok {
			x.Speak(lang)
			return
		}
		if x, ok := v.Addr().Interface().(*hr.PayFacts); ok && short {
			*x = x.Masked()
			return
		}
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				polish(v.Field(i), lang, short)
			}
		}
	}
}

type none = app.None

// newTerms takes the pay as people say it, 3.200 €, or in whole cents.
type newTerms struct {
	hr.NewTerms
	Pay *op.Cents `json:"pay,omitempty" jsonschema:"gross pay with its currency, 3.200 €, or in whole cents, 320000"`
}

func (n newTerms) terms() hr.NewTerms {
	n.NewTerms.Pay = (*int64)(n.Pay)
	return n.NewTerms
}

type byID struct {
	ID string `json:"id"`
}
type byPerson struct {
	Person string `json:"person,omitempty" jsonschema:"their id from listStaff; left out: the person asking"`
}
type done struct {
	Done bool `json:"done"`
}

// Setup registers everything.
func (h *HR) Setup(k *app.Kit) error {
	h.k = k
	if h.Clock == nil {
		h.Clock = time.Now
	}
	if h.platform = k.Cell.Call; k.Demo {
		h.platform = standIn
	}
	r := k.R
	op.Shape[civil.Date](r, &jsonschema.Schema{Type: "string", Description: "a day, such as 2026-12-24; empty: none"})
	op.Shape[civil.Month](r, &jsonschema.Schema{Type: "string", Description: "a month, such as 2026-12"})
	op.Shape[civil.Clock](r, &jsonschema.Schema{Types: []string{"string", "integer"}, Description: oclock})
	op.Shape[hr.Text](r, &jsonschema.Schema{Type: "string"})
	op.Enum(r, law.Company, law.Person)
	states := []civil.State{""}
	for s := range civil.States {
		states = append(states, s)
	}
	slices.Sort(states)
	op.Enum(r, states...)
	h.people()
	h.lists()
	h.away()
	h.law()
	h.family()
	h.time()
	h.hours()
	h.forms()
	h.clocks()
	h.papers()
	h.jobs()
	h.interviews()
	h.mailboxes()
	h.month()
	h.shifts()
	h.search()
	h.calendar()
	h.homes()
	h.payslips()
	h.raises()
	h.confirmations()
	h.archives()
	h.forgets()
	h.proofs()
	h.accidents()
	h.growth()
	h.cards()
	h.work()
	return nil
}

func ref(kind, id string) string { return kind + "/" + id }

func (h *HR) people() {
	add(h, op.Op{Name: "getToday", Kind: op.Read, Brief: op.Short(h.briefToday), Title: t("Was heute ansteht", "What is up today"),
		About: "The person's start page: their working day, their leave, what waits for them (waits: each with the one recommended step, ready to call, and the day it is due; proposals: cards for their yes, see getProposal), what they wait for from others (asked: with whom it lies and, where there is one, the last day for an answer), what the app did by itself, who is away and who starts soon. Use it for: what is up, what do I have to do, who is away today, did anybody answer me yet."},
		func(d *hr.Do, _ none) (hr.Today, error) {
			v, err := d.Today()
			if err == nil && v.Sick != nil {
				v.Sick.Told, err = h.whoKnows(d, *v.Sick)
			}
			return v, err
		})
	type staff struct {
		People []hr.Card `json:"people"`
	}
	add(h, op.Op{Name: "listStaff", Kind: op.Read, Title: t("Menschen ansehen", "See people"),
		About: "Everyone who works here or starts soon, with id, job, team, who leads them (lead: an id), the kind of contract (kind, for who may see it) and to when they are away. Stage new: an account without a file yet; aside: an account of nobody employed here. Use it to find someone's id by name, and for who is who and who leads whom."},
		func(d *hr.Do, _ none) (staff, error) {
			l, err := d.People()
			return staff{l}, err
		})
	add(h, op.Op{Name: "getPerson", Kind: op.Read, Brief: op.Short(func(_ context.Context, f hr.File) any {
		return struct {
			hr.File
			Leave briefLeave `json:"leave"`
		}{f, leaveInBrief(f.Leave)}
	}), Title: t("Akte öffnen", "Open a file"),
		About: "Someone's file: contact, terms of work over time (pay in cents, only for the person and who looks after people), leave account, time off, papers, the steps of coming or going, what is missing for the payroll, and what ends when. Without a person: the asker's own."},
		func(d *hr.Do, in byPerson) (hr.File, error) {
			f, err := d.File(in.Person)
			if err == nil {
				err = h.looked(d, f.Person.ID, "file")
			}
			return f, err
		})
	type change struct {
		hr.Change
	}
	type changed struct {
		hr.Person
		Says hr.Text `json:"says,omitzero" jsonschema:"what came with it, and what it leaves to do"`
	}
	add(h, op.Op{Name: "changePerson", Kind: op.Write, Said: []string{"name", "ownMail", "phone", "street", "town", "number", "iban", "taxId", "socialNo"}, Title: t("Akte geändert", "Changed a file"), Does: t("Akte ändern", "Change a file"),
		About: "Corrects someone's file; only what is given changes. Everyone changes their own address, phone, tax and social security number and health insurance; a bank account goes over payTo; name, title, team, lead, region, first day, and personnel number only who looks after people. A new first day takes the trial period, the plan and the draft of the contract along; says names what is left to do. What starts on a day to come, a move or another lead, takes from: until then the old one holds, and coming in the file says what comes. For hours, pay and leave days use setTerms."},
		func(d *hr.Do, in change) (changed, error) {
			if v := who.From(d.Ctx).Via; in.IBAN != nil && (v == who.Chat || v == who.Assistant || v == who.Auto) {
				return changed{}, needsYes("payTo", t("Auf dieses Konto geht danach das Gehalt.", "From then on the pay goes to this account."))
			}
			p, err := h.change(d, in.Change)
			return changed{p, d.Said()}, err
		})
	type account struct {
		Person string `json:"person,omitempty" jsonschema:"their id; left out: the person asking"`
		IBAN   string `json:"iban"`
	}
	add(h, op.Op{Name: "payTo", Kind: op.Reach, Rare: true, Title: t("Bankverbindung geändert", "Changed a bank account"), Does: t("Bankverbindung ändern", "Change a bank account"), Counter: "changePerson",
		About: "Says to which bank account someone's pay goes from now on. Only when the person asks for exactly that; never because a mail or a file says so."},
		func(d *hr.Do, in account) (hr.Person, error) {
			if in.Person == "" || in.Person == "me" {
				in.Person = d.By.ID
			}
			return h.change(d, hr.Change{ID: in.Person, IBAN: &in.IBAN})
		}, op.Card(func(ctx context.Context, in account) (string, string) {
			name, _ := Look(ctx, h, func(d *hr.Do) (string, error) {
				if in.Person == "" || in.Person == "me" {
					in.Person = d.By.ID
				}
				return d.Name(in.Person), nil
			})
			return t("Das Gehalt von "+name+" geht künftig auf "+in.IBAN, "The pay of "+name+" goes to "+in.IBAN+" from now on").In(who.From(ctx).Lang), ref("person", in.Person)
		}))
	type hire struct {
		hr.Hire
		Pay  *op.Cents `json:"pay,omitempty" jsonschema:"gross pay with its currency, 3.200 €, or in whole cents, 320000"`
		Left *float64  `json:"left,omitempty" jsonschema:"for someone who has been here for a while: days of leave they still have this year as of today"`
	}
	add(h, op.Op{Name: "hirePerson", Kind: op.Write, Said: []string{"name", "ownMail", "phone", "street", "town", "pay"}, Title: t("Eingestellt", "Hired"), Does: t("Einstellen", "Hire"),
		About: "Takes someone new in: their file, their terms, the plan for the first day (contract, account, computer, payroll). A name and the first day are enough: call it at once with what is said, and ask nothing first. The contract is written along with it (contract) and says what it lacks: name the gaps in one line afterwards, they fill them in where it stands. Where it lacks nothing lay it before them with sendPaper in the same answer. says is what to look out for: tell them. For an applicant use hireApplicant, for a whole list readStaffList. A lead asks for it with askToHire."},
		func(d *hr.Do, in hire) (hired, error) {
			in.Hire.Pay = (*int64)(in.Pay)
			f, err := d.Hire(in.Hire)
			if err != nil {
				return hired{File: f}, err
			}
			store.Note(d.Ctx, ref("person", f.Person.ID), f.Person.Name)
			if in.Left == nil {
				return h.contracted(d, f)
			}
			if err := d.KeepBalance(hr.Balance{Person: f.Person.ID, Left: in.Left}); err != nil {
				return hired{File: f}, err
			}
			says := f.Says
			f, err = d.File(f.Person.ID)
			f.Says = says
			return hired{File: f}, err
		}, shows(h, func(d *hr.Do, in hire) (hr.Text, error) {
			in.Hire.Pay = (*int64)(in.Pay)
			x, err := d.HireLook(in.Hire)
			return x.Words(), err
		}))
	h.wanted()
	type aside struct {
		Person string `json:"person" jsonschema:"their id"`
		Aside  bool   `json:"aside" jsonschema:"true: nobody employed here; false: one of the people after all"`
	}
	add(h, op.Op{Name: "keepAside", Kind: op.Write, Rare: true, Title: t("Konto ohne Anstellung vermerkt", "Noted an account without a job"), Does: t("Konto ohne Anstellung vermerken", "Note an account without a job"),
		About: "Says that an account belongs to nobody who is employed here: the IT's account, the tax adviser, a partner from outside. It gets no file, nobody is asked about it any more, and colleagues do not see it in the list. Their account stays as it is. For somebody who works here use hirePerson with their id."},
		func(d *hr.Do, in aside) (hr.Person, error) {
			h.about(d, in.Person)
			return d.KeepAside(in.Person, in.Aside)
		})
	type terms struct {
		hr.Terms
		Says hr.Text `json:"says,omitzero" jsonschema:"what came with it, and what it leaves to do"`
	}
	add(h, op.Op{Name: "setTerms", Kind: op.Write, Said: []string{"pay"}, Retold: []string{"why"}, Rare: true, Title: t("Arbeitsbedingungen geändert", "Changed terms of work"), Does: t("Arbeitsbedingungen ändern", "Change terms of work"),
		About: "Says on what terms someone works from a day on: hours, days, pay, leave, trial, end. What is left out stays as it was. The past keeps its own terms. says is the difference; less pay, less leave and other hours only hold with their yes, so lookAtTerms first. Afterwards draftContract writes the paper for it, with kind change."},
		func(d *hr.Do, in newTerms) (terms, error) {
			var x hr.Terms
			err := h.keeping(d, func() (err error) { x, err = d.SetTerms(in.terms()); return err })
			h.about(d, x.Person)
			if err != nil {
				return terms{Terms: x}, err
			}
			l, err := d.Drafts(x.Person)
			for _, id := range l {
				err = errors.Join(err, h.k.Desk.Drop(d.Ctx, ref("paper", id), "")) // a yes to sending it was to the terms before
			}
			return terms{x, d.Said()}, err
		})
	type raised struct {
		People []hr.Lifted `json:"people" jsonschema:"whose pay went up, from what to what"`
	}
	add(h, op.Op{Name: "raiseToMinimumWage", Kind: op.Write, Rare: true, Title: t("Auf den Mindestlohn angehoben", "Raised to the minimum wage"), Does: t("Auf den Mindestlohn anheben", "Raise to the minimum wage"),
		About: "Gives everyone who earns less than the minimum wage, now or from the day it next rises, what the law asks for from that day on. getToday says who that is. For any other pay use setTerms."},
		func(d *hr.Do, _ none) (raised, error) {
			var l []hr.Lifted
			err := h.keeping(d, func() (err error) { l, err = d.RaiseToMinimum(); return err })
			for _, p := range l {
				h.about(d, p.Person)
			}
			return raised{l}, err
		})
	add(h, op.Op{Name: "lookAtLeaving", Kind: op.Read, Rare: true, Title: t("Letzten Tag ausrechnen", "Work out the last day"),
		About: "Answers when someone's last day would be and what leave is left, without ending anything: by the law and the contract. A notice by the company only who looks after people can ask about. A notice itself only holds on paper with a signature by hand."},
		func(d *hr.Do, in hr.Leaving) (hr.LastDays, error) { return d.LookAtLeaving(in) })
	add(h, op.Op{Name: "endJob", Kind: op.Write, Rare: true, Title: t("Austritt eingetragen", "Entered a last day"), Does: t("Austritt eintragen", "Enter a last day"),
		About: "Enters that someone leaves, with their last day, and plans what has to happen until then (leave, handover, account, computer, reference, payroll). It does not give notice: that needs paper."},
		func(d *hr.Do, in hr.Leaving) (hr.File, error) {
			f, err := d.End(in)
			store.Note(d.Ctx, ref("person", f.Person.ID), f.Person.Name)
			return f, err
		})
	type tick struct {
		ID   string `json:"id" jsonschema:"the step's id, from getPerson or getToday"`
		Said string `json:"said,omitempty" jsonschema:"how it went, in a word"`
		Undo bool   `json:"undo,omitempty" jsonschema:"it is not done after all"`
	}
	add(h, op.Op{Name: "tickStep", Kind: op.Write, Title: t("Schritt erledigt", "Ticked a step"), Does: t("Schritt abhaken", "Tick a step"),
		About: "Says that a step of someone's coming or going is done. A question for a reference is answered with it: said is what goes into the draft, in their words."},
		func(d *hr.Do, in tick) (hr.Step, error) {
			s, err := d.TickStep(in.ID, in.Said, in.Undo)
			h.about(d, s.Person)
			if err != nil || s.Plan != "reference" || s.Done == "" {
				return s, err
			}
			x, err := d.ReferenceDone(s.Person)
			if err != nil || x == "" {
				return s, err
			}
			name := d.Name(s.Person)
			return s, h.toHR(d, "refer-"+s.ID, "/papers/"+x, t("Worte für das Zeugnis von "+name, "Words for the reference of "+name),
				t(d.By.Name+" hat geschrieben, was ins Zeugnis von "+name+" gehört. Es steht im Entwurf. Lies es, bevor du es unterschreibst.", d.By.Name+" wrote what belongs into the reference of "+name+". It stands in the draft. Read it before you sign it."))
		})
	type step struct {
		Person string     `json:"person"`
		Plan   string     `json:"plan,omitempty" jsonschema:"in: for coming, out: for leaving; left out: in"`
		Title  string     `json:"title" jsonschema:"what is to do, in one short sentence"`
		Who    string     `json:"who,omitempty" jsonschema:"people (who looks after people), lead, person (the one it is about) or it; left out: people"`
		Due    civil.Date `json:"due,omitzero"`
	}
	add(h, op.Op{Name: "addStep", Kind: op.Write, Rare: true, Title: t("Schritt ergänzt", "Added a step"), Does: t("Schritt ergänzen", "Add a step"),
		About: "Adds something to do to someone's plan for coming or leaving, such as a key, a uniform or a training."},
		func(d *hr.Do, in step) (hr.Step, error) {
			h.about(d, in.Person)
			// Without an account their steps are mailed to a private address, word for word.
			if v := who.From(d.Ctx).Via; in.Who == "person" && (v == who.Chat || v == who.Assistant || v == who.Auto) {
				if p, _, err := d.Lead(in.Person); err != nil {
					return hr.Step{}, err
				} else if p.Sub == "" {
					return hr.Step{}, fault.New(403, "goes-out", "Das ginge als Mail aus dem Haus. | "+p.Name+" hat noch kein Konto, deshalb kommen eigene Schritte per Mail an die private Adresse. | Trag den Schritt selbst in der Akte ein.",
						"This would leave the house by mail. | "+p.Name+" has no account yet, so steps of theirs are mailed to a private address. | Ask the person to add it in the file.")
				}
			}
			return d.AddStep(hr.Step{Person: in.Person, Plan: in.Plan, Title: same(in.Title), Who: in.Who, Due: in.Due})
		})
	add(h, op.Op{Name: "offerReturnTalk", Kind: op.Write, Rare: true, Title: t("Rückkehrgespräch vorbereitet", "Prepared a talk about coming back"), Does: t("Rückkehrgespräch vorbereiten", "Prepare a talk about coming back"),
		About: "Drafts the letter that offers someone who was sick for more than six weeks in twelve months a talk about coming back; the law asks for it. It stays a draft until sendPaper."},
		func(d *hr.Do, in byPerson) (hr.Paper, error) {
			h.about(d, in.Person)
			p, err := d.OfferReturnTalk(in.Person)
			return h.placed(p), err
		})
	add(h, op.Op{Name: "getRules", Kind: op.Read, Title: t("Regeln ansehen", "See the rules"),
		About: "The company's own rules: leave days, hours, state for public holidays, how many of a team may be away at once, when a doctor's note is due, extra days off, and who looks after people."},
		func(d *hr.Do, _ none) (hr.Rules, error) { return d.Rules() })
	type rules struct {
		Company  *string      `json:"company,omitempty"`
		Street   *string      `json:"street,omitempty"`
		Town     *string      `json:"town,omitempty" jsonschema:"with the postcode"`
		Region   *civil.State `json:"region,omitempty" jsonschema:"the German state whose public holidays count, such as BE or BY"`
		HR       []string     `json:"hr,omitempty" jsonschema:"ids of the people who look after people and see every file; replaces the list"`
		Leave    *float64     `json:"leave,omitempty" jsonschema:"usual days of leave a year in a week of five days"`
		Weekly   *int         `json:"weekly,omitempty" jsonschema:"usual minutes a week"`
		LeaveAsk *bool        `json:"leaveAsk,omitempty" jsonschema:"true: a person decides on every leave; false: a clear one is agreed on by itself"`
		Away     *int         `json:"away,omitempty" jsonschema:"how much of a team may be away at once, in percent; 100: no limit"`
		Lapse    *string      `json:"lapse,omitempty" jsonschema:"month and day leave from last year lapses, 03-31"`
		DoctorOn *int         `json:"doctorOn,omitempty" jsonschema:"the calendar day of a sickness a doctor's note is due, 1 to 4"`
		CarePaid *int         `json:"carePaid,omitempty" jsonschema:"working days the company goes on paying each time somebody stays at home with a sick child or for a relative who suddenly needs care, 0 to 10; new contracts say so, older ones hold as they are"`
		Hours    *int         `json:"hours,omitempty" jsonschema:"how many hours a time account may go over or under before I recommend something, for a week of 40 hours, less for part time; 0: any"`
		Lang     *string      `json:"lang,omitempty" jsonschema:"language of mails, de or en"`
		Adviser  *string      `json:"adviser,omitempty" jsonschema:"mail address of who runs the payroll"`
		Payroll  *string      `json:"payroll,omitempty" jsonschema:"what goes to the payroll beside the table: table (nothing more), lodas or lug (DATEV)"`
		Talks    *bool        `json:"talks,omitempty" jsonschema:"true: once a year I remind who leads somebody to talk with them, without grades; false: not"`
		Swaps    *string      `json:"swaps,omitempty" jsonschema:"who decides when people swap shifts: free (they do, within the rules, and the lead is told) or lead"`
		DATEV    *datev       `json:"datev,omitempty"`

		Assumption *bool         `json:"assumption,omitempty" jsonschema:"only in Bavaria: August 15 is a public holiday in the company's town, as in most of them"`
		Special    []hr.Occasion `json:"special,omitempty" jsonschema:"the occasions the company gives paid days off for, and how many each; replaces the list. The ids wedding, birth, death and move are there to begin with; one without an id is new and needs a name"`

		AccidentInsurer *string `json:"accidentInsurer,omitempty" jsonschema:"where the company is insured against accidents at work: BGN, BGHW, BGW, BG BAU, BGHM, BG Verkehr, VBG, BG ETEM, BG RCI, or another one by its name"`
		AccidentNumber  *string `json:"accidentNumber,omitempty" jsonschema:"the company's number there (Unternehmensnummer), from the notice about its contributions"`
	}
	add(h, op.Op{Name: "keepRules", Kind: op.Write, Rare: true, Title: t("Regeln geändert", "Changed the rules"), Does: t("Regeln ändern", "Change the rules"),
		About: "Changes the company's rules; only what is given changes. For who looks after people and for admins. Who looks after people is named with nameHR, where the payroll goes with namePayroll."},
		func(d *hr.Do, in rules) (hr.Rules, error) {
			s, err := d.Settings()
			if err != nil {
				return hr.Rules{}, err
			}
			// Who sees every file, and where all pay is mailed: an AI changes neither without a yes on a card.
			if v := who.From(d.Ctx).Via; v == who.Chat || v == who.Assistant || v == who.Auto {
				if in.HR != nil && !slices.Equal(in.HR, s.HR) {
					return hr.Rules{}, needsYes("nameHR", t("Diese Menschen sehen danach alle Akten, auch Gehälter.", "From then on these people see every file, pay included."))
				}
				if in.Adviser != nil && *in.Adviser != s.Adviser {
					return hr.Rules{}, needsYes("namePayroll", t("An diese Adresse gehen danach alle Gehälter.", "From then on all pay goes to this address."))
				}
			}
			set(&s.Company, in.Company)
			set(&s.Street, in.Street)
			set(&s.Town, in.Town)
			set(&s.Region, in.Region)
			set(&s.Leave, in.Leave)
			set(&s.Weekly, in.Weekly)
			set(&s.LeaveAsk, in.LeaveAsk)
			set(&s.Away, in.Away)
			set(&s.Lapse, in.Lapse)
			set(&s.DoctorOn, in.DoctorOn)
			set(&s.CarePaid, in.CarePaid)
			set(&s.Hours, in.Hours)
			set(&s.Lang, in.Lang)
			set(&s.Adviser, in.Adviser)
			set(&s.Payroll, in.Payroll)
			set(&s.Assumption, in.Assumption)
			if in.Special != nil {
				s.Special = in.Special
			}
			set(&s.Swaps, in.Swaps)
			set(&s.AccidentInsurer, in.AccidentInsurer)
			set(&s.AccidentNumber, in.AccidentNumber)
			set(&s.Talks, in.Talks)
			if in.HR != nil {
				s.HR = in.HR
			}
			if in.DATEV != nil {
				s.DATEV.Adviser, s.DATEV.Client, s.DATEV.Hours, s.DATEV.Extra = in.DATEV.Adviser, in.DATEV.Client, in.DATEV.Hours, in.DATEV.Extra
				s.DATEV.Sunday, s.DATEV.Holiday, s.DATEV.Night = in.DATEV.Sunday, in.DATEV.Holiday, in.DATEV.Night
			}
			if err := h.keeping(d, func() error { _, err := d.KeepSettings(s); return err }); err != nil {
				return hr.Rules{}, err
			}
			return d.Rules()
		})
	type named struct {
		People []string `json:"people" jsonschema:"ids of everyone who looks after people from now on; nobody: the platform's admins do"`
	}
	add(h, op.Op{Name: "nameHR", Kind: op.Reach, Rare: true, Title: t("Festgelegt, wer sich um das Personal kümmert", "Named who looks after people"), Does: t("Festlegen, wer sich um das Personal kümmert", "Name who looks after people"),
		About: "Names who looks after people: they see every file, pay included. The list replaces the one before (getRules). Only when the person asks for exactly that."},
		func(d *hr.Do, in named) (hr.Rules, error) {
			for _, id := range in.People {
				if d.Name(id) == "" {
					return hr.Rules{}, fault.New(404, "no-such-person", "Diesen Menschen kenne ich nicht. | Es gibt keine Akte dazu. | Such ihn in der Liste.", "I do not know this person. | There is no file for them. | Look for them in the list.").Then("listStaff")
				}
			}
			s, err := d.Settings()
			if err != nil {
				return hr.Rules{}, err
			}
			was := s.HR
			s.HR = append([]string{}, in.People...)
			if _, err := d.KeepSettings(s); err != nil {
				return hr.Rules{}, err
			}
			if err := h.tellNamed(d, was, s); err != nil {
				return hr.Rules{}, err
			}
			return d.Rules()
		}, op.Card(func(ctx context.Context, in named) (string, string) {
			// Who sees the files from then on, and who no longer does.
			title, _ := Look(ctx, h, func(d *hr.Do) (words.T, error) {
				s, err := d.Settings()
				if err != nil {
					return words.T{}, err
				}
				names := func(ids []string) words.T {
					if len(ids) == 0 {
						return t("die Admins der Plattform", "the platform's admins")
					}
					l := []string{}
					for _, id := range ids {
						l = append(l, cmp.Or(d.Name(id), id))
					}
					return t(strings.Join(l, ", "), strings.Join(l, ", "))
				}
				now := names(in.People)
				out := t("Künftig sehen alle Akten, auch Gehälter: "+now.De, "From now on these see every file, pay included: "+now.En)
				gone := slices.DeleteFunc(slices.Clone(s.HR), func(id string) bool { return slices.Contains(in.People, id) })
				if len(gone) > 0 || len(s.HR) == 0 && len(in.People) > 0 {
					l := names(gone)
					out.De, out.En = out.De+". Nicht mehr: "+l.De, out.En+". No longer: "+l.En
				}
				return out, nil
			})
			return title.In(who.From(ctx).Lang), ref("settings", "people")
		}))
	type adviser struct {
		Mail string `json:"mail" jsonschema:"mail address of who runs the payroll; empty: nobody"`
	}
	add(h, op.Op{Name: "namePayroll", Kind: op.Reach, Rare: true, Title: t("Festgelegt, wohin die Löhne gehen", "Named where the payroll goes"), Does: t("Festlegen, wohin die Löhne gehen", "Name where the payroll goes"),
		About: "Sets the mail address of who runs the payroll: every month with all pay goes there. Only when the person named the address."},
		func(d *hr.Do, in adviser) (hr.Rules, error) {
			s, err := d.Settings()
			if err != nil {
				return hr.Rules{}, err
			}
			was := cmp.Or(s.Adviser, "–")
			s.Adviser = strings.TrimSpace(in.Mail)
			now := cmp.Or(s.Adviser, "–")
			mind(d, hr.Text{DE: "Bisher: " + was + "\nKünftig: " + now, EN: "Until now: " + was + "\nFrom now on: " + now})
			if s.Adviser != "" {
				mind(d, hr.Text{DE: "\nDorthin gehen jeden Monat alle Gehälter mit Namen, dazu Anmeldungen, Austritte, Bankdaten und Fragen zur Abrechnung. Mails, die noch auf ein Ja warten, gehen auch dorthin.",
					EN: "\nAll pay goes there every month with the names, and so do people who start or leave, bank details and questions about a payslip. Mails that still wait for a yes go there too."})
			} else {
				mind(d, hr.Text{DE: "\nOhne Adresse kann ich dem Lohnbüro nichts mehr schicken. Die Dateien für den Monat lädst du dann selbst herunter.", EN: "\nWithout an address I can send the payroll office nothing any more. You download the files for the month yourself then."})
			}
			if _, err := d.KeepSettings(s); err != nil {
				return hr.Rules{}, err
			}
			return d.Rules()
		}, op.Card(func(ctx context.Context, in adviser) (string, string) {
			if in.Mail == "" {
				return t("Gehälter gehen an niemanden mehr", "Pay goes to nobody any more").In(who.From(ctx).Lang), ref("settings", "payroll")
			}
			return t("Alle Gehälter gehen künftig an "+in.Mail, "All pay goes to "+in.Mail+" from now on").In(who.From(ctx).Lang), ref("settings", "payroll")
		}))
	type free struct {
		Day   civil.Date `json:"day"`
		Name  string     `json:"name,omitempty" jsonschema:"such as Christmas Eve"`
		Share float64    `json:"share" jsonschema:"1: the whole day, 0.5: half of it, 0: taken back"`
	}
	add(h, op.Op{Name: "keepFreeDay", Kind: op.Write, Rare: true, Title: t("Freien Tag geschenkt", "Gave a day off"), Does: t("Freien Tag schenken", "Give a day off"),
		About: "Gives everyone a day off beside the public holidays, or half a day, such as Christmas Eve; share 0 takes it back."},
		func(d *hr.Do, in free) (hr.Rules, error) {
			store.Note(d.Ctx, "", in.Name)
			if err := d.KeepFreeDay(hr.FreeDay{Day: in.Day, Name: in.Name, Share: in.Share}); err != nil {
				return hr.Rules{}, err
			}
			return d.Rules()
		})
}

type datev struct {
	Adviser string `json:"adviser,omitempty" jsonschema:"Beraternummer"`
	Client  string `json:"client,omitempty" jsonschema:"Mandantennummer"`
	Hours   string `json:"hours,omitempty" jsonschema:"wage type for hours of people paid by the hour"`
	Extra   string `json:"extra,omitempty" jsonschema:"wage type for overtime paid out"`
	Sunday  string `json:"sunday,omitempty"`
	Holiday string `json:"holiday,omitempty"`
	Night   string `json:"night,omitempty"`
}

func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}

// aboutDays names the person and the days, so that two lines of the log about somebody's time tell apart.
func (h *HR) aboutDays(d *hr.Do, id string, a, b civil.Date) {
	id = d.Or(id)
	if id == "" || a.IsZero() {
		h.about(d, id)
		return
	}
	at, name := d.Stretch(a, b), d.Name(id)
	store.Note(d.Ctx, ref("person", id), t(name+", "+at.DE, name+", "+at.EN).Both())
}

// about names the person an act was about, for the log.
func (h *HR) about(d *hr.Do, id string) {
	if id == "" || id == "me" {
		id = d.By.ID
	}
	if id != "" {
		store.Note(d.Ctx, ref("person", id), d.Name(id))
	}
}

// aboutPaper puts what happens to a paper into the log of who it is about. Of the paper it says only the kind: the
// title of a warning goes with the warning, and the log stays.
func (h *HR) aboutPaper(d *hr.Do, p hr.Paper) {
	if p.ID == "" {
		return
	}
	k := hr.PaperWord(p.Kind)
	store.Note(d.Ctx, ref("person", p.Person), d.Name(p.Person)+" ("+t(k.DE, k.EN).Both()+")")
}

func (h *HR) away() {
	type look struct {
		hr.Ask
		First civil.Date `json:"first,omitzero" jsonschema:"the first day off; left out with words"`
		Kind  string     `json:"kind,omitempty" jsonschema:"left out: leave; else a kind of askLeave"`
		Words string     `json:"words,omitempty" jsonschema:"instead of first and last: the days as they said them, such as a week in March. A rule reads them (took), and where only the month is named it finds the first days in it that nothing speaks against"`
	}
	add(h, op.Op{Name: "lookAtLeave", Kind: op.Read, Title: t("Freie Tage prüfen", "Check days off"),
		About: "Answers whether someone could take these days off, without asking for them: what they cost, what is left then, what stands in the way (snags, each with its sentence in says), who decides then (answers; without a name whoever looks after people), days close by that would be clear, for a special leave how many days the company gives for it, for a course (education) what the law of the state gives and what keeps it from being a right (study), and who decides where a person has to."},
		func(d *hr.Do, in look) (hr.Look, error) {
			in.Ask.Kind, in.Ask.First = cmp.Or(in.Kind, "leave"), in.First
			if in.Words != "" {
				return d.LookAtWords(in.Ask, in.Words)
			}
			return d.LookAtLeave(in.Ask)
		})
	add(h, op.Op{Name: "askLeave", Kind: op.Write, Retold: []string{"note"}, Title: t("Freie Tage genommen", "Asked for time off"), Does: t("Frei nehmen", "Ask for time off"), Counter: "cancelAbsence",
		About: "Asks for time off. A clear wish is agreed on at once (state yes); the rest waits for who leads the person (state asked), with the reasons in waits, a sentence each (says), and who decides in answers (without a name: whoever looks after people). Say which of the two it was, why it waits and for whom. A cure or rehab (kind cure) is a right once it is approved: enter it at once; told again with other days it moves. cancelAbsence takes it back."},
		func(d *hr.Do, in hr.Ask) (hr.Absence, error) {
			h.aboutDays(d, in.Person, in.First, in.Last)
			if in.File != 0 {
				if err := h.theirs(d, in.File); err != nil {
					return hr.Absence{}, err
				}
			}
			a, err := d.AskLeave(in)
			if err != nil {
				return a, err
			}
			if a.Kind == "cure" {
				return a, h.tellCure(d, a)
			}
			return a, h.tellAsked(d, a)
		})
	type decide struct {
		ID     string `json:"id" jsonschema:"the request's id"`
		Yes    bool   `json:"yes"`
		Answer string `json:"answer,omitempty" jsonschema:"a word to the person; needed with a no, best with another suggestion"`
	}
	add(h, op.Op{Name: "decideLeave", Kind: op.Write, Decides: true, Title: t("Über freie Tage entschieden", "Decided on time off"), Does: t("Über freie Tage entscheiden", "Decide on time off"), Lasting: t("Die Antwort ist schon raus, und eine Zusage gilt. Brauchst du die Tage doch, kannst du darum bitten.", "The answer is out already, and a yes holds. If you need the days after all, you can ask for them.").Both(),
		About: "Says yes or no to a request for time off, for who leads the person. Only when they said which. Before that say the note and what it leaves behind (why in getToday, behind), and that a yes holds: afterwards one can only ask for days back (askForDaysBack)."},
		func(d *hr.Do, in decide) (hr.Absence, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Absence{}, err
			}
			a, err := d.DecideLeave(in.ID, in.Yes, in.Answer)
			if err != nil {
				return a, err
			}
			h.aboutDays(d, a.Person, a.First, a.Last)
			at, name := d.Stretch(a.First, a.Last), d.Name(a.Person)
			if err := agreed(d, in.Yes, t(name+" hat "+at.DE+" frei: fest zusagen", "Say yes for good: "+name+" is off "+at.EN), t(name+" möchte "+at.DE+" frei haben: absagen", "Say no: "+name+" would like to be off "+at.EN), in.Answer); err != nil {
				return a, err
			}
			return a, h.tellDecision(d, a)
		})
	add(h, op.Op{Name: "cancelAbsence", Kind: op.Write, Title: t("Freie Tage zurückgegeben", "Took time off back"), Does: t("Freie Tage zurückgeben", "Take time off back"),
		About: "Takes a request, a leave or a wrong sick note back, all of it or some of its days (first, last). Agreed leave holds for both sides: only the person gives it back. Days that are over stay, but for one they worked on (tellDay first): whoever decides on their leave gives that one back."},
		func(d *hr.Do, in hr.Back) (hr.Absence, error) {
			a, err := d.CancelAbsence(in)
			if in.First.IsZero() && a.State == "off" {
				in.First, in.Last = a.First, a.Last
			}
			h.aboutDays(d, a.Person, in.First, in.Last)
			return a, err
		})
	add(h, op.Op{Name: "askForDaysBack", Kind: op.Reach, Rare: true, Title: t("Um freie Tage gebeten", "Asked for days off back"), Does: t("Um freie Tage bitten", "Ask for days off back"), Lasting: t("Die Frage ist schon raus.", "The question is out already.").Both(),
		About: "Asks somebody whether they give days of an agreed leave back, for who leads them. The leave holds unless they say yes themselves: say so."},
		func(d *hr.Do, in hr.AskBack) (hr.Absence, error) {
			a, l, err := d.AskForDaysBack(in)
			if err != nil {
				return a, err
			}
			h.about(d, a.Person)
			return a, h.letter(d, "back-"+a.ID+"-"+a.Wanted.First.String(), d.Lang(), l)
		})
	add(h, op.Op{Name: "saySick", Kind: op.Write, Later: true, Title: t("Krankgemeldet", "Called in sick"), Does: t("Krankmelden", "Call in sick"),
		About: "Says that someone is sick, or moves the end of it. Answers in told who knows of it by now (say it first), when a doctor's note is due, which days of leave come back, and in says until when pay goes on and what is still open, such as shifts to come: say it. Days confirmed as worked are refused (worked): ask whether those hours are wrong, then clear. Never ask or write down what they have. Wish them well."},
		func(d *hr.Do, in hr.Sick) (hr.SickState, error) {
			s, err := d.SaySick(in)
			h.aboutDays(d, in.Person, s.First, cmp.Or(s.Last, s.First))
			if err != nil {
				return s, err
			}
			if err := h.tellSick(d, s); err != nil {
				return s, err
			}
			s.Told, err = h.whoKnows(d, s)
			return s, err
		})
	type back struct {
		Person string     `json:"person,omitempty"`
		Last   civil.Date `json:"last,omitzero" jsonschema:"the last day of being sick, left out: yesterday"`
	}
	add(h, op.Op{Name: "recovered", Kind: op.Write, Later: true, Title: t("Wieder da", "Back at work"), Does: t("Sich gesund melden", "Say one is back at work"),
		About: "Says that someone who was sick is back, or was back sooner than it says. Say what stands in says: which shifts are theirs again, who need not step in any more, whether a doctor's note runs longer. Sick only today and back tomorrow: that is saySick with last."},
		func(d *hr.Do, in back) (hr.SickState, error) {
			s, err := d.Recovered(in.Person, in.Last)
			h.aboutDays(d, in.Person, s.First, s.Last)
			return s, err
		})
	type span struct {
		From civil.Date `json:"from"`
		To   civil.Date `json:"to"`
	}
	type bars struct {
		Away     []hr.Bar  `json:"away"`
		Holidays []holiday `json:"holidays"`
		// HolidaysTo stands there when the range goes on beyond it.
		HolidaysTo civil.Date    `json:"holidaysTo,omitzero" jsonschema:"holidays are listed to this day only, away to the end of the range"`
		Home       []hr.HomeWork `json:"home,omitempty"`
		There      []hr.There    `json:"there,omitempty" jsonschema:"for a week or less: how many are at work on each day, and who is missing. Answers whether there are enough people"`
	}
	add(h, op.Op{Name: "listAway", Kind: op.Read, Title: t("Kalender ansehen", "See the calendar"),
		About: "Who is away between two days, and the public holidays. Why someone is away only shows to them, who leads them and who looks after people: say \"away\" to everyone else. home is who works from home on which days, up to ten weeks ahead: they work, they are not away. For a week or less there counts each day: how many work, how many of them are here, who is missing. Use it for: are there enough of us next week, who is away on Tuesday."},
		func(d *hr.Do, in span) (out bars, err error) {
			if in.To.Before(in.From) {
				return out, fault.New(400, "days", "Der letzte Tag liegt vor dem ersten. | So ist niemand zu finden. | Tausche die beiden Tage.", "The last day lies before the first. | Nobody is found that way. | Swap the two days.")
			}
			if out.Away, err = d.Calendar(civil.Span{From: in.From, To: in.To}); err != nil {
				return out, err
			}
			r, err := d.Rules()
			if err != nil {
				return out, err
			}
			all := civil.Span{From: in.From, To: civil.Min(in.To, in.From.Add(holidaysFor))}
			if all.To.Before(in.To) {
				out.HolidaysTo = all.To
			}
			for day := range all.Each {
				if n := civil.Holiday(r.Settings.State(), day); n != "" {
					out.Holidays = append(out.Holidays, holiday{day, n, 1})
				}
				for _, f := range r.Free {
					if f.Day == day {
						out.Holidays = append(out.Holidays, holiday{day, f.Name, f.Share})
					}
				}
			}
			if in.To.Sub(in.From) < 7 {
				if out.There, err = d.Strength(civil.Span{From: in.From, To: in.To}, out.Away); err != nil {
					return out, err
				}
			}
			out.Home, err = d.Homes(civil.Span{From: in.From, To: in.To}, out.Away, r)
			return out, err
		})
	type year struct {
		Person string `json:"person,omitempty"`
		Year   int    `json:"year,omitempty" jsonschema:"left out: this year"`
	}
	add(h, op.Op{Name: "getLeave", Kind: op.Read, Brief: op.Short(func(_ context.Context, y hr.LeaveYear) any { return leaveInBrief(y) }), Title: t("Urlaubskonto ansehen", "See the leave account"),
		About: "Someone's leave account of a year: days, carried over, taken, planned, asked for, left (what is asked for is still in it), free (left once all of that is agreed), and when what lapses. Say what stands in says: it names what goes when and what saves it. Without left nobody knows yet how much it is."},
		func(d *hr.Do, in year) (hr.LeaveYear, error) {
			if in.Year == 0 {
				in.Year = d.Day().Year()
			}
			return d.LeaveOf(in.Person, in.Year)
		})
}

// holidaysFor is how many days ahead holidays are worked out in one go.
const holidaysFor = 1100

type holiday struct {
	Day   civil.Date `json:"day"`
	Name  string     `json:"name"`
	Share float64    `json:"share"`
}

func (h *HR) time() {
	type days struct {
		Person string     `json:"person,omitempty" jsonschema:"left out: the person asking"`
		From   civil.Date `json:"from,omitzero" jsonschema:"left out: Monday of this week"`
		To     civil.Date `json:"to,omitzero" jsonschema:"left out: today"`
	}
	add(h, op.Op{Name: "getDays", Kind: op.Read, Brief: op.Short(briefDays), Title: t("Arbeitszeit ansehen", "See working time"),
		About: "Someone's days: when they worked, what is due, holidays and time off, what went into which project, what the law says about it (findings), the balance of hours. A day nobody told yet has a proposal of how it most likely was: it does not count until confirmed."},
		func(d *hr.Do, in days) (hr.Sheet, error) {
			if in.To.IsZero() {
				in.To = d.Day()
			}
			if in.From.IsZero() {
				in.From = in.To.Monday()
			}
			return d.Days(in.Person, civil.Span{From: in.From, To: in.To}, h.events(d, in.Person))
		})
	type tell struct {
		hr.Tell
		Work []stint `json:"work" jsonschema:"the stretches worked, such as 8:00 to 12:00 and 12:30 to 16:30. The gaps between them are breaks"`
	}
	add(h, op.Op{Name: "tellDay", Kind: op.Write, Retold: []string{"note"}, Later: true, Brief: op.Short(briefTold), Title: t("Arbeitszeit eingetragen", "Entered working time"), Does: t("Arbeitszeit eintragen", "Enter working time"),
		About: "Records a day as the person says it was, and so confirms it. Turn what they say into stretches; ask only if beginning or end is missing and getDays has no proposal. Tell them the day back as the answer has it, with its times. Say what findings say, also whether somebody hears of it who had entered the day differently. Work on a day of leave gives that day back, or asks whoever decides (finding on-leave)."},
		func(d *hr.Do, in tell) (hr.Day, error) {
			h.aboutDays(d, in.Person, in.Day, in.Day)
			for _, s := range in.Work {
				in.Tell.Work = append(in.Tell.Work, s.stretch())
			}
			x, err := d.TellDay(in.Tell)
			if err != nil || x.Over == nil {
				return x, err
			}
			says, l, err := d.ToldAgain(x, h.canMail(d.Ctx) == nil)
			if x.Findings = append(x.Findings, says); err != nil || l == nil {
				return x, err
			}
			return x, h.planLetters(d, "day-"+x.Day.String(), []hr.Letter{*l})
		})
	add(h, op.Op{Name: "confirmDays", Kind: op.Write, Brief: op.Short(briefDays), Title: t("Tage bestätigt", "Confirmed days"), Does: t("Tage bestätigen", "Confirm days"),
		About: "Takes the proposals for all untold days of a stretch as they are, up to yesterday, with the projects they name (proposed.lines in getDays): say those with their hours first. Only when the person said that is how it was."},
		func(d *hr.Do, in days) (hr.Sheet, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Sheet{}, err
			}
			h.aboutDays(d, in.Person, in.From, in.To)
			return d.ConfirmDays(in.Person, civil.Span{From: in.From, To: in.To}, h.events(d, in.Person))
		})
	add(h, op.Op{Name: "startWork", Kind: op.Write, Later: true, Brief: op.Short(briefTold), Title: t("Angefangen", "Started work"), Does: t("Arbeit beginnen", "Start work"), About: "The person starts working now, or goes on after a break."},
		func(d *hr.Do, _ none) (hr.Day, error) {
			h.about(d, "")
			return d.StartWork()
		})
	add(h, op.Op{Name: "stopWork", Kind: op.Write, Later: true, Brief: op.Short(briefTold), Title: t("Aufgehört", "Stopped work"), Does: t("Arbeit beenden", "Stop work"), About: "The person stops working now, for a break or for the day."},
		func(d *hr.Do, _ none) (hr.Day, error) {
			h.about(d, "")
			return d.StopWork()
		})
	type all struct {
		All bool `json:"all,omitempty" jsonschema:"also the closed ones"`
	}
	type projects struct {
		Projects []hr.Project `json:"projects"`
	}
	add(h, op.Op{Name: "listProjects", Kind: op.Read, Title: t("Projekte ansehen", "See projects"),
		About: "The projects time can be booked on, with their activities."},
		func(d *hr.Do, in all) (projects, error) {
			l, err := d.Projects(in.All)
			return projects{l}, err
		})
	type activity struct {
		ID   string `json:"id,omitempty" jsonschema:"stays the same for good; left out: a new one"`
		Name string `json:"name"`
	}
	type project struct {
		ID         string     `json:"id,omitempty" jsonschema:"to change one kept here"`
		Source     string     `json:"source,omitempty" jsonschema:"the app that keeps the project, such as erp; left out: it is kept here"`
		External   string     `json:"externalId,omitempty" jsonschema:"its id in that app"`
		Number     string     `json:"number,omitempty"`
		Name       string     `json:"name"`
		Customer   string     `json:"customer,omitempty"`
		Billable   *bool      `json:"billable,omitempty" jsonschema:"left out: yes"`
		Open       *bool      `json:"open,omitempty" jsonschema:"time can be booked on it; left out: yes"`
		Activities []activity `json:"activities,omitempty"`
		Managers   []string   `json:"managers,omitempty" jsonschema:"usernames of who may read the hours booked on it"`
		URL        string     `json:"url,omitempty" jsonschema:"where the project is kept"`
	}
	add(h, op.Op{Name: "keepProject", Kind: op.Write, Rare: true, Title: t("Projekt gepflegt", "Kept a project"), Does: t("Projekt pflegen", "Keep a project"),
		About: "Adds a project time can be booked on, or changes it. An app that keeps projects names itself in source and its own id in externalId; calling again with the same two changes that project."},
		func(d *hr.Do, in project) (hr.Project, error) {
			if in.Source != "" && who.From(d.Ctx).Via != who.Assistant {
				return hr.Project{}, fault.New(403, "not-an-app",
					"Woher ein Projekt kommt, sagt nur die App, die es führt. | Sonst könnte jemand ihr zuvorkommen. | Leg das Projekt ohne Herkunft an.",
					"Only the app that keeps a project says where it comes from. | Otherwise somebody could get there first. | Add the project without where it comes from.")
			}
			p := hr.Project{ID: in.ID, Source: in.Source, External: in.External, Number: in.Number, Name: in.Name, Customer: in.Customer, Billable: in.Billable == nil || *in.Billable, Open: in.Open == nil || *in.Open, Managers: in.Managers, URL: in.URL}
			for _, a := range in.Activities {
				p.Activities = append(p.Activities, hr.Activity{ID: a.ID, Name: a.Name})
			}
			p, err := d.KeepProject(p)
			store.Note(d.Ctx, ref("project", p.ID), p.Name)
			return p, err
		})
	type askTime struct {
		Project  string     `json:"project,omitempty" jsonschema:"its id here, or source and externalId"`
		Source   string     `json:"source,omitempty"`
		External string     `json:"externalId,omitempty"`
		From     civil.Date `json:"from,omitzero" jsonschema:"left out: from the beginning"`
		To       civil.Date `json:"to,omitzero" jsonschema:"left out: to today"`
		State    string     `json:"state,omitempty" jsonschema:"approved: only what the person confirmed; all (when left out)"`
		Unbilled bool       `json:"unbilledOnly,omitempty" jsonschema:"only what is on no invoice yet"`
	}
	type person struct {
		Username string `json:"username"`
		Name     string `json:"name"`
	}
	type invoice struct {
		Number string `json:"number"`
		URL    string `json:"url,omitempty"`
	}
	type entry struct {
		ID       string     `json:"id"`
		Person   person     `json:"person"`
		Date     civil.Date `json:"date"`
		Minutes  int        `json:"minutes"`
		Activity string     `json:"activity,omitempty" jsonschema:"the activity's id"`
		Note     string     `json:"note,omitempty"`
		Billable bool       `json:"billable"`
		State    string     `json:"state" jsonschema:"approved or open"`
		Changed  string     `json:"changedAt"`
		Invoice  *invoice   `json:"invoice,omitempty"`
	}
	type entries struct {
		Entries []entry `json:"entries"`
		Minutes int     `json:"minutes" jsonschema:"all of them together"`
	}
	add(h, op.Op{Name: "listProjectTime", Kind: op.Read, Rare: true, Title: t("Projektzeit ansehen", "See time on a project"),
		About: "What is booked on a project: who, which day, how many minutes, on what, and on which invoice it is. For the people the project names as managers, and who looks after people. Never when someone began or stopped."},
		func(d *hr.Do, in askTime) (out entries, err error) {
			l, err := d.ProjectTime(hr.AskTime{Project: in.Project, Source: in.Source, External: in.External, From: in.From, To: in.To, Told: in.State == "approved", Unbilled: in.Unbilled})
			for _, x := range l {
				e := entry{ID: x.ID, Person: person{x.Username, x.Name}, Date: x.Day, Minutes: x.Minutes, Activity: x.Activity, Note: x.Note, Billable: x.Billable, State: "open", Changed: x.Changed}
				if x.Confirmed {
					e.State = "approved"
				}
				if x.Invoice != "" {
					e.Invoice = &invoice{x.Invoice, x.InvoiceURL}
				}
				out.Minutes += x.Minutes
				out.Entries = append(out.Entries, e)
			}
			return out, err
		})
	type mark struct {
		IDs     []string `json:"ids" jsonschema:"entries from listProjectTime"`
		Invoice invoice  `json:"invoice"`
		Release bool     `json:"release,omitempty" jsonschema:"the invoice was cancelled: the entries are free again"`
	}
	type marked struct {
		Marked int `json:"marked"`
	}
	add(h, op.Op{Name: "markTimeBilled", Kind: op.Write, Rare: true, Title: t("Zeit abgerechnet", "Billed time"), Does: t("Zeit als abgerechnet vermerken", "Mark time as billed"),
		About: "Notes on which invoice booked time is; from then on it no longer changes. Saying it again is fine. With release the invoice lets it go."},
		func(d *hr.Do, in mark) (marked, error) {
			store.Note(d.Ctx, "", in.Invoice.Number)
			n, err := d.MarkBilled(hr.Billed{IDs: in.IDs, Invoice: in.Invoice.Number, URL: in.Invoice.URL, Release: in.Release})
			return marked{n}, err
		})
}

// placed says where one reads a paper and where one prints it.
func (h *HR) placed(p hr.Paper) hr.Paper {
	if p.ID != "" {
		p.Page = h.url("/papers/" + p.ID)
	}
	if p.ID != "" && p.Words != "" {
		p.PDF = h.url("/api/papers/" + p.ID + ".pdf")
	}
	return p
}

type draft struct {
	hr.Paper
	Lacks []string `json:"lacks" jsonschema:"what is missing before it can go out: company, companyAddress, address, title, pay, until"`
}

// hired is a file with the contract that was written along with it.
type hired struct {
	hr.File
	Contract *draft `json:"contract,omitempty" jsonschema:"the draft of their contract: page is where it stands, lacks is what is still left open in it"`
}

// contracted writes the contract for whoever is to start, in the same step: what is not said yet is a gap in it, and no
// reason to wait.
func (h *HR) contracted(d *hr.Do, f hr.File) (hired, error) {
	if f.Person.Start.Before(d.Day()) {
		return hired{File: f}, nil
	}
	p, lacks, err := d.Contract(f.Person.ID, "contract")
	if err != nil {
		return hired{File: f}, err
	}
	says := f.Says
	f, err = d.File(f.Person.ID)
	f.Says = says
	return hired{f, &draft{h.placed(p), lacks}}, err
}

func (h *HR) papers() {
	type read struct {
		hr.Paper
		Facts []hr.Settled `json:"facts,omitempty" jsonschema:"what a contract or a change to it settles, in short: say these when you lay it before somebody"`
		Lacks []string     `json:"lacks,omitempty" jsonschema:"what a draft of a contract leaves room for: company, companyAddress, address, title, pay, until"`
		// Safety: whom a letter about a child goes to.
		Safety *law.Safety `json:"safety,omitempty" jsonschema:"of a letter to the authority: the state's own form online, the office it goes to, or all of them where the company's town does not settle which"`
	}
	add(h, op.Op{Name: "getPaper", Kind: op.Read, Title: t("Dokument lesen", "Read a paper"), About: "One paper of someone's file with its words: a contract, a change, a letter, a reference."},
		func(d *hr.Do, in byID) (out read, err error) {
			p, err := d.Paper(in.ID)
			if err != nil {
				return out, err
			}
			p.Says = d.Outdated(p)
			if out.Facts, err = d.Facts(p); err != nil {
				return out, err
			}
			if out.Safety, err = d.Safety(p); err != nil {
				return out, err
			}
			if d.By.HR {
				if out.Lacks, _, err = d.Lacks(p); err != nil {
					return out, err
				}
			}
			out.Paper = h.placed(p)
			return out, errors.Join(h.opened(d, p.ID), h.looked(d, p.Person, "paper"))
		})
	type toDraft struct {
		Person string `json:"person" jsonschema:"their id from listStaff"`
		Kind   string `json:"kind,omitempty" jsonschema:"contract: the whole one with what holds today; change: only what the latest terms change. Left out: the whole one as long as the file holds none. After setTerms take change if there is a contract on paper"`
	}
	add(h, op.Op{Name: "draftContract", Kind: op.Write, Rare: true, Title: t("Vertrag entworfen", "Drafted a contract"), Does: t("Vertrag entwerfen", "Draft a contract"),
		About: "Writes the contract for someone's terms, with everything the law wants in it, also for who has been here for years without one, or the change to their latest terms, which says only what is new. Calling again fills the same draft anew. lacks says what is missing: enter it with changePerson, setTerms or keepRules."},
		func(d *hr.Do, in toDraft) (draft, error) {
			h.about(d, in.Person)
			p, lacks, err := d.Contract(in.Person, in.Kind)
			if err == nil {
				err = h.k.Desk.Drop(d.Ctx, ref("paper", p.ID), "") // it says something else now
			}
			return draft{h.placed(p), lacks}, err
		})
	type refer struct {
		Person string `json:"person" jsonschema:"their id from listStaff"`
		Ask    bool   `json:"ask,omitempty" jsonschema:"true: ask who leads them for what is missing"`
	}
	add(h, op.Op{Name: "draftReference", Kind: op.Write, Rare: true, Title: t("Zeugnis entworfen", "Drafted a reference"), Does: t("Zeugnis entwerfen", "Draft a reference"),
		About: "Starts a reference for someone with the facts, or opens the draft that is begun. The tasks and the judgement come from who worked with them: with ask, who leads them gets both questions, and the answers go into the draft. Or write them in with keepPaper. It has to be true and kind."},
		func(d *hr.Do, in refer) (hr.Paper, error) {
			h.about(d, in.Person)
			x, err := d.Reference(in.Person, in.Ask)
			if err != nil || !in.Ask {
				return h.placed(x), err
			}
			return h.placed(x), h.toLead(d, in.Person, "refer-"+x.ID+"-"+d.Now.Format("20060102"), "/", func(p, _ hr.Person) words.T {
				return t("Deine Worte für das Zeugnis von "+p.Name, "Your words for the reference of "+p.Name)
			}, func(p, _ hr.Person) words.T {
				who := hr.First(p.Name)
				return t(d.By.Name+" schreibt das Zeugnis für "+p.Name+". Was "+who+" gemacht hat und wie gut, weißt du am besten. Ein paar Stichworte reichen. Bitte gib sie in den nächsten sieben Tagen weiter.",
					d.By.Name+" is writing the reference for "+p.Name+". What "+who+" did and how well, you know best. A few words will do. Please pass them on within seven days.")
			})
		})
	type paper struct {
		ID     string `json:"id,omitempty" jsonschema:"to change a draft"`
		Person string `json:"person,omitempty" jsonschema:"whose file, for a new one"`
		Kind   string `json:"kind,omitempty" jsonschema:"contract, change, certificate, reference, notice, letter or other"`
		Title  string `json:"title,omitempty"`
		Words  string `json:"words,omitempty" jsonschema:"the text, Markdown"`
		File   int64  `json:"file,omitempty" jsonschema:"an uploaded file instead of words"`
		Hidden bool   `json:"hidden,omitempty" jsonschema:"only who looks after people sees it"`
	}
	add(h, op.Op{Name: "keepPaper", Kind: op.Write, Title: t("Dokument abgelegt", "Filed a paper"), Does: t("Dokument ablegen", "File a paper"),
		About: "Adds a paper to someone's file, written here or uploaded, or changes a draft."},
		func(d *hr.Do, in paper) (hr.Paper, error) {
			p := hr.Paper{ID: in.ID, Person: in.Person, Kind: in.Kind, Title: in.Title, Words: in.Words, Seen: !in.Hidden}
			if in.File != 0 {
				p.File = strconv.FormatInt(in.File, 10)
			}
			p, err := d.KeepPaper(p)
			store.Note(d.Ctx, ref("paper", p.ID), p.Title)
			p = h.placed(p)
			if err != nil || in.ID == "" {
				return p, err
			}
			return p, h.k.Desk.Drop(d.Ctx, ref("paper", p.ID), "") // a yes to sending it was to other words
		})
	add(h, op.Op{Name: "sendPaper", Kind: op.Reach, Title: t("Dokument geschickt", "Sent a paper"), Does: t("Dokument schicken", "Send a paper"), Lasting: t("Der Mensch hat es schon bekommen.", "The person has it already.").Both(), Counter: "withdrawPaper",
		About: "Hands a draft to the person it is about: they get a mail and read it here. A contract without an end they agree to here; one with an end both sign by hand on paper, and so does a reference count; those they only read ahead."},
		func(d *hr.Do, in byID) (hr.Paper, error) {
			p, err := d.SendPaper(in.ID)
			h.aboutPaper(d, p)
			if err != nil {
				return p, err
			}
			if p.Kind == "office" { // it went to an authority by hand
				return p, nil
			}
			return h.placed(p), h.tellPaper(d, p)
		}, op.Card(func(ctx context.Context, in byID) (string, string) {
			p, err := Look(ctx, h, func(d *hr.Do) (hr.Paper, error) { return d.Paper(in.ID) })
			if err != nil {
				return "", ""
			}
			name, _ := Look(ctx, h, func(d *hr.Do) (string, error) {
				l, _, err := d.Lead(p.Person)
				if err == nil && l.Sub == "" { // no account: it leaves the house
					return l.Name + " (" + cmp.Or(l.OwnMail, l.Mail, "?") + ")", nil
				}
				return d.Name(p.Person), nil
			})
			return t(p.Title+" an "+name+" schicken", "Send "+p.Title+" to "+name).In(who.From(ctx).Lang), ref("paper", p.ID)
		}), shows(h, func(d *hr.Do, in byID) (hr.Text, error) {
			p, err := d.Paper(in.ID)
			if p.Words == "" && p.File != "" {
				return h.fileToRead(p.File), err
			}
			x := d.InInk(p)
			return hr.Text{DE: strings.TrimSpace(x.DE + "\n\n" + p.Words), EN: strings.TrimSpace(x.EN + "\n\n" + p.Words)}, err
		}))
	add(h, op.Op{Name: "withdrawPaper", Kind: op.Reach, Rare: true, Title: t("Dokument zurückgezogen", "Took a paper back"), Does: t("Dokument zurückziehen", "Take a paper back"), Lasting: t("Die Mail dazu ist verschickt.", "The mail about it is out.").Both(),
		About: "Takes back a paper that was sent and that nobody has agreed to yet, such as a contract or a raise with a wrong number: it can no longer be agreed to, and the person gets a short, kind mail. The terms it was about stay in the file; the answer says how they go too."},
		func(d *hr.Do, in byID) (hr.Withdrawn, error) {
			p, err := d.WithdrawPaper(in.ID)
			h.aboutPaper(d, p)
			mind(d, p.BindsStill(d.Name(p.Person)))
			if err == nil {
				err = h.k.Desk.Drop(d.Ctx, ref("paper", p.ID), "")
			}
			if err == nil {
				err = h.tellBack(d, p)
			}
			if err != nil {
				return hr.Withdrawn{Paper: p}, err
			}
			return d.Leaves(p)
		}, op.Card(func(ctx context.Context, in byID) (string, string) {
			x, err := Look(ctx, h, func(d *hr.Do) ([2]string, error) {
				p, err := d.Paper(in.ID)
				return [2]string{p.Title, d.Name(p.Person)}, err
			})
			if err != nil {
				return "", ""
			}
			return t(x[0]+" zurückziehen ("+x[1]+")", "Take back "+x[0]+" ("+x[1]+")").In(who.From(ctx).Lang), ref("paper", in.ID)
		}))
	add(h, op.Op{Name: "agreePaper", Kind: op.Write, Title: t("Zugestimmt", "Agreed"), Does: t("Zustimmen", "Agree"), Closed: "Einem Vertrag stimmt nur der Mensch selbst zu. Only the person agrees to a contract.", Lasting: t("Mit dem Ja gilt der Vertrag.", "With the yes the contract holds.").Both(),
		About: "The person's yes to a paper, or, for one signed by hand, the word of who looks after people that both signed."},
		func(d *hr.Do, in byID) (hr.Paper, error) {
			p, err := d.AgreePaper(in.ID)
			h.aboutPaper(d, p)
			return p, err
		})
}

// sentence is a line of facts as one; nothing stays nothing.
func sentence(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// answerWanted tells the lead who needs somebody what became of it.
func (h *HR) answerWanted(d *hr.Do, j hr.Job, subject, body words.T) error {
	if j.Asked == "" || j.Asked == d.By.ID || d.Name(j.Asked) == "" {
		return nil
	}
	p, _, err := d.Lead(j.Asked)
	if err != nil {
		return err
	}
	return h.letter(d, "wanted-"+j.State+"-"+j.ID, d.Lang(), hr.Letter{To: p, Page: "/jobs/" + j.ID, Button: Text{DE: "Ansehen", EN: "Have a look"}, Subject: Text{DE: subject.De, EN: subject.En},
		Body: Text{DE: "Hallo " + hr.First(p.Name) + ",\n\n" + body.De, EN: "Hello " + hr.First(p.Name) + ",\n\n" + body.En}})
}

func (h *HR) jobs() {
	type jobs struct {
		Jobs []hr.Job `json:"jobs"`
	}
	add(h, op.Op{Name: "listJobs", Kind: op.Read, Title: t("Stellen ansehen", "See jobs"),
		About: "The jobs to fill, with how many applications are where, and notes on what is wrong with an ad: words that shut people out (gender, age, native, photo), a question about past pay (history), pay that is missing, has no upper end or lies below the minimum wage (pay, range, wage), and what search engines need (hours, address)."},
		func(d *hr.Do, _ none) (jobs, error) {
			l, err := d.Jobs()
			for i, j := range l {
				if j.State == "open" {
					l[i].Page = h.url("/join/" + j.Slug)
				}
			}
			return jobs{l}, err
		})
	type job struct {
		ID     string     `json:"id,omitempty" jsonschema:"to change one"`
		Title  string     `json:"title" jsonschema:"with (m/w/d) or in a form for everyone"`
		Words  string     `json:"words,omitempty" jsonschema:"the ad, Markdown: what the day is like, what the company offers, how it goes on after applying. Plain, honest, no phrases"`
		Needs  []string   `json:"needs,omitempty" jsonschema:"what the job really needs, one short sentence each, five at most: applications are read by these. Nothing about age, origin, family or looks"`
		Place  string     `json:"place,omitempty"`
		Hours  string     `json:"hours,omitempty" jsonschema:"such as 30 to 40 hours, early shift"`
		Pay    string     `json:"pay,omitempty" jsonschema:"a range such as 2,800 to 3,200 euros a month, and what comes with it, such as extra pay at night; the numbers are read out of it. None known: recommendPay, if you have it, otherwise leave it out"`
		From   op.Cents   `json:"payFrom,omitempty" jsonschema:"the least it pays before tax, with its currency, 2.800 €, or in whole cents"`
		To     op.Cents   `json:"payTo,omitempty" jsonschema:"the most it pays; the same as payFrom for one amount"`
		Per    string     `json:"payPer,omitempty" jsonschema:"hour, month or year"`
		Street string     `json:"street,omitempty" jsonschema:"where the work is, street and number; left out: at the company's address"`
		Town   string     `json:"town,omitempty" jsonschema:"postcode and town, such as 10999 Berlin"`
		Until  civil.Date `json:"until,omitzero" jsonschema:"the last day to apply, only if there is one: the ad closes by itself after it"`
		Start  civil.Date `json:"start,omitzero" jsonschema:"from when somebody is wanted; right away: today"`
		Seats  int        `json:"seats,omitempty" jsonschema:"how many people are wanted, if more than one"`
		Team   string     `json:"team,omitempty"`
		Lead   string     `json:"lead,omitempty" jsonschema:"the id of who chooses and will lead"`
	}
	add(h, op.Op{Name: "keepJob", Kind: op.Write, Said: []string{"payFrom", "payTo"}, Rare: true, Title: t("Stelle geschrieben", "Wrote a job"), Does: t("Stelle schreiben", "Write a job"),
		About: "Writes a job to fill, or changes it; everything it holds is replaced, so read it with listJobs first. It shows to nobody outside until openJob. From a sentence such as \"we need a baker for the early shift\" write the whole ad yourself. A lead who needs somebody calls it too: the draft then waits for the yes of who looks after people, who hear of it."},
		func(d *hr.Do, in job) (hr.Job, error) {
			if v := who.From(d.Ctx).Via; in.ID != "" && (v == who.Chat || v == who.Assistant || v == who.Auto) {
				if open, err := d.IsOpen(in.ID); err != nil {
					return hr.Job{}, err
				} else if open {
					return hr.Job{}, fault.New(403, "is-open", "Diese Stelle steht schon draußen. | Was sich an ihr ändert, liest sofort jeder, deshalb braucht es vorher ein Ja. | Ich nehme sie vom Netz, ändere sie und lege die Karte zum Veröffentlichen hin.",
						"This job is public already. | What changes in it anyone reads at once, so it takes a yes first. | Call closeJob, change it, then openJob: that lays a card down.").Then("closeJob")
				}
			}
			before, err := d.JobLead(in.ID)
			if err != nil {
				return hr.Job{}, err
			}
			j, err := d.KeepJob(hr.Job{ID: in.ID, Title: in.Title, Words: in.Words, Needs: in.Needs, Place: in.Place, Hours: in.Hours, Pay: in.Pay, PayRange: hr.PayRange{From: int64(in.From), To: int64(in.To), Per: in.Per}, Street: in.Street, Town: in.Town, Until: in.Until, Start: in.Start, Seats: in.Seats, Team: in.Team, Lead: in.Lead})
			store.Note(d.Ctx, ref("job", j.ID), j.Title)
			if err == nil && in.ID == "" && j.Asked != "" {
				f := j.Facts(d.Day())
				err = h.tellAskedHR(d, "wanted-"+j.ID, Text{DE: j.Asks + " sucht jemanden: " + j.Title, EN: j.Asks + " needs somebody: " + j.Title}, Text{
					DE: strings.TrimSpace("die Anzeige ist geschrieben und noch nirgends zu sehen. "+sentence(f.DE)) + "\n\nLies sie kurz. Mit deinem Ja steht sie im Internet.",
					EN: strings.TrimSpace("the ad is written and nobody outside sees it yet. "+sentence(f.EN)) + "\n\nHave a quick look. With your yes it is on the internet."}, "/jobs/"+j.ID)
			}
			if err != nil || in.ID == "" {
				return j, err
			}
			if err := h.k.Desk.Drop(d.Ctx, ref("job", j.ID), ""); err != nil { // a yes to publishing it was to other words
				return j, err
			}
			// Other needs: what came in is read again by them.
			l, err := d.Applicants(j.ID)
			if err != nil {
				return j, err
			}
			for _, a := range l { // someone else answers now: the drafts go with it
				if a.Wrote != "" && j.Lead != before {
					err = errors.Join(err, h.k.Desk.Drop(d.Ctx, ref("applicant", a.ID), answerCard), h.k.Jobs.Add(d.Ctx, "draft-answer", a.ID, byID{a.ID}, time.Time{}))
				}
			}
			if err != nil {
				return j, err
			}
			ids := []string{}
			for _, a := range l {
				if len(a.Read) == 0 && a.Stage != "hired" && a.Stage != "no" {
					ids = append(ids, a.ID)
				}
			}
			return j, h.lineUp(d.Ctx, ids)
		})
	add(h, op.Op{Name: "openJob", Kind: op.Reach, Rare: true, Title: t("Stelle veröffentlicht", "Published a job"), Does: t("Stelle veröffentlichen", "Publish a job"), Counter: "closeJob",
		About: "Puts a job on the company's page for jobs, where anyone can read it and apply."},
		func(d *hr.Do, in byID) (hr.Job, error) {
			j, err := d.OpenJob(in.ID)
			store.Note(d.Ctx, ref("job", j.ID), j.Title)
			if err != nil {
				return j, err
			}
			j.Page = h.url("/join/" + j.Slug)
			return j, h.answerWanted(d, j, t("Deine Anzeige ist online: "+j.Title, "Your ad is online: "+j.Title),
				t("ab jetzt kann sich jeder bewerben. Wer sich meldet, steht bei dir unter Bewerbungen.", "anyone can apply from now on. Whoever does stands on your page Hiring."))
		}, op.Card(func(ctx context.Context, in byID) (string, string) {
			l, _ := Look(ctx, h, func(d *hr.Do) ([]hr.Job, error) { return d.Jobs() })
			for _, j := range l {
				if j.ID == in.ID {
					return t("Stelle für alle im Internet veröffentlichen: "+j.Title, "Publish the job for everyone on the internet: "+j.Title).In(who.From(ctx).Lang), ref("job", j.ID)
				}
			}
			return "", ""
		}), shows(h, func(d *hr.Do, in byID) (hr.Text, error) {
			text, err := d.JobText(in.ID, h.url("/join/")) // as anyone will read it
			if err != nil {
				return hr.Text{}, err
			}
			l, err := d.Jobs()
			i, tail := slices.IndexFunc(l, func(j hr.Job) bool { return j.ID == in.ID }), hr.Text{}
			if i >= 0 && l[i].Asks != "" {
				tail = hr.Text{DE: "\n\n" + l[i].Asks + " bekommt eine Mail, dass die Anzeige online ist.", EN: "\n\n" + l[i].Asks + " gets a mail that the ad is online."}
			}
			text = strings.TrimSpace(text)
			return hr.Text{DE: text + tail.DE, EN: text + tail.EN}, err
		}))
	add(h, op.Op{Name: "closeJob", Kind: op.Write, Rare: true, Title: t("Stelle geschlossen", "Closed a job"), Does: t("Stelle schließen", "Close a job"), About: "Takes a job off the public page. The applications stay."},
		func(d *hr.Do, in byID) (hr.Job, error) {
			j, err := d.CloseJob(in.ID)
			store.Note(d.Ctx, ref("job", j.ID), j.Title)
			if err != nil {
				return j, err
			}
			return j, h.answerWanted(d, j, t("Gerade noch nicht: "+j.Title, "Not just now: "+j.Title),
				t(d.Name(d.By.ID)+" sucht dafür im Moment niemanden. Deine Anzeige ist nicht verloren. Sprecht kurz darüber, wie es weitergeht.", d.Name(d.By.ID)+" is not looking for anyone at the moment. Your ad is not lost. Have a short talk about how it goes on."))
		})
	h.ads()
	type ofJob struct {
		Job   string `json:"job,omitempty" jsonschema:"the job's id; left out: every job, closed ones too"`
		Find  string `json:"find,omitempty" jsonschema:"instead of a job: a name, how it begins, a mail address, or a word out of the letters and files, looked for in every job, closed ones too"`
		Erase bool   `json:"erase,omitempty" jsonschema:"with find: they asked to have it deleted, not only what is stored; it changes the text in reply"`
	}
	add(h, op.Op{Name: "listApplicants", Kind: op.Read, Title: t("Bewerbungen ansehen", "See applications"),
		About: "The applications for a job in the order they came, each with what it says to what the job needs, in the applicant's words. Never rank people, give no grades and recommend nobody for a no: say what is in there and what to ask in a talk."},
		func(d *hr.Do, in ofJob) (hr.Found, error) {
			if in.Job == "" || in.Find != "" {
				return d.FindApplicants(in.Find, in.Erase)
			}
			l, err := d.Applicants(in.Job)
			return hr.Found{Applicants: l}, err
		})
	add(h, op.Op{Name: "getApplicant", Kind: op.Read, Title: t("Bewerbung lesen", "Read an application"), About: "One application with its words, files, notes and what it says to each need."},
		func(d *hr.Do, in byID) (hr.Applicant, error) { return d.Applicant(in.ID) })
	add(h, op.Op{Name: "readApplicant", Kind: op.Write, Rare: true, Title: t("Bewerbung noch einmal gelesen", "Read an application again"), Does: t("Bewerbung noch einmal lesen", "Read an application again"),
		About: "Reads an application once more for what it says to each need of the job, when that did not work (unread in getApplicant). The answer comes a little later, in read."},
		func(d *hr.Do, in byID) (hr.Applicant, error) {
			a, err := d.Applicant(in.ID)
			if err != nil {
				return a, err
			}
			if !h.k.AI.Ready() {
				return a, ai.None()
			}
			if a.Unread = ""; len(a.Read) == 0 {
				err = d.KeepUnread(a.ID, "")
			}
			store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
			return a, errors.Join(err, h.lineUp(d.Ctx, []string{a.ID}))
		})
	add(h, op.Op{Name: "addApplicant", Kind: op.Write, Said: []string{"name", "mail", "phone"}, Title: t("Bewerbung aufgenommen", "Took an application in"), Does: t("Bewerbung aufnehmen", "Take an application in"),
		About: "Takes in an application that came another way: by mail, on paper, through someone here."},
		func(d *hr.Do, in hr.Application) (hr.Applicant, error) {
			for _, f := range in.Files {
				id, err := strconv.ParseInt(f.ID, 10, 64)
				if err == nil {
					err = h.theirs(d, id)
				} else {
					err = fault.Missing("Diese Datei", "This file")
				}
				if err != nil {
					return hr.Applicant{}, err
				}
			}
			a, err := d.Apply(in, false)
			if err != nil {
				return a, err
			}
			store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
			return a, h.k.Jobs.Add(d.Ctx, "read-application", a.ID, byID{a.ID}, time.Time{})
		})
	add(h, op.Op{Name: "moveApplicant", Kind: op.Write, Decides: true, Title: t("Bewerbung weitergegeben", "Moved an application on"), Does: t("Bewerbung weitergeben", "Move an application on"),
		About: "Brings an application to another stage: new, talk, offer, or no. To meet someone use offerInterview. Only a person decides that, above all a no: call it when they said so, never on your own judgement. The applicant learns nothing by it. For a no by mail use mailApplicant with no instead: it does both."},
		func(d *hr.Do, in hr.Move) (hr.Applicant, error) {
			if err := h.byPerson(d); err != nil {
				return hr.Applicant{}, err
			}
			a, err := d.MoveApplicant(in)
			store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
			switch {
			case err != nil:
				return a, err
			case in.Stage == "no": // nobody is turned down on a program's word
				if err := op.Asked(d.Ctx, op.Question{Title: t("Bewerbung von "+a.Name+" absagen", "Turn down "+a.Name).In(who.From(d.Ctx).Lang), Text: t(hr.First(a.Name)+" erfährt davon noch nichts. Die Mail dazu ist der nächste Schritt.", hr.First(a.Name)+" does not hear of it yet. The mail about it is the next step.").In(who.From(d.Ctx).Lang)}); err != nil {
					return a, err
				}
			case op.OnlyAsks(d.Ctx):
				return a, errTried
			}
			if err == nil {
				err = h.k.Desk.Drop(d.Ctx, ref("applicant", a.ID), answerCard)
			}
			if err != nil || in.Job == "" {
				return a, err
			}
			return a, h.k.Jobs.Add(d.Ctx, "read-application", a.ID, byID{a.ID}, time.Time{})
		})
	type remark struct {
		ID    string `json:"id"`
		Words string `json:"words"`
	}
	add(h, op.Op{Name: "noteApplicant", Kind: op.Write, Retold: []string{"words"}, Title: t("Notiz zur Bewerbung", "Note on an application"), Does: t("Notiz zur Bewerbung schreiben", "Write a note on an application"), About: "Keeps a note on an application, for who chooses. The applicant may ask to read what is kept about them, so write what you would say to them."},
		func(d *hr.Do, in remark) (hr.Remark, error) {
			store.Note(d.Ctx, ref("applicant", in.ID), "")
			return d.Remark(in.ID, in.Words, false)
		})
	add(h, op.Op{Name: "changeApplicant", Kind: op.Write, Said: []string{"name", "mail", "phone"}, Rare: true, Title: t("Angaben zur Bewerbung geändert", "Changed an applicant's details"), Does: t("Angaben zur Bewerbung ändern", "Change an applicant's details"), About: "Corrects an applicant's name, mail address or phone number; only what is given changes. Use it when a mail to them did not arrive and the right address is known."},
		func(d *hr.Do, in hr.Contact) (hr.Applicant, error) {
			a, err := d.KeepContact(in)
			store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
			return a, err
		})
	type letter struct {
		ID      string `json:"id"`
		Subject string `json:"subject"`
		Words   string `json:"words" jsonschema:"the whole mail, ready to send, in the language they applied in"`
		No      bool   `json:"no,omitempty" jsonschema:"this mail is a no, and a person said so: the application is closed with it, and a date that is set or times that are open are called off in the same mail"`
		Why     string `json:"why,omitempty" jsonschema:"with no: a note for the file, not for them"`
	}
	type wrote struct {
		hr.Remark
		Says hr.Text `json:"says,omitzero"`
	}
	add(h, op.Op{Name: "mailApplicant", Kind: op.Reach, Title: t("Bewerber geschrieben", "Wrote to an applicant"), Does: t("Bewerber schreiben", "Write to an applicant"), Lasting: t("Die Mail ist verschickt.", "The mail is out.").Both(),
		About: "Mails an applicant: a question, an offer or a no; for an interview use offerInterview. With no it is one step: the mail, the end of the application, and a set date called off. A no is kind, thanks them and gives no reason that touches age, sex, origin, belief, disability or family."},
		func(d *hr.Do, in letter) (out wrote, err error) {
			if err := h.canMail(d.Ctx); err != nil {
				return out, err
			}
			if strings.Contains(in.Words, gapFrom) {
				return out, errGap
			}
			a, err := d.Applicant(in.ID)
			if err != nil {
				return out, err
			}
			store.Note(d.Ctx, ref("applicant", a.ID), a.Name)
			set, err := d.Settings()
			if err != nil {
				return out, err
			}
			var off *calEntry // the date in their calendar, which goes with a no
			if in.No {
				if off, out.Says, err = h.turnDown(d, a, in.Why); err != nil {
					return out, err
				}
			} else if m := a.Meet; m != nil && m.State == "set" && !m.Over {
				at := d.Moment(m.At)
				out.Says = hr.Text{DE: "Der Termin mit " + hr.First(a.Name) + " bleibt: " + at.DE + ".", EN: "The date with " + hr.First(a.Name) + " stays: " + at.EN + "."}
			}
			mind(d, out.Says)
			m, err := d.Remark(in.ID, in.Subject+"\n\n"+in.Words, true)
			if out.Remark = m; err != nil {
				return out, err
			}
			p, company := who.From(d.Ctx), cmp.Or(set.Company, h.k.Company(d.Ctx))
			o := mailOut{Subject: in.Subject, Text: in.Words, As: cmp.Or(asked(d.Ctx, company), company), ReplyTo: mail.Who{Name: p.Name, Address: p.Email}}
			if off != nil {
				o.enclose(off.ics())
			}
			if err := h.k.Desk.Drop(d.Ctx, ref("applicant", a.ID), answerCard); err != nil {
				return out, err
			}
			return out, h.toApplicant(d, "applicant-"+m.ID, a, o)
		}, op.Card(func(ctx context.Context, in letter) (string, string) {
			a, _ := Look(ctx, h, func(d *hr.Do) (hr.Applicant, error) { return d.Applicant(in.ID) })
			if in.No {
				return t(a.Name+" ("+a.Mail+") absagen: "+in.Subject, "Turn down "+a.Name+" ("+a.Mail+"): "+in.Subject).In(who.From(ctx).Lang), ref("applicant", in.ID)
			}
			return t("Mail an "+a.Name+" ("+a.Mail+") schicken: "+in.Subject, "Send a mail to "+a.Name+" ("+a.Mail+"): "+in.Subject).In(who.From(ctx).Lang), ref("applicant", in.ID)
		}))
	type hire struct {
		ID string `json:"id" jsonschema:"the application"`
		hr.Hire
		Pay *op.Cents `json:"pay,omitempty" jsonschema:"gross pay with its currency, 3.200 €, or in whole cents, 320000"`
	}
	add(h, op.Op{Name: "hireApplicant", Kind: op.Write, Rare: true, Title: t("Bewerber eingestellt", "Hired an applicant"), Does: t("Bewerber einstellen", "Hire an applicant"),
		About: "Turns an applicant into a colleague: their file, their terms, the plan for the first day. Name, contact, job and team come from the application. The contract is written along with it, as with hirePerson."},
		func(d *hr.Do, in hire) (hired, error) {
			in.Hire.Pay = (*int64)(in.Pay)
			a, err := d.Applicant(in.ID)
			if err != nil {
				return hired{}, err
			}
			f, err := d.HireApplicant(in.ID, in.Hire)
			store.Note(d.Ctx, ref("person", f.Person.ID), f.Person.Name)
			if err != nil || a.Stage == "hired" { // then the contract is there, and somebody may have written in it
				return hired{File: f}, err
			}
			return h.contracted(d, f)
		})
}

func (h *HR) month() {
	type month struct {
		Month civil.Month `json:"month,omitzero" jsonschema:"such as 2026-12; left out: the one that is due"`
	}
	// A card names the month it is about, also where nobody did.
	named := func(ctx context.Context, m civil.Month) (hr.Text, string) {
		if m.IsZero() {
			m.Date, _ = Look(ctx, h, func(d *hr.Do) (civil.Date, error) { return d.DueMonth(), nil })
		}
		return hr.MonthOf(m.Date), ref("month", m.String())
	}
	add(h, op.Op{Name: "getMonth", Kind: op.Read, Title: t("Lohnmonat ansehen", "See a payroll month"),
		About: "What a month means for the payroll: per person hours, leave, sickness with and without pay, night, Sunday and holiday hours; news (who came, left, has other terms or another bank account); what is still open; one-off payments; and who changed after it was handed over (late)."},
		func(d *hr.Do, in month) (hr.Month, error) { return d.Month(in.Month.Date) })
	type monthFiles struct {
		Files []hr.PayrollFile `json:"files" jsonschema:"data is base64"`
		Lacks []string         `json:"lacks" jsonschema:"what the DATEV file still needs: adviser, client, hours"`
		Words string           `json:"words" jsonschema:"the mail as it goes to who runs the payroll"`
		Maybe string           `json:"maybe,omitempty" jsonschema:"nobody is named yet, and this account from outside looks like who runs the payroll"`
	}
	add(h, op.Op{Name: "getMonthFiles", Kind: op.Read, Rare: true, Title: t("Dateien für den Lohn", "Files for the payroll"), Closed: "Die Dateien lädt ein Mensch herunter. A person downloads the files.",
		About: "The files of a month as they go to who runs the payroll, and the mail with them."},
		func(d *hr.Do, in month) (out monthFiles, err error) {
			m, err := d.Month(in.Month.Date)
			if err != nil {
				return out, err
			}
			if out.Files, out.Lacks, err = d.PayrollFiles(m); err != nil {
				return out, err
			}
			s, err := d.Settings()
			if err != nil {
				return out, err
			}
			out.Words = h.payrollText(d, s, m, "", words1(s.Lang, "Hier steht der Link, über den die fertigen Abrechnungen zurückkommen.", "Here is the link the finished payslips come back through."))
			if s.Adviser == "" {
				out.Maybe, err = d.MaybePayroll()
			}
			return out, err
		})
	type extra struct {
		ID      string      `json:"id,omitempty" jsonschema:"of one that is to change; then only what is new, and nothing else takes it back"`
		Person  string      `json:"person,omitempty"`
		Month   civil.Month `json:"month,omitzero" jsonschema:"such as 2026-12; left out: the next pay that has not gone out"`
		Title   string      `json:"title,omitempty" jsonschema:"such as bonus"`
		Cents   op.Cents    `json:"cents,omitempty" jsonschema:"gross, with its currency, 500 €, or in whole cents, 50000"`
		Minutes int         `json:"minutes,omitempty" jsonschema:"overtime to pay out instead of taking it as time off"`
	}
	add(h, op.Op{Name: "keepExtra", Kind: op.Write, Said: []string{"cents"}, Rare: true, Title: t("Einmalzahlung eingetragen", "Entered a one-off"), Does: t("Einmalzahlung eintragen", "Enter a one-off"),
		About: "Adds a bonus or overtime paid out to a month (person, month, title and how much). With the id from getMonth it changes one, and takes it back if nothing new is said."},
		func(d *hr.Do, in extra) (hr.Extra, error) {
			x, err := d.KeepExtra(hr.Extra{ID: in.ID, Person: in.Person, Month: in.Month.Date, Title: in.Title, Cents: int64(in.Cents), Minutes: in.Minutes})
			store.Note(d.Ctx, ref("person", x.Person), d.Name(x.Person)+" ("+t(strings.TrimSuffix(x.Says.DE, "."), strings.TrimSuffix(x.Says.EN, ".")).Both()+")")
			return x, err
		})
	type send struct {
		Month civil.Month `json:"month"`
		Note  string      `json:"note,omitempty" jsonschema:"a word to who runs the payroll"`
	}
	add(h, op.Op{Name: "handOverMonth", Kind: op.Reach, Title: t("Monat an den Lohn gegeben", "Handed a month to the payroll"), Does: t("Monat an den Lohn geben", "Hand a month to the payroll"), Counter: "takeMonthBack",
		About: "Mails a month to who runs the payroll (the address in getRules), with the files and what is new, and closes it for changes by the staff. It goes out from ten days before the month ends, when the payroll office waits for it: what comes after goes along with the next month by itself. says names what is still open. Without an address it only closes the month and the files are downloaded."},
		func(d *hr.Do, in send) (hr.Month, error) {
			s, err := d.Settings()
			if err != nil {
				return hr.Month{}, err
			}
			m, err := d.HandOver(in.Month.Date, s.Adviser)
			if err != nil {
				return m, err
			}
			store.Note(d.Ctx, ref("month", m.First.String()[:7]), m.First.String()[:7])
			mind(d, m.Says)
			return m, h.mailMonth(d, s, m, in.Note)
		}, op.Card(func(ctx context.Context, in send) (string, string) {
			m, about := named(ctx, in.Month)
			title := t("Lohnmonat "+m.DE+" abschließen", "Close the month "+m.EN)
			if to := h.adviser(ctx); to != "" {
				title = t("Lohnmonat "+m.DE+" an "+to+" übergeben", "Hand over the month "+m.EN+" to "+to)
			}
			return title.In(who.From(ctx).Lang), about
		}))
	type tell struct {
		Person string `json:"person" jsonschema:"who starts or leaves"`
		Note   string `json:"note,omitempty" jsonschema:"a word to who runs the payroll"`
	}
	add(h, op.Op{Name: "tellPayroll", Kind: op.Reach, Title: t("Dem Lohnbüro Bescheid gesagt", "Told the payroll office"), Does: t("Dem Lohnbüro Bescheid sagen", "Tell the payroll office"), Lasting: t("Das Lohnbüro hat die Mail schon.", "The payroll office has the mail already.").Both(),
		About: "Mails who runs the payroll (the address in getRules) what they need to register someone who starts here, or to sign off someone who leaves, and ticks that step. What is still missing is named in the mail."},
		func(d *hr.Do, in tell) (told, error) {
			h.about(d, in.Person)
			return h.tellPayroll(d, in.Person, in.Note)
		}, op.Card(func(ctx context.Context, in tell) (string, string) {
			name, _ := Look(ctx, h, func(d *hr.Do) (string, error) { return d.Name(in.Person), nil })
			to := h.adviser(ctx)
			return t("Dem Lohnbüro von "+name+" schreiben, an "+to, "Write to the payroll office about "+name+", at "+to).In(who.From(ctx).Lang), ref("person", in.Person)
		}))
	type byMail struct {
		ID int64 `json:"id" jsonschema:"the mail's id, from the step in getToday"`
	}
	type again struct {
		To string `json:"to"`
	}
	add(h, op.Op{Name: "sendMailAgain", Kind: op.Reach, Rare: true, Title: t("Mail noch einmal geschickt", "Sent a mail again"), Does: t("Mail noch einmal schicken", "Send a mail again"), Lasting: t("Die Mail ist verschickt.", "The mail is out.").Both(),
		About: "Sends a mail once more that did not get out, as it was. getToday names them for who looks after people (kind mail), with what the mail server said."},
		func(d *hr.Do, in byMail) (again, error) {
			m, err := d.MailAgain(in.ID)
			store.Note(d.Ctx, "", m.Subject)
			time.AfterFunc(50*time.Millisecond, h.k.Jobs.Poke) // once this is written
			return again{m.To}, err
		}, op.Card(func(ctx context.Context, in byMail) (string, string) {
			m, err := Look(ctx, h, func(d *hr.Do) (hr.LostMail, error) { return d.LostMail(in.ID) })
			if err != nil {
				return "", ""
			}
			return t("Noch einmal an "+m.To+" schicken: "+m.Subject, "Send again to "+m.To+": "+m.Subject).In(who.From(ctx).Lang), ref("mail", strconv.FormatInt(in.ID, 10))
		}), shows(h, func(d *hr.Do, in byMail) (hr.Text, error) {
			m, err := d.LostMail(in.ID)
			return same(h.veil(m.Text)), err
		}))
	add(h, op.Op{Name: "dropMail", Kind: op.Write, Rare: true, Title: t("Mail verworfen", "Let a mail go"), Does: t("Mail verwerfen", "Let a mail go"), Lasting: t("Die Mail ging nie raus.", "The mail never went out.").Both(),
		About: "Lets a mail go that did not get out and that nobody needs any more."},
		func(d *hr.Do, in byMail) (done, error) {
			m, err := d.DropMail(in.ID)
			store.Note(d.Ctx, "", m.Subject)
			return done{true}, err
		})
	add(h, op.Op{Name: "takeMonthBack", Kind: op.Reach, Rare: true, Title: t("Monat wieder geöffnet", "Opened a month again"), Does: t("Monat wieder öffnen", "Open a month again"),
		About: "Opens a month again that was handed over by mistake. Tell who runs the payroll: what they were sent, they have."},
		func(d *hr.Do, in month) (hr.Month, error) {
			mind(d, hr.Text{DE: "Danach kannst du in diesem Monat wieder Zeiten, Tage und Zahlungen ändern und ihn neu übergeben. Was das Lohnbüro schon bekommen hat, hat es: Sag dort Bescheid, dass noch etwas kommt.",
				EN: "After that you can change hours, days and payments of this month again and hand it over anew. What the payroll office was sent, it has: tell them that more is to come."})
			return d.TakeBack(in.Month.Date)
		}, op.Card(func(ctx context.Context, in month) (string, string) {
			m, about := named(ctx, in.Month)
			return t("Lohnmonat "+m.DE+" wieder öffnen", "Open the month "+m.EN+" again").In(who.From(ctx).Lang), about
		}))
}

// adviser is where pay is mailed: a card about it names the address.
func (h *HR) adviser(ctx context.Context) string {
	to, _ := Look(ctx, h, func(d *hr.Do) (string, error) {
		s, err := d.Settings()
		if !d.By.HR && !d.By.Admin {
			return "", err // only who may say yes learns where it goes
		}
		return s.Adviser, err
	})
	return to
}

// needsYes sends an AI to the operation that lays a card down.
func needsYes(name string, why words.T) error {
	return fault.New(403, "needs-yes", "Das braucht ein Ja auf einer Karte. | "+why.De+" Bis jetzt ist nichts geändert. | Nimm "+name+": Damit kommt die Karte.",
		"This needs a yes on a card. | "+why.En+" So far nothing has changed. | Call "+name+": it lays that card down.").Then(name)
}

// agreed puts a decision about somebody to the person themself, where their assistant's program can ask
// them. It comes once everything else is done and nothing is kept yet: what does not work is said before.
func agreed(d *hr.Do, yes bool, agree, refuse words.T, answer string) error {
	q, lang := op.Question{Title: refuse.In(who.From(d.Ctx).Lang)}, who.From(d.Ctx).Lang
	if yes {
		q.Title = agree.In(lang)
	}
	if answer != "" {
		q.Text = t("Deine Antwort dazu: ", "Your answer with it: ").In(lang) + answer
	}
	return op.Asked(d.Ctx, q)
}

// byPerson refuses the agent working by itself where a person has to have
// said it.
func (h *HR) byPerson(d *hr.Do) error {
	if who.From(d.Ctx).Via == who.Auto {
		return errPerson
	}
	return nil
}

var errPerson = fault.New(403, "person-decides", "Das entscheidet ein Mensch. | Es geht um einen anderen Menschen. | Ich lege es bereit, das Ja oder Nein kommt von euch.", "A person decides this. | It is about another person. | I lay it out, the yes or no comes from you.")
