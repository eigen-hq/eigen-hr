package hr

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/law"
)

// Education leave: paid days off for a course, by the law of the state
// somebody works in (internal/law/education.go). It costs no leave, and a
// company may only say no for the reasons the law names.

// Course is what an education leave is for.
type Course struct {
	Absence  string     `json:"-"`
	Person   string     `json:"-"`
	Title    string     `json:"title,omitempty"`
	File     string     `json:"file,omitempty"` // the paper that says the state recognizes it; none: still missing
	Asked    civil.Date `json:"-"`
	AnswerBy civil.Date `json:"answerBy,omitzero"`
	Silence  bool       `json:"silence,omitempty"` // no answer by then is a yes
}

const courseCols = `absence, person, title, file, asked, answer_by, silence`

func scanCourse(r scanner) (c Course, err error) {
	return c, r.Scan(&c.Absence, &c.Person, &c.Title, &c.File, &c.Asked, &c.AnswerBy, &c.Silence)
}

func (d *Do) course(absence string) (Course, bool, error) {
	return one(d, scanCourse, `SELECT `+courseCols+` FROM courses WHERE absence = ?`, absence)
}

// StudyLook is what the law gives for a course, before it is asked for.
type StudyLook struct {
	Name     string     `json:"name"` // what the state calls it
	Right    bool       `json:"right"`
	Lacks    []string   `json:"lacks,omitempty"` // what keeps it from being a right: open, new, small, late, few, full, civic, proof
	AnswerBy civil.Date `json:"answerBy,omitzero"`
	Silence  bool       `json:"silence,omitempty"`
	Says     Text       `json:"says"` // for the person who asks

	safe  bool // what the company needs is no reason for a no
	right law.StudyRight
	law   law.Study
}

// study holds a wish for a course against the law of the state.
func (d *Do) study(p Person, c calendar, k Ask, days float64) (*StudyLook, error) {
	s, ok := law.StudyIn(c.state, k.First)
	if !ok {
		return nil, fault(409, "no-study", Text{"Bildungszeit gibt es in eurem Bundesland nicht.", "Your state has no education leave."}, Text{"Dort gibt kein Gesetz bezahlte Tage für einen Kurs.", "No law there gives paid days for a course."}, Text{"Frag nach einer Fortbildung, darüber entscheidet die Firma.", "Ask for training instead, the company decides on that."}, "askLeave")
	}
	ask := law.Course{Asked: d.today(), First: k.First, Start: p.Start, Days: days, Proof: k.File != 0}
	if k.again.ID != "" {
		x, ok, err := d.course(k.again.ID)
		if err != nil {
			return nil, err
		}
		if ok {
			ask.Asked, ask.Proof = x.Asked, ask.Proof || x.File != ""
		}
	}
	at, _ := c.job.At(k.First)
	ask.Week = at.Pattern.Days()
	for _, t := range c.terms {
		if !t.Since.After(k.First) {
			ask.Trainee = t.Kind == "trainee"
		}
	}
	var err error
	if ask.Staff, err = d.workers(); err != nil {
		return nil, err
	}
	span := s.Span(k.First)
	year := civil.Span{From: civil.YearStart(k.First.Year()), To: civil.YearEnd(k.First.Year())}
	l, err := list(d, scanAbsence, `SELECT `+absenceCols+` FROM absences WHERE kind = 'education' AND id <> ? AND last >= ? AND first <= ? AND (state = 'yes' OR state = 'asked' AND person = ?)`, k.again.ID, span.From, span.To, p.ID)
	if err != nil {
		return nil, err
	}
	of := map[string]calendar{}
	for _, a := range l {
		if a.Person == p.ID {
			ask.Had += math.Ceil(c.days(a, a.span(d.today())))
			continue
		}
		cut, ok := a.span(d.today()).Cut(year)
		if !ok || s.Full == nil {
			continue
		}
		x, seen := of[a.Person]
		if !seen {
			q, err := d.person(a.Person)
			if err != nil {
				return nil, err
			}
			if x, err = d.calendar(q); err != nil {
				return nil, err
			}
			of[a.Person] = x
			ask.Others.People++
		}
		ask.Others.Days += math.Ceil(x.days(a, cut))
	}
	r := s.Right(ask)
	out := &StudyLook{Name: s.Name, Right: len(r.Lacks) == 0, Lacks: r.Lacks, AnswerBy: r.AnswerBy, Silence: r.Silence, safe: ask.Trainee && s.Trainee.Safe, right: r, law: s}
	name, err := d.answersName(p)
	if err != nil {
		return nil, err
	}
	who := Text{"Die Firma", "The company"}
	if name != "" {
		who = Text{first(name), first(name)}
	}
	out.Says = studySay(s, r, ask, who)
	return out, nil
}

// studyName is what paid days for a course are called here: by the state of the
// company, or of someone who works in another one. None of them has them: empty.
func (d *Do) studyName(s Settings) (string, error) {
	if x, ok := law.StudyIn(s.Region, d.today()); ok {
		return x.Name, nil
	}
	l, err := list(d, text, `SELECT DISTINCT region FROM people WHERE region <> ''`)
	for _, r := range l {
		if x, ok := law.StudyIn(civil.State(r), d.today()); ok {
			return x.Name, nil
		}
	}
	return "", err
}

// waitCourses asks who wants to go to a course for the paper that is missing.
func (d *Do) waitCourses() ([]Wait, error) {
	l, err := list(d, scanCourse, `SELECT `+courseCols+` FROM courses c WHERE person = ? AND file = '' AND EXISTS (SELECT 1 FROM absences WHERE id = c.absence AND state = 'asked')`, d.By.ID)
	out := []Wait{}
	for _, c := range l {
		out = append(out, Wait{ID: "course-" + c.Absence, Kind: "course", Person: c.Person, Title: Text{"Für deinen Kurs fehlt noch die Anerkennung", "Your course still needs its recognition"},
			Why: Text{"Sie sagt, dass euer Bundesland den Kurs anerkennt. Du bekommst sie vom Anbieter, ein Foto genügt. Erst damit hast du ein Recht auf die Tage.", "It says that your state recognizes the course. You get it from who runs it, a photo is enough. Only with it do you have a right to the days."},
			Do:  &Act{Label: Text{"Foto zeigen", "Show a photo"}, Page: "/leave?course=" + c.Absence}, Page: "/leave"})
	}
	return out, err
}

// workers are the people here today as the law counts them, without who runs
// the company.
func (d *Do) workers() ([]law.Head, error) {
	type row struct {
		p Person
		law.Head
	}
	l, err := list(d, func(r scanner) (x row, err error) {
		var kind string
		var week law.Pattern
		err = r.Scan(&x.p.Title, &kind, js[law.Pattern]{&week})
		x.Head = law.Head{Weekly: week.Weekly(), Trainee: kind == "trainee"}
		return x, err
	}, `SELECT p.title, t.kind, t.week FROM people p JOIN terms t ON t.rid = (SELECT rid FROM terms WHERE person = p.id AND since <= ?1 ORDER BY since DESC LIMIT 1)
		WHERE p.start <> '' AND p.start <= ?1 AND (p.end = '' OR p.end >= ?1)`, d.today())
	out := []law.Head{}
	for _, x := range l {
		if !boss(x.p) {
			out = append(out, x.Head)
		}
	}
	return out, err
}

// studySay tells who asks what the law gives and what happens now.
func studySay(s law.Study, r law.StudyRight, c law.Course, who Text) Text {
	if slices.Contains(r.Lacks, law.StudyOpen) {
		return Text{"Dein Bundesland gibt dafür bezahlte Tage. Die Regeln ändern sich dort gerade, deshalb rechne ich hier nichts aus. Frag den Anbieter des Kurses, was jetzt gilt. " + who.DE + " entscheidet dann.",
			"Your state gives paid days for this. The rules there are changing, so I work nothing out here. Ask who runs the course what holds now. " + who.EN + " then decides."}
	}
	n, per := daysText(r.Days), Text{"im Jahr", "a year"}
	switch {
	case c.Trainee && s.Trainee.All:
		per = Text{"in deiner Ausbildung", "in your apprenticeship"}
	case s.Years == 2 && (!c.Trainee || s.Trainee.Days == s.Days):
		per = Text{"in zwei Jahren", "in two years"}
	}
	t := Text{"Dafür hast du " + n.DE + " " + per.DE + ", bezahlt und zusätzlich zum Urlaub.", "You have " + n.EN + " " + per.EN + " for this, paid and on top of your leave."}
	add := func(de, en string) { t.DE, t.EN = t.DE+" "+de, t.EN+" "+en }
	if left := daysText(r.Left); c.Had > 0 && r.Left == 1 {
		add("Davon ist noch ein Tag frei.", "One of these is still free.")
	} else if c.Had > 0 && r.Left > 0 {
		add("Davon sind noch "+left.DE+" frei.", "Of these "+left.EN+" are still free.")
	}
	lack := ""
	if i := slices.IndexFunc(r.Lacks, func(l string) bool { return l != law.StudyProof }); i >= 0 {
		lack = r.Lacks[i]
	}
	can := Text{" Fragen kannst du trotzdem.", " You can ask all the same."}
	switch lack {
	case law.StudyNew:
		add("Sicher ist es für Kurse ab dem "+long(r.New).DE+"."+can.DE, "It is certain for courses from "+long(r.New).EN+" on."+can.EN)
	case law.StudySmall:
		add("Verlangen kannst du es nicht, dafür arbeiten bei euch zu wenige Leute."+can.DE, "You cannot demand it, as too few people work here."+can.EN)
	case law.StudyLate:
		d := long(c.Asked.Add(7*s.Weeks + 1))
		add(fmt.Sprintf("Fragen muss man %d Wochen vorher, für diese Tage ist es zu spät. Sicher ist ein Kurs ab dem %s, für einen früheren braucht es ein Ja.", s.Weeks, d.DE), fmt.Sprintf("One has to ask %d weeks ahead, for these days it is too late. A course from %s on is certain, a sooner one needs a yes.", s.Weeks, d.EN))
	case law.StudyFew:
		add("Dieser Kurs dauert länger. Für den Rest nimm Urlaub, oder frag, ob es trotzdem geht.", "This course takes longer. Take leave for the rest, or ask whether it works all the same.")
	case law.StudyFull:
		add("Dieses Jahr waren schon viele von euch bei einem Kurs, deshalb ist auch ein Nein möglich."+can.DE, "Many of you went to a course this year already, so a no is possible too."+can.EN)
	case law.StudyInside:
		add("In der Ausbildung gilt das nur für Kurse zu Politik und Ehrenamt, nicht für den Beruf."+can.DE, "In an apprenticeship it only holds for courses on politics and volunteering, not for the job."+can.EN)
	default:
		by := long(r.AnswerBy)
		proof := slices.Contains(r.Lacks, law.StudyProof)
		switch {
		case proof:
			add("Es fehlt nur noch die Anerkennung vom Land. Die gibt dir der Anbieter des Kurses, ein Foto genügt.", "Only the state's recognition is missing. Who runs the course gives it to you, a photo is enough.")
		case r.AnswerBy.IsZero():
			add(who.DE+" antwortet dir bald. Ein Nein braucht einen Grund aus dem Gesetz.", who.EN+" answers you soon. A no needs a reason from the law.")
		case r.Silence:
			add(who.DE+" antwortet bis zum "+by.DE+". Kommt bis dahin nichts, gilt es als Ja.", who.EN+" answers by "+by.EN+". If nothing comes by then, it counts as a yes.")
		default:
			add(who.DE+" antwortet bis zum "+by.DE+".", who.EN+" answers by "+by.EN+".")
		}
	}
	return t
}

// keepCourse writes down what an education leave is for.
func (d *Do) keepCourse(a Absence, k Ask, s *StudyLook) (Course, error) {
	c := Course{Absence: a.ID, Person: a.Person, Title: strings.TrimSpace(k.Course), Asked: d.today(), AnswerBy: s.AnswerBy, Silence: s.Silence}
	if k.File != 0 {
		c.File = fmt.Sprint(k.File)
		if err := d.keepFile(c.File); err != nil {
			return c, err
		}
	}
	return c, d.exec(`INSERT INTO courses (`+courseCols+`) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (absence) DO UPDATE SET title = excluded.title, file = excluded.file, asked = excluded.asked, answer_by = excluded.answer_by, silence = excluded.silence`, c.Absence, c.Person, c.Title, c.File, c.Asked, c.AnswerBy, c.Silence)
}

// ShowCourse adds the paper that was missing when somebody asked. From this
// day on the law counts the time for an answer. The name counts only where
// nobody gave one.
func (d *Do) ShowCourse(id string, file int64, name string) (Absence, error) {
	a, err := d.absence(id)
	if err != nil {
		return a, err
	}
	c, ok, err := d.course(id)
	if err != nil || !ok || a.Person != d.By.ID && !d.By.HR {
		if err == nil {
			err = notFound("Diesen Kurs", "This course")
		}
		return a, err
	}
	p, err := d.person(a.Person)
	if err != nil {
		return a, err
	}
	cal, err := d.calendar(p)
	if err != nil {
		return a, err
	}
	k := Ask{Person: p.ID, Kind: a.Kind, First: a.First, Last: a.Last, Course: cmp.Or(c.Title, name), File: file, again: a}
	if err := d.exec(`UPDATE courses SET asked = ? WHERE absence = ?`, d.today(), id); err != nil {
		return a, err
	}
	s, err := d.study(p, cal, k, cal.days(a, a.span(d.today())))
	if err != nil {
		return a, err
	}
	c, err = d.keepCourse(a, k, s)
	a.Course = &c
	return a, err
}

// mayCourse: the paper is open to whose it is and to who decides on it.
func (d *Do) mayCourse(file string) (bool, error) {
	who, ok, err := one(d, text, `SELECT person FROM courses WHERE file = ?`, file)
	if err != nil || !ok || who == d.By.ID {
		return ok && err == nil, err
	}
	p, err := d.person(who)
	if err != nil {
		return false, err
	}
	return d.leads(p)
}

// adviseCourse tells who decides what the law says about a course, and when a
// no is open to them.
func (d *Do) adviseCourse(p Person, a Absence, l Look, team *Snag) (Text, error) {
	c, _, err := d.course(a.ID)
	if err != nil {
		return Text{}, err
	}
	name := first(p.Name)
	t := Text{}
	add := func(de, en string) { t.DE, t.EN = t.DE+" "+de, t.EN+" "+en }
	if c.Title != "" {
		add("Es geht um „"+c.Title+"“.", "It is about “"+c.Title+"”.")
	}
	why := ""
	if l.Study == nil {
		why = law.StudyOpen // the days could not be looked at again
	} else if len(l.Study.Lacks) > 0 {
		why = l.Study.Lacks[0]
	}
	free := Text{" Du entscheidest also frei.", " So you decide freely."}
	switch why {
	case "":
		add("Darauf hat "+name+" ein Recht: bezahlte Tage, die keinen Urlaub kosten.", name+" has a right to this: paid days that cost no leave.")
		if l.Study.safe {
			add("Weil "+name+" in der Ausbildung ist, zählt viel Arbeit nicht als Grund für ein Nein.", "As "+name+" is in an apprenticeship, a lot of work is no reason for a no.")
		} else {
			add("Nein sagen kannst du nur, wenn es im Betrieb wirklich nicht geht oder schon zugesagter Urlaub von anderen vorgeht.", "You can only say no if work really cannot do without, or if leave agreed with others comes first.")
		}
		if c.Silence {
			add("Ohne Antwort bis zum "+long(c.AnswerBy).DE+" gilt es als Ja.", "Without an answer by "+long(c.AnswerBy).EN+" it counts as a yes.")
		} else if !c.AnswerBy.IsZero() {
			add("Die Antwort ist bis zum "+long(c.AnswerBy).DE+" fällig.", "The answer is due by "+long(c.AnswerBy).EN+".")
		}
	case law.StudyProof:
		add("Die Anerkennung vom Land fehlt noch. Mit ihr hat "+name+" ein Recht auf die Tage, bezahlt und ohne Urlaub dafür zu nehmen.", "The state's recognition is still missing. With it "+name+" has a right to the days, paid and without taking leave.")
	case law.StudyOpen:
		add("Euer Bundesland gibt dafür bezahlte Tage, aber die Regeln ändern sich dort gerade. Frag nach, bevor du Nein sagst.", "Your state gives paid days for this, but the rules there are changing. Ask before you say no.")
	case law.StudyNew:
		add("Ein Recht darauf hat "+name+" erst für Kurse ab dem "+long(l.Study.right.New).DE+"."+free.DE, name+" only has a right to it for courses from "+long(l.Study.right.New).EN+" on."+free.EN)
	case law.StudySmall:
		add("Ein Recht darauf gibt es bei euch nicht, dafür seid ihr zu wenige."+free.DE, "There is no right to it here, you are too few for that."+free.EN)
	case law.StudyLate:
		add(fmt.Sprintf("Fragen muss man %d Wochen vorher, das hier kam später.", l.Study.law.Weeks)+free.DE, fmt.Sprintf("One has to ask %d weeks ahead, this came later.", l.Study.law.Weeks)+free.EN)
	case law.StudyFew:
		add("So viele Tage gibt das Gesetz nicht."+free.DE, "The law does not give that many days."+free.EN)
	case law.StudyFull:
		add("Ihr habt dieses Jahr schon so viele Kurstage gegeben, wie das Gesetz verlangt."+free.DE, "You have given as many days for courses this year as the law asks for."+free.EN)
	case law.StudyInside:
		add("In der Ausbildung gilt das Recht nur für Kurse zu Politik und Ehrenamt. Ist es so einer, sag Ja.", "In an apprenticeship the right only holds for courses on politics and volunteering. If it is one, say yes.")
	}
	if team != nil {
		add("Am "+short(team.Day).DE+" fehlen auch "+and(team.Who, "und")+".", and(team.Who, "and")+" will be away on "+short(team.Day).EN+" too.")
		if len(team.Who) == 1 {
			t.DE = strings.Replace(t.DE, " fehlen auch ", " fehlt auch ", 1)
		}
	}
	return Text{strings.TrimSpace(t.DE), strings.TrimSpace(t.EN)}, nil
}

// courses is the law's own yes: where silence counts as one, a course nobody
// answered on in time is agreed on.
func (r *round) courses() error {
	l, err := list(r.Do, scanCourse, `SELECT `+courseCols+` FROM courses c WHERE silence = 1 AND answer_by < ? AND EXISTS (SELECT 1 FROM absences WHERE id = c.absence AND state = 'asked')`, r.day)
	if err != nil {
		return err
	}
	for _, c := range l {
		a, err := r.absence(c.Absence)
		if err != nil {
			return err
		}
		p, err := r.person(a.Person)
		if err != nil {
			return err
		}
		a.State, a.Decided, a.DecidedBy = "yes", r.stamp(), "rule"
		if err := r.saveAbsence(a); err != nil {
			return err
		}
		at, name, by := stretch(a.First, a.Last), first(p.Name), long(c.AnswerBy)
		if err := r.once(Note{Key: "course-" + a.ID, Person: p.ID, About: p.ID, Kind: "leave-clear", Words: Text{"Dein Kurs " + at.DE + " gilt, die Frist für eine Antwort ist um", "Your course " + at.EN + " holds, the time for an answer is over"}},
			&Letter{To: p, Subject: Text{"Dein Kurs gilt", "Your course holds"}, Page: "/leave", Button: Text{"Ansehen", "Have a look"},
				Body: Text{"Hallo " + name + ",\n\nauf deinen Wunsch kam bis zum " + by.DE + " keine Antwort. Nach dem Gesetz ist das ein Ja: Du hast " + at.DE + " frei, bezahlt und ohne Urlaub dafür zu nehmen. Es steht schon im Kalender.", "Hello " + name + ",\n\nno answer to your wish came by " + by.EN + ". By law that is a yes: you are off " + at.EN + ", paid and without taking leave. It is in the calendar already."}}); err != nil {
			return err
		}
		_, who, err := r.WhoAnswers(p.ID)
		if err != nil {
			return err
		}
		for _, x := range who {
			if x.ID == p.ID {
				continue
			}
			if err := r.once(Note{Key: "course-" + a.ID + "-" + x.ID, Person: x.ID, About: p.ID, Kind: "leave-clear", Words: Text{name + " ist " + at.DE + " beim Kurs, weil bis zum " + by.DE + " keine Antwort kam", name + " is at a course " + at.EN + ", as no answer came by " + by.EN}}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// tooLate: a no after the law has said yes.
func (c Course) tooLate() error {
	return fault(409, "too-late", Text{"Dafür ist es zu spät.", "It is too late for that."}, Text{"Bis zum " + long(c.AnswerBy).DE + " kam keine Antwort, damit gilt der Kurs als zugesagt.", "No answer came by " + long(c.AnswerBy).EN + ", so the course counts as agreed."}, Text{"Sag Ja. Über andere Tage könnt ihr trotzdem reden.", "Say yes. You can still talk about other days."}, "decideLeave")
}
