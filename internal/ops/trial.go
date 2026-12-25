package ops

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// A card asks a person for a yes. Before one is laid the call is tried and
// taken back in the same breath: an AI hears at once what stands in the way
// and can clear it up, and nobody says yes to something that then does not
// work or was never theirs to decide.

var errTried = errors.New("only tried")

type trial func(ctx context.Context, in json.RawMessage) error

// tryFirst puts the trial before the card.
func (h *HR) tryFirst() {
	lay := h.k.R.Ask
	h.k.R.Ask = func(ctx context.Context, o *op.Op, in json.RawMessage, title, ref, why string) (any, error) {
		if try := h.trials[o.Name]; try != nil {
			if err := try(ctx, in); err != nil {
				return nil, err
			}
		}
		return lay(ctx, o, in, title, ref, why)
	}
}

// tries is the trial of an operation that only touches the app's own data.
func tries[I, O any](h *HR, name string, f func(d *hr.Do, in I) (O, error)) {
	h.trials[name] = func(ctx context.Context, raw json.RawMessage) error {
		var in I
		if err := json.Unmarshal(raw, &in); err != nil {
			return err
		}
		if err := h.meet(ctx); err != nil {
			return err
		}
		err := h.k.DB.Do(store.Begin(ctx, &store.Act{Op: name}), func(ctx context.Context, tx *store.Tx) error {
			// The savepoint is for a caller who is in the middle of something: that stays.
			if _, err := tx.ExecContext(ctx, `SAVEPOINT trial`); err != nil {
				return err
			}
			d, err := h.do(ctx, tx)
			if err == nil {
				_, err = f(d, in)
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
}

// checks is the trial of one that reaches the platform or runs in several
// steps: what can be seen beforehand without doing any of it.
func checks[I, O any](h *HR, name string, f func(d *hr.Do, in I) (O, error)) {
	h.trials[name] = func(ctx context.Context, raw json.RawMessage) error {
		var in I
		if err := json.Unmarshal(raw, &in); err != nil {
			return err
		}
		_, err := Look(ctx, h, func(d *hr.Do) (O, error) { return f(d, in) })
		return err
	}
}
