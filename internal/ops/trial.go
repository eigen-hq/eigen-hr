package ops

import (
	"context"
	"errors"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/op"
	"github.com/eigen-hq/eigen-kit/store"
)

// A question asks a person for a yes. Before it is put the call is tried and
// taken back in the same breath (op.Try): an AI hears at once what stands in
// the way and can clear it up, and nobody says yes to something that then does
// not work or was never theirs to decide.

var errTried = errors.New("only tried")

// tries is the trial of an operation that only touches the app's own data.
func tries[I, O any](h *HR, f func(d *hr.Do, in I) (O, error)) op.Option[I] {
	return op.Try(func(ctx context.Context, in I) error {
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
