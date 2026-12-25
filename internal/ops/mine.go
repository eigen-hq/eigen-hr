package ops

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/app"
	"github.com/eigen-hq/eigen-kit/store"
	"github.com/eigen-hq/eigen-kit/who"
	"github.com/eigen-hq/eigen-kit/words"
)

// mine is what is in here about whoever asks, for the copy they fetch of everything about themselves
// (exportMe). Their account, their talks and what they did come from the kit. About anybody else it says
// nothing: their file is handed over by who looks after people, with exportPerson.
func (h *HR) mine(ctx context.Context, _ *app.Kit, ref string) (app.Somebody, error) {
	me := who.From(ctx)
	if me.Sub == "" || ref != "colleague/"+me.Sub {
		return app.Somebody{}, store.ErrNone
	}
	return Look(ctx, h, func(d *hr.Do) (s app.Somebody, err error) {
		if d.By.ID == "" {
			return s, store.ErrNone
		}
		k, err := d.Take(d.By.ID, me.Lang)
		if err != nil {
			return s, err
		}
		one := func(s string) words.T { return t(s, s) } // the taker has written it in their language already
		raw := map[string]any{}
		var lost [][]any
		for n := range k.Parts() {
			t, err := k.Read(d, n, k.Person.ID)
			if err != nil {
				return s, err
			}
			if len(t.Rows) == 0 {
				continue
			}
			raw[t.Key] = t.Raw
			t = thin(t)
			p, rows := app.Part{What: one(t.Title)}, make([][]any, len(t.Rows))
			for _, c := range t.Cols {
				p.Head = append(p.Head, one(c))
			}
			for i, r := range t.Rows {
				for _, c := range r.Cells {
					rows[i] = append(rows[i], c)
				}
				for _, c := range r.Docs {
					ext, ok := h.there(ctx, c)
					if !ok {
						lost = append(lost, []any{t.Title, c.Name})
						continue
					}
					p.Papers = append(p.Papers, app.Paper{Name: strings.TrimSuffix(c.Name, ext) + ext, Write: func(ctx context.Context, w io.Writer) error {
						in, _, err := h.content(ctx, c)
						if err != nil {
							return err
						}
						defer in.Close()
						_, err = io.Copy(w, in)
						return err
					}})
				}
			}
			if p.Lines = func(context.Context) ([][]any, error) { return rows, nil }; len(rows) > 1 {
				p.Count = len(rows)
			}
			s.Parts = append(s.Parts, p)
		}
		if len(lost) > 0 {
			s.Parts = append(s.Parts, app.Part{What: t("Dateien, die nicht mehr zu lesen sind", "Files that could not be read any more"), Head: []words.T{t("Wo", "Where"), t("Name", "Name")},
				Lines: func(context.Context) ([][]any, error) { return lost, nil }})
		}
		s.Parts = append(s.Parts, app.Part{What: t("Deine Akte für andere Programme", "Your file for other programs"),
			Papers: []app.Paper{{Name: words1(me.Lang, "Akte", "File") + ".json", Write: func(_ context.Context, w io.Writer) error {
				e := json.NewEncoder(w)
				e.SetIndent("", "  ")
				e.SetEscapeHTML(false)
				return e.Encode(raw)
			}}}})
		says := k.Says()
		s.For, s.From, s.Seen, s.Long = plain(says.For), plain(says.From), plain(says.Seen), plain(says.Long)
		return s, nil
	})
}

func plain(x hr.Text) words.T { return t(x.DE, x.EN) }

// periods is how long the app keeps what is its own; the kit adds the talks, the cards and the history. Who looks
// after people reads first what of it went last and goes next.
func (h *HR) periods(ctx context.Context, _ *app.Kit) (out []app.Period) {
	l, err := Look(ctx, h, func(d *hr.Do) ([]hr.Period, error) {
		p, ok, err := d.Deleted()
		if !ok {
			return nil, err
		}
		return []hr.Period{p}, nil
	})
	if err != nil {
		h.k.Log.Warn("what was deleted", "error", err)
	}
	for _, p := range append(l, hr.Periods()...) {
		out = append(out, app.Period{What: plain(p.What), Until: plain(p.Until), Why: plain(p.Why)})
	}
	return out
}

// there says whether a file of somebody can still be read, and how its name ends.
func (h *HR) there(ctx context.Context, c *hr.Doc) (ext string, ok bool) {
	if c.File == "" {
		return ".pdf", true
	}
	id, _ := strconv.ParseInt(c.File, 10, 64)
	f, err := h.k.Files.Get(ctx, id)
	if err != nil {
		return "", false
	}
	_, err = os.Stat(h.k.Files.Path(f.SHA256))
	return path.Ext(f.Name), err == nil
}

// content is what is in a file that was brought in, or in a paper that is written here, and since when.
func (h *HR) content(ctx context.Context, c *hr.Doc) (io.ReadCloser, time.Time, error) {
	if c.Paper == "" {
		id, _ := strconv.ParseInt(c.File, 10, 64)
		f, err := h.k.Files.Get(ctx, id)
		if errors.Is(err, store.ErrNone) {
			err = fs.ErrNotExist
		}
		if err != nil {
			return nil, time.Time{}, err
		}
		in, err := os.Open(h.k.Files.Path(f.SHA256))
		return in, store.Parse(f.At), err
	}
	type sheet struct {
		hr.Paper
		hr.Settings
	}
	x, err := Look(ctx, h, func(d *hr.Do) (x sheet, err error) {
		if x.Paper, err = d.Paper(c.Paper); err == nil {
			x.Settings, err = d.Settings()
		}
		return x, err
	})
	if err != nil {
		return nil, time.Time{}, err
	}
	pdf, err := paperPDF(x.Paper, x.Settings)
	return io.NopCloser(bytes.NewReader(pdf)), cmp.Or(store.Parse(x.Made), h.Clock()), err
}
