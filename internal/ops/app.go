package ops

import (
	"context"
	"io/fs"
	"slices"

	"github.com/eigen-hq/eigen-hr/internal/hr"
	"github.com/eigen-hq/eigen-kit/app"
)

// App is Eigen HR as the kit runs it.
func App(ui fs.FS, version string) app.App { return (&HR{}).app(ui, version) }

func (h *HR) app(ui fs.FS, version string) app.App {
	tables, err := fs.Sub(hr.Migrations, "migrations")
	if err != nil {
		panic(err)
	}
	return app.App{
		Name: "hr", Title: "HR", Version: version, Migrations: tables, UI: ui,
		Setup: h.Setup, Prompt: h.prompt, Guide: guide, Features: h.features, Public: h.Public, MayFile: h.MayFile, MayUse: h.MayUse, MayAct: h.MayAct, MayUndo: h.mayUndo, Person: h.mine, Periods: h.periods, Calendar: h.days,
		Waiting: h.waiting, Short: short, Answers: h.answers, WorksWith: []string{"office"},
		Shortcuts: []app.Shortcut{
			{Name: t("Sag mir etwas", "Tell me something"), URL: "/?say"},
			{Name: t("Meine Zeit", "My time"), URL: "/time"},
			{Name: t("Urlaub", "Time off"), URL: "/leave"},
		},
		Demo: h.demo, DemoPeople: slices.Concat(bakery, guests), DemoModel: h.demoModel,
	}
}

// features is what the page has to know at its start.
func (h *HR) features(ctx context.Context, k *app.Kit) map[string]any {
	type mine struct {
		ID         string
		HR         bool
		Lead, Plan bool
		Proofs     bool
	}
	x, err := Look(ctx, h, func(d *hr.Do) (mine, error) {
		lead, err := d.IsLead()
		if err != nil {
			return mine{}, err
		}
		plan, err := d.Plans()
		if err != nil {
			return mine{}, err
		}
		proofs, err := d.ShowsProofs()
		return mine{ID: d.By.ID, HR: d.By.HR, Lead: lead, Plan: plan, Proofs: proofs}, err
	})
	if err != nil {
		k.Log.Error("features", "error", err)
	}
	return map[string]any{"id": x.ID, "hr": x.HR, "lead": x.Lead, "plan": x.Plan, "proofs": x.Proofs}
}
