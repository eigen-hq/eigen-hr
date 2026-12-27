package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-smtp"

	"github.com/eigen-hq/eigen-hr/internal/civil"
	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/fault"
	"github.com/eigen-hq/eigen-kit/mail"
	"github.com/eigen-hq/eigen-kit/who"
)

// outbox is a mail server that keeps what is sent through it.
type outbox struct {
	got  chan mail.Mail
	from string
	in   *imapmemserver.User // the mail server's side of the mailboxes
}

func (o *outbox) NewSession(*smtp.Conn) (smtp.Session, error) { return &outbox{got: o.got}, nil }
func (o *outbox) Mail(from string, _ *smtp.MailOptions) error { o.from = from; return nil }
func (o *outbox) Rcpt(string, *smtp.RcptOptions) error        { return nil }
func (o *outbox) Reset()                                      {}
func (o *outbox) Logout() error                               { return nil }
func (o *outbox) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m, err := mail.Parse(b)
	m.Header["raw"] = []string{string(b)}
	o.got <- m
	return err
}

type lit struct {
	*bytes.Reader
	n int64
}

func (l lit) Size() int64 { return l.n }

const jobsAt = "jobs@krume.example"

// postOffice gives the shop a shared mailbox, and a way to drop mails into it.
func postOffice(s *shop) (put func(string), out *outbox) {
	mem := imapmemserver.New()
	u := imapmemserver.NewUser("hr@krume.example", "pw")
	for _, f := range []string{"INBOX", "Shared Folders/" + jobsAt + "/INBOX", "Shared Folders/" + jobsAt + "/Sent"} {
		if err := u.Create(f, nil); err != nil {
			s.Fatal(err)
		}
	}
	mem.AddUser(u)
	is := imapserver.New(&imapserver.Options{NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
		return mem.NewSession(), nil, nil
	}, InsecureAuth: true, Caps: imap.CapSet{imap.CapIMAP4rev1: {}}})
	il, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() { _ = is.Serve(il) }()
	out = &outbox{got: make(chan mail.Mail, 20), in: u}
	ss := smtp.NewServer(out)
	ss.Domain, ss.AllowInsecureAuth = "krume.example", true
	sl, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() { _ = ss.Serve(sl) }()
	s.Cleanup(func() { _ = is.Close(); _ = ss.Close() })
	s.k.Cell.Post = &mail.Box{IMAP: mail.Server{Host: "127.0.0.1", Port: il.Addr().(*net.TCPAddr).Port, TLS: "none"}, SMTP: mail.Server{Host: "127.0.0.1", Port: sl.Addr().(*net.TCPAddr).Port, TLS: "none"},
		User: "hr@krume.example", Password: "pw", Address: "hr@krume.example", Name: "HR"}
	return func(m string) {
		m = strings.ReplaceAll(m, "\n", "\r\n")
		if _, err := u.Append("Shared Folders/"+jobsAt+"/INBOX", lit{bytes.NewReader([]byte(m)), int64(len(m))}, &imap.AppendOptions{Time: time.Now()}); err != nil {
			s.Fatal(err)
		}
	}, out
}

func (o *outbox) next(t *testing.T) mail.Mail {
	t.Helper()
	select {
	case m := <-o.got:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("no mail went out")
		return mail.Mail{}
	}
}

type jobList struct {
	Jobs []struct {
		ID, Title, State string
		Stages           map[string]int
	}
}

func (s *shop) applicants(title string) (job string, l []hr.Applicant) {
	s.Helper()
	var js jobList
	s.as("rita.sommer", "listJobs", m{}, &js)
	for _, j := range js.Jobs {
		if strings.HasPrefix(j.Title, title) {
			var out struct{ Applicants []hr.Applicant }
			s.as("rita.sommer", "listApplicants", m{"job": j.ID}, &out)
			return j.ID, out.Applicants
		}
	}
	return "", nil
}

func (s *shop) collect() {
	s.Helper()
	if err := s.h.collect(who.With(s.Context(), who.App(who.Rule, "de"))); err != nil {
		s.Fatal(err)
	}
}

func TestApplicationsByMail(t *testing.T) {
	s := open(t)
	s.k.AI.URL = "" // the rule alone
	put, out := postOffice(s)

	put("From: Kim Klein <kim@post.test>\nTo: jobs@krume.example\nSubject: Bewerbung als =?utf-8?q?B=C3=A4cker?=\nMessage-ID: <kim-1@post.test>\nContent-Type: multipart/mixed; boundary=x\n\n" +
		"--x\nContent-Type: text/plain; charset=utf-8\n\nHallo zusammen,\n\nich backe seit 2015 und habe Erfahrung mit Sauerteig.\n\nViele Grüße\nKim Klein\nTel. 0151 2345678\n" +
		"--x\nContent-Type: text/plain; name=\"lebenslauf.txt\"\nContent-Disposition: attachment; filename=\"lebenslauf.txt\"\n\nGeselle seit 2015\n" +
		"--x\nContent-Type: application/zip; name=\"zeugnisse.zip\"\nContent-Disposition: attachment; filename=\"zeugnisse.zip\"\n\nPK\n--x--\n")
	put("From: Backwelt <news@backwelt.test>\nTo: jobs@krume.example\nSubject: Bewerbung der Woche\nMessage-ID: <n1@backwelt.test>\nList-Unsubscribe: <https://backwelt.test/x>\n\nNeue Öfen!\n")
	put("From: Agentur <info@agentur.test>\nTo: jobs@krume.example\nSubject: Unsere Angebote\nMessage-ID: <a1@agentur.test>\n\nWir vermitteln gern.\n")
	// Someone wrote to a colleague, who passes it on.
	put("From: Lena Vogt <lena@krume.example>\nTo: jobs@krume.example\nSubject: WG: Bewerbung\nMessage-ID: <l1@krume.example>\n\nKam bei mir an.\n\n---------- Weitergeleitete Nachricht ---------\nVon: Ole Ostermann <ole@post.test>\nDate: Mi., 23. Dez. 2026 um 10:00 Uhr\nSubject: Bewerbung\nTo: <lena@krume.example>\n\nHallo Lena,\n\nich möchte bei euch als Bäcker anfangen.\n")
	put("From: Ina Imhof <ina@post.test>\nTo: jobs@krume.example\nSubject: Initiativbewerbung\nMessage-ID: <i1@post.test>\n\nHello,\n\nI am looking for work in the office and I would love to join the team.\n\nIna\n")
	s.collect()
	s.collect() // read once is enough

	job, l := s.applicants("Bäcker")
	var kim, ole hr.Applicant
	for _, a := range l {
		switch a.Mail {
		case "kim@post.test":
			kim = a
		case "ole@post.test":
			ole = a
		}
	}
	if kim.Name != "Kim Klein" || len(kim.Files) != 1 || kim.Address != jobsAt || kim.Phone != "0151 2345678" || kim.Source != "mail" {
		t.Fatalf("Kim: %+v", kim)
	}
	if ole.Name != "Ole Ostermann" || ole.Source != s.id("Lena Vogt") {
		t.Fatalf("Ole: %+v", ole)
	}
	var one hr.Applicant
	s.as("lena.vogt", "getApplicant", m{"id": kim.ID}, &one)
	if !strings.Contains(one.Words, "Sauerteig") || !strings.Contains(one.Words, "zeugnisse.zip") {
		t.Fatalf("Kim's words: %q", one.Words)
	}
	s.as("lena.vogt", "getApplicant", m{"id": ole.ID}, &one)
	if one.Words != "Hallo Lena,\n\nich möchte bei euch als Bäcker anfangen." {
		t.Fatalf("Ole's words: %q", one.Words)
	}
	_, any := s.applicants("Initiativ")
	if len(any) != 1 || any[0].Mail != "ina@post.test" {
		t.Fatalf("without a job: %+v", any)
	}
	thanks := map[string]mail.Mail{}
	for range 2 {
		m := out.next(t)
		thanks[m.To[0].Address] = m
	}
	if m := thanks["kim@post.test"]; m.From.Address != jobsAt || m.Subject != "Deine Bewerbung ist angekommen" || m.Thread() != "kim-1@post.test" || !strings.Contains(m.Text, "sie ist angekommen") {
		t.Fatalf("thanks to Kim: %+v", m)
	}
	if m := thanks["ina@post.test"]; !strings.Contains(m.Text, "it has arrived") {
		t.Fatalf("thanks to Ina: %+v", m)
	}

	// What was none; two more are the example's own.
	var in struct {
		Mailboxes []struct{ Address, ReadAt, Fault string }
		Left      []struct{ ID, Subject string }
	}
	s.as("rita.sommer", "getJobMail", m{}, &in)
	if len(in.Mailboxes) != 1 || in.Mailboxes[0].ReadAt == "" || len(in.Left) != 3 || in.Left[0].Subject != "Unsere Angebote" {
		t.Fatalf("the mailbox: %+v", in)
	}
	if code, _ := s.as("tom.brandt", "getJobMail", m{}, nil); code != 403 {
		t.Fatalf("Tom sees the mailbox: %d", code)
	}
	if code, _ := s.as("lena.vogt", "takeMail", m{"id": in.Left[0].ID}, nil); code != 403 {
		t.Fatalf("Lena takes a mail in: %d", code)
	}

	// Lena asks, and the answer comes back.
	s.as("lena.vogt", "mailApplicant", m{"id": kim.ID, "subject": "Lernen wir uns kennen?", "words": "Passt dir Montag?"}, &struct{}{})
	ask := out.next(t)
	if ask.From.Address != jobsAt || ask.From.Name != "Lena Vogt, Bäckerei Krume GmbH" {
		t.Fatalf("the question: %+v", ask)
	}
	put("From: Kim <kim@anderswo.test>\nTo: jobs@krume.example\nSubject: Re: Lernen wir uns kennen?\nMessage-ID: <kim-2@post.test>\nIn-Reply-To: <" + ask.ID + ">\n\nMontag passt!\n\nAm 24.12.2026 um 10:00 schrieb Lena Vogt:\n> Passt dir Montag?\n")
	put("From: Kim Klein <kim@post.test>\nTo: jobs@krume.example\nSubject: Abwesend\nMessage-ID: <kim-3@post.test>\nAuto-Submitted: auto-replied\n\nIch bin im Urlaub.\n")
	s.collect()
	s.as("lena.vogt", "getApplicant", m{"id": kim.ID}, &one)
	if last := one.Said[len(one.Said)-1]; one.Wrote == "" || last.By != "applicant" || last.Words != "Montag passt!" {
		t.Fatalf("Kim's answer: %+v", one)
	}
	var today struct {
		Waits []struct{ ID, Title, Why string }
	}
	waits := func() (n int) {
		s.as("lena.vogt", "getToday", m{}, &today)
		for _, w := range today.Waits {
			if w.ID == "wrote-"+kim.ID {
				n++
			}
		}
		return n
	}
	if waits() != 1 {
		t.Fatalf("the answer waits for nobody: %+v", today)
	}
	var read hr.Applicant
	s.as("lena.vogt", "moveApplicant", m{"id": kim.ID, "stage": "talk"}, &read)
	if read.Wrote != "" || waits() != 0 {
		t.Fatalf("still waits: %+v", read)
	}

	// Hired and here from today on, Kim still answers in the same talk, and it stays with the application.
	var f hired
	s.as("rita.sommer", "hireApplicant", m{"id": kim.ID, "start": civil.On(s.h.Clock().In(s.k.Config.Zone)), "hours": 38.5, "days": 5}, &f)
	if f.Contract == nil || f.Contract.State != "draft" {
		t.Fatalf("no contract along with it: %+v", f.Contract)
	}
	put("From: Kim Klein <kim@post.test>\nTo: jobs@krume.example\nSubject: Re: Lernen wir uns kennen?\nMessage-ID: <kim-4@post.test>\nIn-Reply-To: <" + ask.ID + ">\n\nIch freue mich auf euch!\n")
	s.collect()
	s.as("lena.vogt", "getApplicant", m{"id": kim.ID}, &one)
	if last := one.Said[len(one.Said)-1]; last.Words != "Ich freue mich auf euch!" {
		t.Fatalf("Kim's word after the hiring: %+v", last)
	}

	// Ina fits the bakehouse after all, and Kim wants to be forgotten.
	s.as("rita.sommer", "moveApplicant", m{"id": any[0].ID, "stage": "new", "job": job}, &one)
	if one.Job != job {
		t.Fatalf("Ina: %+v", one)
	}
	s.as("rita.sommer", "forgetPerson", m{"applicant": kim.ID}, &struct{}{})
	if code, _ := s.as("rita.sommer", "getApplicant", m{"id": kim.ID}, nil); code != 404 {
		t.Fatalf("Kim is still there: %d", code)
	}
}

// answers is a model that says the same to everything.
type answers string

func (a answers) RoundTrip(r *http.Request) (*http.Response, error) {
	d, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "finish_reason": "tool_calls", "delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "1", "type": "function", "function": map[string]any{"name": "answer", "arguments": string(a)}}}}}}})
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Request: r, Body: io.NopCloser(strings.NewReader("data: " + string(d) + "\n\ndata: [DONE]\n\n"))}, nil
}

// A mail server says that a mail did not arrive, the way ours does it.
func TestAMailCameBack(t *testing.T) {
	s := open(t)
	s.k.AI.URL = "" // the rule alone
	put, out := postOffice(s)
	report := func(action, id string) string {
		return "Return-Path: <>\nFrom: \"Mail Delivery Subsystem\" <MAILER-DAEMON@krume.example>\nTo: jobs@krume.example\nAuto-Submitted: auto-generated\nMessage-ID: <report-" + action + "@krume.example>\nSubject: Failed to deliver message\nMIME-Version: 1.0\n" +
			"Content-Type: multipart/report; report-type=\"delivery-status\";\n boundary=\"x\"\n\n--x\nContent-Type: text/plain; charset=\"utf-8\"\n\nYour message could not be delivered to the following recipients:\n\n<kim@post.test> (no MX record found.)\n\n" +
			"--x\nContent-Type: message/delivery-status\n\nReporting-MTA: dns;mail.krume.example\n\nFinal-Recipient: rfc822;kim@post.test\nAction: " + action + "\nStatus: 5.0.0\n\n" +
			"--x\nContent-Type: message/rfc822; charset=\"utf-8\"\nContent-Transfer-Encoding: quoted-printable\n\nDKIM-Signature: v=3D1; a=3Drsa-sha256;\n\tb=3DM8tab3mGt4liHKABYJkvkPm2gjnFaTVV8QIGK30e1ulgM=\nS1W0K\nMessage-Id: <" + id + ">\nTo: \"Kim Klein\" <kim@post.test>\nSubject: Re: Bewerbung\n\n\n--x--\n"
	}
	put("From: Kim Klein <kim@post.test>\nTo: jobs@krume.example\nSubject: Bewerbung\nMessage-ID: <kim-1@post.test>\nContent-Type: text/plain; charset=utf-8\n\nHallo,\n\nich bewerbe mich bei euch als Bäcker und backe seit 2015.\n\nKim Klein\n")
	s.collect()
	thanks := out.next(t)
	_, l := s.applicants("Bäcker")
	at := slices.IndexFunc(l, func(a hr.Applicant) bool { return a.Name == "Kim Klein" })
	if at < 0 {
		t.Fatalf("no application in %+v", l)
	}
	kim := l[at].ID
	lost := func() bool {
		var today struct{ Waits []struct{ ID string } }
		s.as("rita.sommer", "getToday", m{}, &today)
		var a hr.Applicant
		s.as("rita.sommer", "getApplicant", m{"id": kim}, &a)
		waits := slices.ContainsFunc(today.Waits, func(w struct{ ID string }) bool { return w.ID == "lost-"+kim })
		if waits != (a.Lost != "") {
			t.Errorf("waits %v, lost %q", waits, a.Lost)
		}
		return waits
	}
	put(report("delayed", thanks.ID))
	s.collect()
	if lost() {
		t.Error("a delay counts as lost")
	}
	put(report("failed", thanks.ID))
	s.collect()
	if !lost() {
		t.Fatal("nobody hears that the mail did not arrive")
	}
	// The right address, and the mail once more.
	if c, body := s.as("rita.sommer", "changeApplicant", m{"id": kim, "mail": "kim at post"}, nil); c != 400 || !strings.Contains(body, "no-address") {
		t.Errorf("%d %s", c, body)
	}
	s.as("rita.sommer", "changeApplicant", m{"id": kim, "mail": "kim.klein@post.test"}, &m{})
	if !lost() {
		t.Error("an address alone reaches nobody")
	}
	s.as("rita.sommer", "mailApplicant", m{"id": kim, "subject": "Hallo", "words": "Hallo Kim"}, &m{})
	if got := out.next(t); lost() || got.To[0].Address != "kim.klein@post.test" {
		t.Errorf("still lost, to %v", got.To)
	}
}

func TestTheModelOnlyCopies(t *testing.T) {
	s := open(t)
	job, _ := s.applicants("Bäcker")
	in := mail.Mail{From: mail.Who{Name: "K. Klein", Address: "kk@post.test"}, Subject: "Arbeit", Text: "Ich bin Kim Klein, 0151 2345678, und backe gern."}
	jobs := []hr.Job{{ID: job, Title: "Bäcker (m/w/d)", State: "open"}}
	ask := func(a string) sorted {
		s.k.AI.URL, s.k.AI.HTTP = "http://model.test/v1", &http.Client{Transport: answers(a)}
		return s.h.judge(t.Context(), in, passed{in.From.Name, in.From.Address, in.Text}, jobs)
	}
	if v := ask(`{"application":true,"job":"` + job + `","name":"Kim Klein","phone":"+49 151 2345678"}`); !v.Application || v.Job != job || v.Name != "Kim Klein" || v.Phone != "" {
		t.Errorf("%+v", v) // the number does not stand there like that
	}
	if v := ask(`{"application":true,"job":"another","name":"Kim Klein-Groß","mail":"else@post.test","phone":"0151/2345678"}`); v.Job != "" || v.Name != "K. Klein" || v.Mail != "" || v.Phone == "" {
		t.Errorf("made up: %+v", v)
	}
	if v := ask(`{"application":false}`); v.Application {
		t.Errorf("%+v", v)
	}
}

func TestAnAnswerIsDrafted(t *testing.T) {
	s := open(t)
	put, out := postOffice(s)
	// The example has one for Jan; who has nothing to do with it does not see it.
	type cards struct {
		Proposals []struct {
			ID         int64
			Title, Why string
			Input      struct{ ID, Words, Subject string }
		}
	}
	var l cards
	if s.as("tom.brandt", "listProposals", m{"state": "all"}, &l); len(l.Proposals) != 0 {
		t.Fatalf("Tom sees %+v", l)
	}
	if s.as("lena.vogt", "listProposals", m{}, &l); len(l.Proposals) != 1 {
		t.Fatalf("Lena sees %+v", l)
	}
	s.k.AI.URL, s.k.AI.HTTP = "http://model.test/v1", &http.Client{Transport: answers(`{"needed":true,"words":"Hallo Jan,\n\nbis Dienstag! [? Parken ?]","unsure":["wo er parkt"]}`)}
	put("From: Jan <jan@post.example>\nTo: jobs@krume.example\nSubject: Re: Bäcker\nMessage-ID: <jan-3@post.example>\n\nWo kann ich parken?\n")
	s.collect()
	if err := s.k.Jobs.Idle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.as("lena.vogt", "listProposals", m{}, &l); len(l.Proposals) != 1 || l.Proposals[0].Input.Subject != "Re: Bäcker" || !strings.Contains(l.Proposals[0].Why, "Wo kann ich parken?") || !strings.Contains(l.Proposals[0].Why, "wo er parkt") {
		t.Fatalf("Lena sees %+v", l)
	}
	id, jan := l.Proposals[0].ID, l.Proposals[0].Input.ID
	if code, body := s.as("lena.vogt", "acceptProposal", m{"id": id}, nil); code != 409 || !strings.Contains(body, `"gap"`) {
		t.Fatalf("with a gap: %d %s", code, body)
	}
	s.as("lena.vogt", "acceptProposal", m{"id": id, "changes": m{"words": "Hallo Jan,\n\nim Hof."}}, &struct{}{})
	if got := out.next(t); got.Text != "Hallo Jan,\n\nim Hof." || got.InReplyTo[0] != "jan-3@post.example" || got.From.Address != jobsAt {
		t.Fatalf("sent: %+v", got)
	}
	if s.as("lena.vogt", "listProposals", m{}, &l); len(l.Proposals) != 0 {
		t.Fatalf("still there: %+v", l)
	}
	// While the model thinks about the next one, Lena answers herself: what it thought of comes too late.
	s.k.AI.HTTP = &http.Client{Transport: meanwhile{answers(`{"needed":true,"words":"Hallo Jan, bis Dienstag!"}`), func() {
		s.as("lena.vogt", "mailApplicant", m{"id": jan, "subject": "Re: Bäcker", "words": "Hallo Jan, um acht."}, &struct{}{})
	}}}
	put("From: Jan <jan@post.example>\nTo: jobs@krume.example\nSubject: Re: Bäcker\nMessage-ID: <jan-4@post.example>\n\nUm wie viel Uhr?\n")
	s.collect()
	if err := s.k.Jobs.Idle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := out.next(t); got.Text != "Hallo Jan, um acht." {
		t.Fatalf("sent: %+v", got)
	}
	if s.as("lena.vogt", "listProposals", m{}, &l); len(l.Proposals) != 0 {
		t.Fatalf("a draft for what is answered: %+v", l)
	}
}

// meanwhile is a model that thinks for so long that somebody does something in between.
type meanwhile struct {
	answers
	do func()
}

func (m meanwhile) RoundTrip(r *http.Request) (*http.Response, error) {
	m.do()
	return m.answers.RoundTrip(r)
}

func TestConnectingAMailbox(t *testing.T) {
	s := open(t)
	_, post := postOffice(s)
	var asked []string
	may, taken := true, ""
	s.h.platform = func(_ context.Context, method, path string, in, _ any) error {
		asked = append(asked, method+" "+path)
		switch {
		case !may:
			return fault.New(403, "admins-only", "Nein | x | y", "No | x | y")
		case method == "POST" && taken != "":
			return fault.New(409, "taken", taken+" | x | y", taken+" | x | y")
		case method == "PUT" && taken == "Eine Person":
			return fault.New(404, "not-found", "Weg | x | y", "Gone | x | y")
		case method == "PUT": // from now on the mail server shows it to the app
			_ = post.in.Create("Shared Folders/bewerbung@krume.example/INBOX", nil)
		}
		return nil
	}
	s.k.Cell.ClientID = "hr"
	type done struct {
		Address string
		Asked   bool
	}
	var out done
	if code, _ := s.as("tom.brandt", "connectJobMail", m{"name": "jobs"}, nil); code != 403 || len(asked) > 0 {
		t.Fatalf("Tom: %d, %v", code, asked)
	}
	if code, _ := s.as("rita.sommer", "connectJobMail", m{"name": "../users"}, nil); code != 400 || len(asked) > 0 {
		t.Fatalf("a bad name: %d, %v", code, asked)
	}
	// One that exists is connected as it is.
	taken = "Ein geteiltes Postfach"
	s.as("rita.sommer", "connectJobMail", m{"name": "Bewerbung@krume.example"}, &out)
	if want := []string{"POST /v0/shared-mailboxes", "PUT /v0/shared-mailboxes/bewerbung/apps/hr"}; !slices.Equal(asked, want) || out.Address != "bewerbung@krume.example" || out.Asked {
		t.Fatalf("%v, %+v", asked, out)
	}
	var now struct {
		Mailboxes []struct{ Address string }
		Domain    string
	}
	if s.as("rita.sommer", "getJobMail", m{}, &now); len(now.Mailboxes) != 2 || now.Domain != "krume.example" {
		t.Fatalf("%+v", now)
	}
	taken = "Eine Person"
	if code, body := s.as("rita.sommer", "connectJobMail", m{"name": "tom"}, nil); code != 409 || !strings.Contains(body, "Eine Person") {
		t.Fatalf("a person's address: %d %s", code, body)
	}
	may = false
	if code, body := s.as("rita.sommer", "connectJobMail", m{"name": "team"}, nil); code != 409 || !strings.Contains(body, "no-platform") {
		t.Fatalf("nobody to ask: %d %s", code, body)
	}
}
