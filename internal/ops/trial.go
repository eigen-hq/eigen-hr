package ops

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
)

// A question asks a person for a yes. Before it is put the call is tried and
// taken back in the same breath (op.Try): an AI hears at once what stands in
// the way and can clear it up, and nobody says yes to something that then does
// not work or was never theirs to decide.

var errTried = errors.New("only tried")

// trial runs a change and takes it back.
func (h *HR) trial(ctx context.Context, f func(d *hr.Do) error) error {
	if err := h.meet(ctx); err != nil {
		return err
	}
	err := h.k.DB.Do(store.Begin(ctx, &store.Act{}), func(ctx context.Context, tx *store.Tx) error {
		// The savepoint is for a caller who is in the middle of something: that stays.
		if _, err := tx.ExecContext(ctx, `SAVEPOINT trial`); err != nil {
			return err
		}
		d, err := h.do(ctx, tx)
		if err == nil {
			err = f(d)
		}
		if _, back := tx.ExecContext(ctx, `ROLLBACK TO trial; RELEASE trial`); back != nil {
			return back
		}
		if err != nil {
			return err
		}
		return errTried
	})
	if errors.Is(err, errTried) {
		return nil
	}
	return err
}

// tries is the trial of an operation that only touches the app's own data.
func tries[I, O any](h *HR, f func(d *hr.Do, in I) (O, error)) op.Option[I] {
	return op.Try(func(ctx context.Context, in I) error {
		return h.trial(ctx, func(d *hr.Do) error { _, err := f(d, in); return err })
	})
}

// checks is the trial of one that reaches the platform or runs in several
// steps: what can be seen beforehand without doing any of it.
func checks[I, O any](h *HR, f func(d *hr.Do, in I) (O, error)) op.Option[I] {
	return op.Try(func(ctx context.Context, in I) error {
		_, err := Look(ctx, h, func(d *hr.Do) (O, error) { return f(d, in) })
		return err
	})
}

// tray holds the mails of a call that is only tried.
type tray struct{ mails []mailOut }

type trayKey struct{}

// sends shows a person, before their yes, the mails that would go out with it. They are the real ones: the call
// is tried and taken back.
func sends[I, O any](h *HR, f func(d *hr.Do, in I) (O, error)) op.Option[I] {
	return op.Reads(func(ctx context.Context, in I) string {
		var box tray
		if h.trial(context.WithValue(ctx, trayKey{}, &box), func(d *hr.Do) error { _, err := f(d, in); return err }) != nil {
			return ""
		}
		return h.preview(box.mails, who.From(ctx).Lang)
	})
}

// shows is for a yes to words that are no mail, such as a contract or an ad.
func shows[I any](h *HR, f func(d *hr.Do, in I) (hr.Text, error)) op.Option[I] {
	return op.Reads(func(ctx context.Context, in I) string {
		x, err := Look(ctx, h, func(d *hr.Do) (hr.Text, error) { return f(d, in) })
		if err != nil {
			return ""
		}
		return x.In(who.From(ctx).Lang)
	})
}

// same is a text people wrote, which is in one language only.
func same(s string) hr.Text { return hr.Text{DE: s, EN: s} }

// preview writes mails down for whoever says yes to them. Many of a kind are named, and one of them is shown.
func (h *HR) preview(mails []mailOut, lang string) string {
	var b strings.Builder
	slices.SortStableFunc(mails, func(a, b mailOut) int { return cmp.Compare(b.As, a.As) }) // who is no colleague comes first
	if n := len(mails); n > 3 {
		names := make([]string, 0, n)
		for _, m := range mails {
			names = append(names, m.Name)
		}
		more := ""
		if n > 13 {
			more = words1(lang, fmt.Sprintf(" und %d weitere", n-12), fmt.Sprintf(" and %d more", n-12))
			names = names[:12]
		}
		b.WriteString(words1(lang, fmt.Sprintf("%d Mails gehen hinaus, an: ", n), fmt.Sprintf("%d mails go out, to: ", n)) + strings.Join(names, ", ") + more + ".\n" + words1(lang, "Eine davon:", "One of them:") + "\n\n")
		mails = mails[:1]
	}
	for i, m := range mails {
		if i > 0 {
			b.WriteString("\n\n")
		}
		to := m.To
		if m.Name != "" {
			to = m.Name + " (" + m.To + ")"
		}
		b.WriteString(words1(lang, "An: ", "To: ") + to + "\n" + words1(lang, "Betreff: ", "Subject: ") + m.Subject + "\n\n" + strings.TrimSpace(h.veil(m.Text)))
		if len(m.Files) > 0 {
			names := []string{}
			for _, f := range m.Files {
				names = append(names, f.Name)
			}
			b.WriteString("\n\n" + words1(lang, "Anlagen: ", "Attached: ") + strings.Join(names, ", "))
		}
	}
	return b.String()
}

// secret is an IBAN, a social insurance number or a tax ID.
var secret = regexp.MustCompile(`\b([A-Z]{2}\d{2}(?: ?[A-Z0-9]{4}){2,7}(?: ?[A-Z0-9]{1,3})?|\d{8}[A-Z]\d{3}|[1-9]\d{10})\b`)

// veil shortens the links to this app: many are a key that is only for who gets the mail, and new with each try.
// Of an account and the numbers of an authority the end is enough to know them by; a question may travel through
// somebody's own assistant.
func (h *HR) veil(s string) string {
	s = secret.ReplaceAllStringFunc(s, func(n string) string { return "…" + n[len(n)-4:] })
	home := strings.TrimSuffix(h.k.Config.URL, "/")
	if home == "" {
		return s
	}
	return regexp.MustCompile(regexp.QuoteMeta(home)+`/([a-z]+)/\S+`).ReplaceAllString(s, strings.ReplaceAll(home, "$", "$$")+"/$1/…")
}

// fileToRead points to a paper that is a file: nobody says yes to it unseen.
func (h *HR) fileToRead(id string) hr.Text {
	at := h.url("/api/files/" + id)
	return hr.Text{DE: "Es ist eine Datei. Sieh sie dir vorher an: " + at, EN: "It is a file. Please look at it first: " + at}
}
