package hr

import (
	"net/mail"
	"slices"
	"strings"
	"time"
)

// Applications also come by mail. The app reads the shared mailboxes an admin
// lets it into, takes in what is an application, hears what applicants answer
// and leaves everything else where it is.

// MailIn is a mailbox applications come to, and how far it is read.
type MailIn struct {
	Address string `json:"address"`
	Valid   uint32 `json:"-"`
	Next    uint32 `json:"-"`
	ReadAt  string `json:"readAt,omitempty"`
	Fault   Text   `json:"fault,omitzero"` // why it cannot be read right now
}

// Post is a mail that came in there and what it was taken for.
type Post struct {
	ID        string `json:"id"`
	Applicant string `json:"-"`
	Address   string `json:"address"` // the mailbox
	Valid     uint32 `json:"-"`
	UID       uint32 `json:"-"`
	Kind      string `json:"-"` // application, answer, sent, back (sent, but it did not arrive), other
	Name      string `json:"name"`
	Mail      string `json:"mail"`
	Subject   string `json:"subject"`
	At        string `json:"at"`
	Cut       bool   `json:"-"` // it was too big to be read whole: its files stayed behind
}

const mailInCols = `address, valid, next, read_at, fault`

func scanMailIn(r scanner) (m MailIn, err error) {
	var why both
	err = r.Scan(&m.Address, &m.Valid, &m.Next, &m.ReadAt, js[both]{&why})
	m.Fault = Text(why)
	return m, err
}

// Mailboxes are the ones the app reads.
func (d *Do) Mailboxes() ([]MailIn, error) {
	return list(d, scanMailIn, `SELECT `+mailInCols+` FROM x_mailboxes ORDER BY address`)
}

// KeepMailboxes takes over which mailboxes an admin lets the app into now.
func (d *Do) KeepMailboxes(addresses []string) error {
	was, err := d.Mailboxes()
	if err != nil {
		return err
	}
	for _, m := range was {
		if !slices.Contains(addresses, m.Address) {
			if err := d.exec(`DELETE FROM x_mailboxes WHERE address = ?`, m.Address); err != nil {
				return err
			}
		}
	}
	for _, a := range addresses {
		if err := d.exec(`INSERT INTO x_mailboxes (address) VALUES (?) ON CONFLICT (address) DO NOTHING`, a); err != nil {
			return err
		}
	}
	return nil
}

// ReadTo notes how far a mailbox is read, or why it could not be.
func (d *Do) ReadTo(m MailIn) error {
	why := ""
	if m.Fault != (Text{}) {
		why = asJSON(both(m.Fault))
	} else {
		m.ReadAt = d.stamp()
	}
	return d.exec(`UPDATE x_mailboxes SET valid = ?, next = ?, read_at = ?, fault = ? WHERE address = ?`, m.Valid, m.Next, m.ReadAt, why, m.Address)
}

// WriteFrom is the address an applicant hears from: the mailbox they wrote
// to, or the one applications come to. Empty: there is none.
func (d *Do) WriteFrom(a Applicant) (string, error) {
	l, err := d.Mailboxes()
	if err != nil || len(l) == 0 {
		return "", err
	}
	for _, m := range l {
		if m.Address == a.Address {
			return m.Address, nil
		}
	}
	return l[0].Address, nil
}

const postCols = `id, coalesce(applicant, ''), address, valid, uid, kind, name, mail, subject, at`

func scanPost(r scanner) (l Post, err error) {
	return l, r.Scan(&l.ID, &l.Applicant, &l.Address, &l.Valid, &l.UID, &l.Kind, &l.Name, &l.Mail, &l.Subject, &l.At)
}

// Post finds a mail by its Message-ID.
func (d *Do) Post(id string) (Post, bool, error) {
	return one(d, scanPost, `SELECT `+postCols+` FROM x_post WHERE id = ?`, id)
}

// Posts are the mails that were taken for no application, newest first.
func (d *Do) Posts() ([]Post, error) {
	if !d.By.HR {
		return nil, errNotYours
	}
	return list(d, scanPost, `SELECT `+postCols+` FROM x_post WHERE kind = 'other' ORDER BY at DESC LIMIT 100`)
}

// KeepPost notes what a mail was taken for.
func (d *Do) KeepPost(l Post) error {
	var who any
	if l.Applicant != "" {
		who = l.Applicant
	}
	return d.exec(`INSERT INTO x_post (id, applicant, address, valid, uid, kind, name, mail, subject, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET applicant = excluded.applicant, kind = excluded.kind`,
		l.ID, who, l.Address, l.Valid, l.UID, l.Kind, l.Name, l.Mail, l.Subject, l.At)
}

// OldPosts forgets the mails that were none after a month.
func (d *Do) OldPosts() error {
	return d.exec(`DELETE FROM x_post WHERE kind = 'other' AND at < ?`, d.Now.AddDate(0, 0, -31).UTC().Format(time.RFC3339))
}

// Writes finds whose application a mail belongs to: by the mail it answers,
// or by who wrote it, the latest first.
func (d *Do) Writes(from string, answers []string) (Applicant, bool, error) {
	for _, id := range answers {
		l, ok, err := d.Post(id)
		if err != nil {
			return Applicant{}, false, err
		}
		if ok && l.Applicant != "" {
			a, err := d.Applicant(l.Applicant)
			return a, err == nil, err
		}
	}
	if from == "" {
		return Applicant{}, false, nil
	}
	return one(d, scanApplicant, `SELECT `+applicantCols+` FROM applicants WHERE mail = ? COLLATE NOCASE ORDER BY stage = 'no', came DESC LIMIT 1`, from)
}

// ByMail is whoever works here and writes from this address. Who only starts on a day to come and has no account yet
// still writes as the applicant they were.
func (d *Do) ByMail(address string) (string, error) {
	if address == "" {
		return "", nil
	}
	id, _, err := one(d, text, `SELECT id FROM people WHERE (mail = ? COLLATE NOCASE OR own_mail = ? COLLATE NOCASE) AND `+works+` AND (active = 1 OR start <= ?) ORDER BY active DESC LIMIT 1`, address, address, d.today(), d.today())
	return id, err
}

// Wrote adds what an applicant answered to their application. Someone here
// has to read it, so it waits on their page until they did. unsure is set
// when nobody could check that it is really from them: form or mail.
func (d *Do) Wrote(id, words, address, letter string, files []Attached, unsure string) (Applicant, error) {
	a, err := d.Applicant(id)
	if err != nil {
		return a, err
	}
	return d.wrote(a, words, address, letter, files, unsure)
}

func (d *Do) wrote(a Applicant, words, address, letter string, files []Attached, unsure string) (Applicant, error) {
	a.Wrote, a.Address, a.Letter = d.stamp(), address, letter
	if len(files) > 0 {
		for _, f := range files {
			f.Unsure = unsure != ""
			a.Files = append(a.Files, f)
		}
		a.Read, a.Unread = []NeedMet{}, ""
	}
	if err := d.saveApplicant(a); err != nil {
		return a, err
	}
	if words = strings.TrimSpace(words); words == "" {
		names := []string{}
		for _, f := range files {
			names = append(names, f.Name)
		}
		if words = strings.Join(names, ", "); words == "" {
			return a, nil
		}
	}
	return a, d.exec(`INSERT INTO remarks (id, applicant, by, at, mail, words, unsure) VALUES (?, ?, 'applicant', ?, 1, ?, ?)`, newID("r"), a.ID, d.stamp(), words, unsure)
}

// Read notes that someone here saw to what an applicant wrote.
func (d *Do) Read(id string) error {
	return d.exec(`UPDATE applicants SET wrote = '' WHERE id = ? AND wrote <> ''`, id)
}

// CameBack notes that a mail to an applicant did not arrive, by its ids. It
// waits on their page until someone reaches them another way.
func (d *Do) CameBack(ids []string) (Applicant, bool, error) {
	for _, id := range ids {
		l, ok, err := d.Post(id)
		if err != nil {
			return Applicant{}, false, err
		}
		if !ok || l.Kind != "sent" || l.Applicant == "" {
			continue
		}
		a, err := d.Applicant(l.Applicant)
		if err != nil {
			return a, false, err
		}
		return a, true, d.exec(`UPDATE x_post SET kind = 'back' WHERE id = ?`, id)
	}
	return Applicant{}, false, nil
}

// reached closes the matter of a mail that did not arrive.
func (d *Do) reached(applicant string) error {
	return d.exec(`UPDATE x_post SET kind = 'sent' WHERE applicant = ? AND kind = 'back'`, applicant)
}

// lost is when the mail went out that did not arrive.
func (d *Do) lost(applicant string) (string, error) {
	at, _, err := one(d, text, `SELECT at FROM x_post WHERE applicant = ? AND kind = 'back' ORDER BY at DESC LIMIT 1`, applicant)
	return at, err
}

// Contact corrects how an applicant is called and reached.
type Contact struct {
	ID    string  `json:"id"`
	Name  *string `json:"name,omitempty"`
	Mail  *string `json:"mail,omitempty"`
	Phone *string `json:"phone,omitempty"`
}

// KeepContact keeps it.
func (d *Do) KeepContact(c Contact) (Applicant, error) {
	a, err := d.Applicant(c.ID)
	if err != nil {
		return a, err
	}
	set := func(to, from *string) {
		if from != nil {
			*to = strings.TrimSpace(*from)
		}
	}
	set(&a.Name, c.Name)
	set(&a.Mail, c.Mail)
	set(&a.Phone, c.Phone)
	if a.Name == "" {
		return a, bad("no-name", Text{"Wie heißt der Mensch?", "What are they called?"}, Text{"Ohne Namen finde ich die Bewerbung nicht wieder.", "Without a name I cannot find the application again."}, Text{"Schreib den Namen dazu.", "Add the name."})
	}
	if _, err := mail.ParseAddress(a.Mail); a.Mail != "" && err != nil {
		return a, bad("no-address", Text{"Diese Mailadresse stimmt nicht.", "This mail address is not right."}, Text{"Es fehlt etwas, zum Beispiel das @ oder das Ende.", "Something is missing, such as the @ or its end."}, Text{"Sieh sie noch einmal durch.", "Look it over once more."})
	}
	return a, d.saveApplicant(a)
}

// Answers is who writes to an applicant: whoever did last, else who leads the
// job, else who looks after people. Nobody with an account: an empty one.
func (d *Do) Answers(a Applicant) (Person, error) {
	j, err := d.job1(a.Job)
	if err != nil {
		return Person{}, err
	}
	s, err := d.Settings()
	if err != nil {
		return Person{}, err
	}
	last, _, err := one(d, text, `SELECT by FROM remarks WHERE applicant = ? AND by NOT IN ('', 'applicant') ORDER BY rid DESC LIMIT 1`, a.ID)
	if err != nil {
		return Person{}, err
	}
	if last != j.Lead && !slices.Contains(s.HR, last) {
		last = "" // they no longer choose for this job
	}
	for _, id := range append([]string{last, j.Lead}, s.HR...) {
		p, ok, err := one(d, scanPerson, `SELECT `+personCols+` FROM people WHERE id = ? AND sub <> '' AND active = 1`, id)
		if err != nil || ok {
			return p, err
		}
	}
	return Person{}, nil
}

// Speculative is the place for people who apply without naming a job.
func (d *Do) Speculative() (Job, error) {
	j, ok, err := one(d, scanJob, `SELECT `+jobCols+` FROM jobs WHERE slug = 'initiativ'`)
	if ok || err != nil {
		return j, err
	}
	j = Job{ID: newID("j"), Slug: "initiativ", Title: Text{"Initiativbewerbungen", "Speculative applications"}.In(d.Lang()), Needs: []string{}, State: "standing"}
	return j, d.exec(`INSERT INTO jobs (id, slug, title, state, opened, changed) VALUES (?, ?, ?, ?, ?, ?)`, j.ID, j.Slug, j.Title, j.State, d.stamp(), d.stamp())
}
