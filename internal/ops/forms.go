package ops

import (
	"context"

	"github.com/eigen-hq/eigen-hr/internal/forms"
	"github.com/eigen-hq/eigen-hr/internal/hr"
)

// forms lets a sentence fill in the forms: readForm of the kit, with the rules of internal/forms. A rule sees what
// the person at the form sees and saves nothing.
func (h *HR) forms() {
	h.k.Fills(forms.All(func(ctx context.Context, f func(d *hr.Do) error) error {
		_, err := Look(ctx, h, func(d *hr.Do) (none, error) { return none{}, d.Named(f(d)) })
		return err
	})...)
}
