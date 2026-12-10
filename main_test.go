package main

import (
	"image/png"
	"os"
	"slices"
	"testing"
	"time"

	"ai-limits/limits"

	"github.com/egoist/mygo/ui"
)

func sample() *app {
	now := time.Now()
	week := now.Add(141*time.Hour + 30*time.Minute)
	return newApp(map[string][]limits.Window{
		"codex":   {{ID: "primary", Label: "Monthly", UsedPercent: 4, DurationMins: 43200, ResetsAt: now.Add(101*time.Hour + 30*time.Minute)}},
		"copilot": {{ID: "premium", Label: "Monthly", UsedPercent: 84.93, DurationMins: 43200, ResetsAt: now.Add(14*24*time.Hour + 19*time.Hour)}},
		"amp": {
			{ID: "orb", Label: "Orb time", UsedPercent: 32.8, DurationMins: 43200, ResetsAt: now.Add(14 * 24 * time.Hour), Amount: "504h"},
			{ID: "agent", Label: "Agent", UsedPercent: 3.05, DurationMins: 43200, ResetsAt: now.Add(14 * 24 * time.Hour)},
		},
		"claude": {
			{ID: "seven_day", Label: "Weekly", UsedPercent: 2, DurationMins: 10080, ResetsAt: week},
			{ID: "seven_day_fable", Label: "Weekly · Fable", UsedPercent: 1, DurationMins: 10080, ResetsAt: week},
		},
	}, settings{}, now)
}

// clean fails the test on signals read outside bindings, effects that
// follow nothing, and signals written where views and effects run.
func clean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if u := tt.StaticEffects(); len(u) > 0 {
		t.Errorf("static effects: %v", u)
	}
	if u := tt.OwnedWrites(); len(u) > 0 {
		t.Errorf("owned writes: %v", u)
	}
}

// snap saves the view's image to $SNAP_DIR, to look at by eye.
func snap(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("SNAP_DIR")
	if dir == "" {
		return
	}
	f, err := os.Create(dir + "/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestView(t *testing.T) {
	for _, dark := range []bool{true, false} {
		tt := ui.NewTester(sample().view, popoverWidth, 720)
		tt.SetDark(dark)
		for _, want := range []string{"Codex", "Claude", "96%", "98%", "99%", "Weekly · Fable", "Copilot", "15%", "Amp", "504h", "Orb time"} {
			if !tt.HasText(want) {
				t.Errorf("missing %q in %q", want, tt.Texts())
			}
		}
		name := "light.png"
		if dark {
			name = "dark.png"
		}
		snap(t, tt, name)
		clean(t, tt)
	}
}

func TestPlaceholderAndErrors(t *testing.T) {
	a := newApp(nil, settings{}, time.Now())
	a.errs.Set(map[string]error{"codex": limits.ErrNotInstalled})
	tt := ui.NewTester(a.view, popoverWidth, 400)
	if !tt.HasText("Reading limits…") || !tt.HasText("Install the codex CLI and sign in to see its limits.") {
		t.Errorf("texts %q", tt.Texts())
	}
	clean(t, tt)
}

// A read that lands while the popover is open shows at once.
func TestReadLands(t *testing.T) {
	a := newApp(nil, settings{}, time.Now())
	a.loading.Set(true)
	tt := ui.NewTester(a.view, popoverWidth, 720)
	if !tt.HasText("Reading limits…") {
		t.Fatalf("texts %q", tt.Texts())
	}
	// One provider lands while the others still read.
	a.apply("claude", []limits.Window{{ID: "five_hour", Label: "5-hour", UsedPercent: 30, DurationMins: 300, ResetsAt: time.Now().Add(2 * time.Hour)}}, nil)
	tt.Frame()
	if !tt.HasText("70%") || !tt.HasText("5-hour") || !tt.HasText("Reading limits…") {
		t.Errorf("texts %q", tt.Texts())
	}
	for _, p := range providers {
		if p.id != "claude" {
			a.apply(p.id, nil, limits.ErrNotInstalled)
		}
	}
	a.loading.Set(false)
	tt.Frame()
	if !tt.HasText("70%") || tt.HasText("Reading limits…") {
		t.Errorf("texts %q", tt.Texts())
	}
	clean(t, tt)
}

func TestBadgeText(t *testing.T) {
	now := time.Now()
	in := func(d time.Duration) map[string][]limits.Window {
		return map[string][]limits.Window{
			"codex": {{ResetsAt: now.Add(29 * 24 * time.Hour)}},
			"amp": {
				{ID: "orb", Label: "Orb time", UsedPercent: 32.8, DurationMins: 43200, ResetsAt: now.Add(14 * 24 * time.Hour), Amount: "504h"},
				{ID: "agent", Label: "Agent", UsedPercent: 3.05, DurationMins: 43200, ResetsAt: now.Add(14 * 24 * time.Hour)},
			},
			"claude": {{ResetsAt: now.Add(d)}, {}},
		}
	}
	for d, want := range map[time.Duration]string{
		13*time.Hour + 40*time.Minute: "13h",
		time.Hour:                     "1h",
		45 * time.Minute:              "45m",
		25 * time.Hour:                "",
		-time.Minute:                  "",
	} {
		if got := badgeText(in(d), badgeAny, now); got != want {
			t.Errorf("%v: got %q, want %q", d, got, want)
		}
	}
}

func TestBadgeOnly(t *testing.T) {
	now := time.Now()
	w := map[string][]limits.Window{
		"copilot": {{ResetsAt: now.Add(18 * time.Hour)}},
		"claude":  {{ResetsAt: now.Add(5 * time.Hour)}},
	}
	for only, want := range map[string]string{badgeAny: "5h", "copilot": "18h", "claude": "5h", "codex": "", badgeOff: ""} {
		if got := badgeText(w, only, now); got != want {
			t.Errorf("%q: got %q, want %q", only, got, want)
		}
	}
}

func TestBadgePicker(t *testing.T) {
	a := sample()
	a.settings.Set(settings{Order: []string{"claude"}})
	var saved []settings
	a.save = func(s settings) { saved = append(saved, s) }
	a.setBadge("claude")
	if a.settings.Peek().Badge != "claude" || len(saved) != 1 || saved[0].Badge != "claude" || !slices.Equal(saved[0].Order, []string{"claude"}) {
		t.Fatalf("settings %+v, saved %+v", a.settings.Peek(), saved)
	}
	tt := ui.NewTester(a.view, popoverWidth, 720)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Menu bar badge") || !tt.HasText("Claude") {
		t.Errorf("texts %q", tt.Texts())
	}
	if err := tt.Click("Menu bar badge"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Off"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.settings.Peek().Badge; got != badgeOff {
		t.Errorf("badge %q after choosing Off, texts %q", got, tt.Texts())
	}
	snap(t, tt, "settings.png")
	clean(t, tt)
}

func TestReorder(t *testing.T) {
	a := sample()
	var saved []settings
	a.save = func(s settings) { saved = append(saved, s) }
	tt := ui.NewTester(a.view, popoverWidth, 720)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("96%") || !tt.HasText("Settings") {
		t.Fatalf("settings screen texts %q", tt.Texts())
	}
	if err := tt.Click("Move Copilot up"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Move Codex down"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	want := []string{"copilot", "codex", "claude", "amp"}
	if !slices.Equal(a.settings.Peek().Order, want) || len(saved) != 2 || !slices.Equal(saved[1].Order, want) {
		t.Fatalf("order %v, saved %v", a.settings.Peek().Order, saved)
	}
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	texts := tt.Texts()
	if i, j := slices.Index(texts, "Copilot"), slices.Index(texts, "Codex"); i < 0 || j < 0 || i > j {
		t.Errorf("limits not in the new order: %q", texts)
	}
	clean(t, tt)
}

// A provider unchecked in the settings leaves the limits, and comes back
// as it is checked again.
func TestHide(t *testing.T) {
	a := sample()
	var saved []settings
	a.save = func(s settings) { saved = append(saved, s) }
	tt := ui.NewTester(a.view, popoverWidth, 720)
	for _, step := range []string{"Settings", "Show Claude", "Done"} {
		if err := tt.Click(step); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if tt.HasText("Claude") || tt.HasText("Weekly · Fable") || !tt.HasText("Codex") || !tt.HasText("Amp") {
		t.Errorf("texts with Claude hidden %q", tt.Texts())
	}
	if len(saved) != 1 || !slices.Equal(saved[0].Hidden, []string{"claude"}) {
		t.Errorf("saved %+v", saved)
	}
	for _, step := range []string{"Settings", "Show Claude", "Done"} {
		if err := tt.Click(step); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if !tt.HasText("Weekly · Fable") || len(a.settings.Peek().Hidden) != 0 {
		t.Errorf("texts %q, hidden %v", tt.Texts(), a.settings.Peek().Hidden)
	}
	clean(t, tt)
}

func TestOrdered(t *testing.T) {
	var ids []string
	for _, p := range ordered([]string{"copilot", "gone", "copilot"}) {
		ids = append(ids, p.id)
	}
	if want := []string{"copilot", "codex", "claude", "amp"}; !slices.Equal(ids, want) {
		t.Errorf("got %v, want %v", ids, want)
	}
}
