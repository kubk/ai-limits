// AI Limits is a menu bar app: a click on its icon opens a popover with the
// usage limits of Codex, Claude, Copilot and Amp, read through their own CLIs.
package main

import (
	"context"
	"errors"
	"log"
	"maps"
	"sync"
	"time"

	"ai-limits/limits"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// minRefreshGap stops quick repeated opens or Refresh clicks from
// hammering the CLIs. Limits are read only when the popover opens or on
// Refresh: there is no timer and no read at launch.
const minRefreshGap = 10 * time.Second

type app struct {
	tray  *mygo.Tray
	panel *mygo.Window // the open popover, or nil

	// Read and written on the main thread only. What the popover shows is
	// in signals, which its view follows.
	windows  *ui.Signal[map[string][]limits.Window] // the last numbers read, by provider
	errs     *ui.Signal[map[string]error]           // the last read's failure, by provider
	loading  *ui.Signal[bool]
	editing  *ui.Signal[bool]      // the popover shows the settings screen
	settings *ui.Signal[settings]  // set whole, never changed in place
	now      *ui.Signal[time.Time] // the clock the countdowns read, moved each minute
	badge    string                // the text on the tray icon's badge
	save     func(settings)        // keeps the settings on disk; nil in tests
	lastLoad time.Time             // when the last read started, for minRefreshGap
}

// newApp starts from the numbers and settings given, as of now.
func newApp(windows map[string][]limits.Window, st settings, now time.Time) *app {
	if windows == nil {
		windows = map[string][]limits.Window{}
	}
	return &app{
		// The maps are replaced on every change: nil equality notifies
		// on each Set.
		windows:  ui.NewSignalFunc(windows, nil),
		errs:     ui.NewSignalFunc(map[string]error{}, nil),
		loading:  ui.NewSignal(false),
		editing:  ui.NewSignal(false),
		settings: ui.NewSignalFunc(st, nil),
		now:      ui.NewSignal(now),
	}
}

// provider is one service the popover shows, with its look in T3 Code
// (usageProviders.ts, Icons.tsx).
type provider struct {
	id, name string
	cli      string // the CLI the limits are read through
	read     func(context.Context) ([]limits.Window, error)
	color    s.Color // light and dark; bars fill with a translucent tint of it
	icon     *ui.SVG
}

var providers = []provider{
	// Codex draws in the contrast foreground.
	{"codex", "Codex", "codex", limits.Codex, s.LightDark(s.Hex("#18181B"), s.RGB(255, 255, 255)), openaiIcon},
	{"claude", "Claude", "claude", limits.Claude, s.Hex("#D97757"), claudeIcon},
	// Copilot's purple, lighter on dark as GitHub's.
	{"copilot", "Copilot", "gh", limits.Copilot, s.LightDark(s.Hex("#8534F3"), s.Hex("#A371F7")), copilotIcon},
	// Amp's dark green, brighter on dark.
	{"amp", "Amp", "amp", limits.Amp, s.LightDark(s.Hex("#1F6B45"), s.Hex("#5FD38D")), ampIcon},
}

// refresh reads all providers in parallel, off the main thread. Each
// answer shows as it lands; loading stays on until the last one.
func (a *app) refresh() {
	if a.loading.Peek() {
		return
	}
	if time.Since(a.lastLoad) < minRefreshGap {
		return
	}
	a.loading.Set(true)
	a.lastLoad = time.Now()
	var wg sync.WaitGroup
	for _, p := range providers {
		wg.Go(func() {
			w, err := p.read(context.Background())
			a.onMain(func() { a.apply(p.id, w, err) })
		})
	}
	go func() {
		wg.Wait()
		// After every apply above: RunOnMain waits for its fn to run.
		a.onMain(func() {
			a.loading.Set(false)
			go saveCache(a.windows.Peek()) // a new map, which nothing changes
		})
	}()
}

// apply takes one provider's answer into new maps. Earlier numbers stay
// through a failure, unless the CLI is gone.
func (a *app) apply(id string, w []limits.Window, err error) {
	windows, errs := maps.Clone(a.windows.Peek()), maps.Clone(a.errs.Peek())
	if err != nil {
		errs[id] = err
		if errors.Is(err, limits.ErrNotInstalled) {
			delete(windows, id)
		}
	} else {
		windows[id] = w
		delete(errs, id)
	}
	a.windows.Set(windows)
	a.errs.Set(errs)
	a.now.Set(time.Now())
	a.updateIcon()
}

// onMain runs fn on the main thread, through the popover while it is open
// so that it shows what fn changed.
func (a *app) onMain(fn func()) {
	mygo.RunOnMain(func() {
		if a.panel != nil {
			a.panel.Update(fn)
		} else {
			fn()
		}
	})
}

// updateIcon redraws the tray icon when its badge's text changes.
func (a *app) updateIcon() {
	if a.tray == nil { // in tests
		return
	}
	b := badgeText(a.windows.Peek(), a.settings.Peek().Badge, time.Now())
	if b == a.badge {
		return
	}
	a.badge = b
	if err := a.tray.SetIcon(trayIcon(b), true); err != nil {
		log.Print("tray icon: ", err)
	}
}

func (a *app) toggle() {
	if a.panel != nil {
		a.panel.Close()
		return
	}
	a.now.Set(time.Now())
	a.panel = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:       a.tray,
		Placement:  mygo.PlacementBottom,
		Width:      popoverWidth,
		Height:     300,
		FitContent: true,
		MinWidth:   popoverWidth,
		MaxWidth:   popoverWidth,
		Focusable:  true,
		Popover:    true,
		Content:    ui.View(a.view),
	})
	snapResizes(a.panel)
	a.panel.OnClosed(func() {
		a.panel = nil
		a.editing.Set(false) // the next open shows the limits
	})
	a.refresh()
}

func (a *app) ready() {
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{
		Icon:           trayIcon(""),
		IconIsTemplate: true,
		ToolTip:        "AI Limits",
	})
	if err != nil {
		log.Fatal("tray: ", err)
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Show Limits", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggle() }},
		{Label: "Refresh", Click: func(*mygo.MenuItem, *mygo.Window) { a.refresh() }},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	})
	a.tray.OnClick(a.toggle)
	a.tray.OnRightClick(func() {
		if a.panel != nil {
			a.panel.Close()
		}
		// The menu for this popup only, so that left clicks keep toggling
		// the popover.
		a.tray.SetMenu(menu)
		defer a.tray.SetMenu(nil)
		a.tray.PopUpMenu()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.tray.Destroy() })
	// The badge and the popover count down from the last numbers read,
	// without reading.
	a.updateIcon()
	go func() {
		for range time.Tick(time.Minute) {
			a.onMain(func() {
				a.now.Set(time.Now())
				a.updateIcon()
			})
		}
	}()
	// The login shell's PATH, ready before the first click needs it.
	go limits.Prepare()
}

func main() {
	mygo.App.SetName("AI Limits") // before loadCache, which is under the app's name
	a := newApp(loadCache(), loadSettings(), time.Now())
	a.save = func(s settings) { go saveSettings(s) }
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	// The popover is the app's only window: keep running as it closes.
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(a.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
