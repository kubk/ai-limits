package main

import (
	_ "embed"
	"errors"
	"fmt"
	"slices"

	"ai-limits/limits"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sfsymbols"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const popoverWidth = 460

// popoverOpacity is how much of the window color covers the popover's glass.
const popoverOpacity = 0.82

var (
	// box is the popover's content; boxed adds the tile it sits on where
	// the popover draws no material of its own.
	box   = s.Of(s.Width(s.Fill), s.Padding(14), s.Gap(14))
	boxed = s.Of(box, s.Background(s.Palette.Surface), s.Radius(12), s.BorderWidth(1), s.BorderColor(s.Palette.Border))

	heading = s.Of(s.FontSize(13), s.FontWeight(s.Semibold))
	center  = s.Align(s.Center)

	// card is the rounded tile around a meter, a note or a setting.
	card = s.Of(
		s.Direction(s.Horizontal), s.Radius(10), s.BorderWidth(1),
		s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(255, 255, 255, 0.045))),
		s.BorderColor(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.06))),
	)
	settingRow = s.Of(card, s.PaddingStart(12), s.PaddingEnd(6), s.PaddingY(6), center, s.Gap(8))
	noteText   = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	bigNumber  = s.Of(s.FontSize(26), s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.LetterSpacing(-0.4))
	small      = s.FontSize(12)

	iconButtonStyle = s.Of(s.Width(24), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center))
	hoverable       = s.Hover(s.Background(s.Palette.SurfaceHover))

	// The bar's colors (T3's muted, foreground and chip background).
	barMuted  = s.LightDark(s.Hex("#FAFAFA"), s.RGBA(255, 255, 255, 0.03))
	barFg     = s.LightDark(s.Hex("#18181B"), s.Hex("#F5F5F5"))
	barChipBg = s.LightDark(s.RGBA(250, 250, 250, 0.85), s.RGBA(0, 0, 0, 0.85))
	chipText  = s.Of(s.FontSize(11), s.FontWeight(s.Medium))
)

// view is the popover. It runs once as the popover opens; what changes
// after is read from the app's signals in bindings.
func (a *app) view() {
	c := ui.Current()
	// The popover's own material on macOS 26 is the clear Liquid Glass,
	// which a bright window behind washes out: a mostly opaque backing in
	// the window color keeps the text readable over anything, with a hint
	// of the glass left. Without the material, the box draws its own tile.
	vibrant := c.Vibrancy()
	c.Root().Style(s.Background(func() s.Color {
		if vibrant.Get() {
			return s.Palette.Background.Alpha(popoverOpacity)
		}
		return s.Transparent
	}))
	ui.Shortcut(ui.Cmd, ui.KeyR, a.refresh)
	ui.Shortcut(ui.Cmd, ui.KeyQ, mygo.App.Quit)

	ui.Column().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return box
		}
		return boxed
	})).Children(func() {
		ui.Show(a.editing, a.settingsScreen, a.limitsScreen)
	})
}

// iconButton is a 24pt square header or row button with an SF Symbol,
// with a tooltip unless tip is "".
func iconButton(label, tip, symbol string, disabled bool, click func()) ui.Element {
	color := s.Palette.TextMuted
	st := s.Of(iconButtonStyle, hoverable)
	if disabled {
		color, st = color.Alpha(0.35), iconButtonStyle
	}
	btn := ui.ButtonBase().Label(label)
	if tip != "" {
		btn = btn.Tooltip(tip)
	}
	return btn.Disabled(disabled).OnClick(click).Style(st).Children(func() {
		sfsymbols.Symbol(symbol).Size(13).Color(color).Weight(sfsymbols.Medium)
	})
}

func (a *app) limitsScreen() {
	ui.Row().Style(center, s.Gap(4)).Children(func() {
		ui.Text("Usage limits").Style(heading)
		ui.Spacer()
		ui.ButtonBase().Label("Refresh").Tooltip("Refresh  ⌘R").Disabled(a.loading).
			OnClick(a.refresh).Style(iconButtonStyle, hoverable).Children(func() {
			ui.Show(a.loading, func() {
				ui.Spinner().Style(s.Width(13), s.Height(13))
			}, func() {
				sfsymbols.Symbol("arrow.clockwise").Size(13).Color(s.Palette.TextMuted).Weight(sfsymbols.Medium)
			})
		})
		iconButton("Settings", "", "gearshape", false, func() { a.editing.Set(true) })
	})
	ui.For(func() []provider {
		st := a.settings.Get()
		return slices.DeleteFunc(ordered(st.Order), func(p provider) bool { return slices.Contains(st.Hidden, p.id) })
	},
		func(p provider) string { return p.id }, a.section)
}

// settingsScreen lists the providers, without their limits, each with
// buttons to move it up or down, and the badge's picker.
func (a *app) settingsScreen() {
	ui.Row().Style(center, s.Gap(4)).Children(func() {
		ui.Text("Settings").Style(heading)
		ui.Spacer()
		iconButton("Done", "", "checkmark", false, func() { a.editing.Set(false) })
	})
	ui.Column().Style(s.Gap(6)).Children(func() {
		// Made again as the order or the shown providers change: the
		// first and last rows' buttons are disabled.
		ui.Dynamic(func() {
			st := a.settings.Get()
			list := ordered(st.Order)
			for i, p := range list {
				shown := ui.NewSignal(!slices.Contains(st.Hidden, p.id))
				ui.Row().Style(settingRow).Children(func() {
					ui.Icon(p.icon).Style(s.Width(15), s.Height(15), s.TextColor(p.color))
					ui.Text(p.name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.Grow(1))
					iconButton("Move "+p.name+" up", "Move up", "chevron.up", i == 0, func() { a.move(i, -1) })
					iconButton("Move "+p.name+" down", "Move down", "chevron.down", i == len(list)-1, func() { a.move(i, +1) })
					ui.Checkbox(shown, "").Label("Show " + p.name).Tooltip("Show in the limits").Style(s.MarginStart(4)).
						OnChange(func() { a.setShown(p.id, shown.Peek()) })
				})
			}
		})
	})
	a.badgePicker()
}

// badgeChoices are the menu bar badge's choices, as the picker names them.
func badgeChoices() (names, ids []string) {
	names, ids = []string{"Any provider"}, []string{badgeAny}
	for _, p := range providers {
		names, ids = append(names, p.name), append(ids, p.id)
	}
	return append(names, "Off"), append(ids, badgeOff)
}

// badgePicker chooses whose resets the menu bar badge counts down to.
func (a *app) badgePicker() {
	names, ids := badgeChoices()
	choice := ui.NewSignal(names[max(0, slices.Index(ids, a.settings.Peek().Badge))])
	ui.Row().Style(settingRow).Children(func() {
		ui.Text("Menu bar badge").Style(s.FontSize(13), s.FontWeight(s.Medium))
		badgeInfo()
		ui.Spacer()
		ui.Select(choice, names).Label("Menu bar badge").OnChange(func() {
			if j := slices.Index(names, choice.Peek()); j >= 0 {
				a.setBadge(ids[j])
			}
		})
	})
}

// badgeInfo is the info button beside the badge's label: hovering it
// shows what the badge is, and a click keeps that open until a press
// outside or Escape.
func badgeInfo() {
	open := ui.NewSignal(false)
	pinned := false
	ui.Effect(func() {
		if !open.Get() {
			pinned = false
		}
	})
	btn := ui.ButtonBase().Label("About the menu bar badge").
		OnHover(func(in bool) {
			if !pinned {
				open.Set(in)
			}
		}).
		OnClick(func() {
			pinned = !pinned
			open.Set(pinned)
		}).
		Style(s.Width(18), s.Height(18), s.Radius(9), s.Align(s.Center), s.Justify(s.Center), hoverable).
		Children(func() {
			sfsymbols.Symbol("info.circle").Size(12).Color(s.Palette.TextMuted)
		})
	ui.Popover(btn, open, func(panel ui.Element) {
		panel.Style(s.Width(220), s.Padding(10), s.Radius(10))
		ui.Text("Counts down to the next limit reset of the provider you choose, once it is less than a day away.").
			Style(noteText)
	}, ui.Placement{Side: ui.SideTop, Offset: 6})
}

func (a *app) section(p provider) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(center, s.Gap(7), s.PaddingStart(2)).Children(func() {
			ui.Icon(p.icon).Style(s.Width(15), s.Height(15), s.TextColor(p.color))
			ui.Text(p.name).Style(heading)
		})
		// Made again as a read brings new numbers or errors.
		ui.Dynamic(func() {
			windows, read := a.windows.Get()[p.id]
			err := a.errs.Get()[p.id]
			switch {
			case !read && err == nil:
				placeholder()
			case read && len(windows) == 0 && err == nil:
				note("No limits reported.")
			}
			for _, w := range windows {
				a.meter(w, p.color)
			}
			if err != nil {
				msg := err.Error()
				if errors.Is(err, limits.ErrNotInstalled) {
					msg = fmt.Sprintf("Install the %s CLI and sign in to see its limits.", p.cli)
				} else if len(windows) > 0 {
					msg = "Showing earlier numbers: " + msg
				}
				note(msg)
			}
		})
	})
}

func note(msg string) {
	ui.Row().Style(card, s.Padding(12)).Children(func() {
		ui.Text(msg).Style(noteText, s.Grow(1))
	})
}

func placeholder() {
	ui.Row().Style(card, s.Padding(12), s.Height(70), center, s.Gap(8)).Children(func() {
		ui.Spinner().Style(s.Width(14), s.Height(14))
		ui.Text("Reading limits…").Style(noteText)
	})
}

// meter is one allowance: how much is left, and a bar of it with the
// even-pace mark and the time to the reset, as T3 Code's limits view.
func (a *app) meter(w limits.Window, color s.Color) {
	left := w.Remaining()
	ui.Row().Style(card, s.PaddingX(14), s.PaddingY(12), s.Gap(16), center).Children(func() {
		ui.Column().Style(s.Width(118), s.Gap(1)).Children(func() {
			ui.Text(w.Label).Style(small, s.SingleLine(true))
			ui.Row().Style(s.Align(s.Baseline), s.Gap(5)).Children(func() {
				if w.Amount != "" {
					// No "left": an amount such as $19.39 fills the column.
					ui.Text(w.Amount).Style(bigNumber)
				} else {
					ui.Text(fmt.Sprintf("%d%%", left)).Style(bigNumber)
					ui.Text("left").Style(small, s.TextColor(s.Palette.TextMuted))
				}
				ui.DynamicOn(func() limits.Pace { return w.Pace(a.now.Get()) }, paceIcon)
			})
		})
		a.bar(w, left, color)
	})
}

// Lucide's trending-down, gauge and trending-up, as T3's PaceIcon.
var (
	trendingDown = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 17h6v-6"/><path d="m22 17-8.5-8.5-5 5L2 7"/></svg>`))
	trendingUp   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 7h6v6"/><path d="m22 7-8.5 8.5-5-5L2 17"/></svg>`))
	gauge        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 14 4-4"/><path d="M3.34 19a10 10 0 1 1 17.32 0"/></svg>`))
)

func paceIcon(p limits.Pace) {
	var icon *ui.SVG
	var tip string
	switch p {
	case limits.PaceUnder:
		icon, tip = trendingDown, "Under pace: some will be left at reset"
	case limits.PaceOn:
		icon, tip = gauge, "On pace: usage matches the time gone by"
	case limits.PaceAhead:
		icon, tip = trendingUp, "Ahead of pace: may run out before reset"
	default:
		return
	}
	ui.Icon(icon).Tooltip(tip).Style(s.Width(14), s.Height(14), s.Y(2), s.TextColor(s.Palette.TextMuted))
}

// bar is T3 Code's pooled limit bar: the provider's color at 35% for what
// is left (70% on light, where 35% washes out), faint hatching over what is
// used, the even-pace tick in a gap cut from the bar, and the reset chip at
// its end. It paints as of a.now, and again as that moves.
func (a *app) bar(w limits.Window, left int, color s.Color) {
	remaining := float32(left) / 100
	tip := ""
	if !w.ResetsAt.IsZero() {
		tip = "Resets " + w.ResetsAt.Local().Format("Mon, Jan 2 at 15:04")
	}
	// tick is where the even-pace mark goes, kept 3px inside the ends.
	tick := func(r ui.Rect, pace float64) float32 {
		return max(r.X+3, min(r.X+r.W*float32(pace)/100, r.X+r.W-3))
	}
	const radius = 6
	fill := s.LightDark(color.Alpha(0.7), color.Alpha(0.35))
	hatching := s.LightDark(color.Alpha(0.35), color.Alpha(0.2))
	var el ui.Element
	ui.Row().Ref(&el).Tooltip(tip).Style(s.Grow(1), s.Height(32), s.Radius(radius), s.PaddingX(8), center).
		Draw(func(p *ui.Painter, r ui.Rect) {
			pace, hasPace := w.PaceRemaining(a.now.Peek())
			fillW := r.W * remaining
			// Hatching at 135°, 1px lines every 5px, over the used part.
			used := ui.Rect{X: r.X + fillW, Y: r.Y, W: r.W - fillW, H: r.H}
			var hatch ui.Path
			for x := used.X - r.H; x < used.X+used.W; x += 5 {
				hatch.MoveTo(x, r.Y+r.H).LineTo(x+r.H, r.Y)
			}
			hatch.Cap(ui.ButtCap)
			paint := func() {
				p.Fill(r, barMuted, radius)
				if fillW > 0 {
					p.Fill(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, fill, radius)
				}
				if used.W > 0 {
					p.Clip(used, 0, func() { p.StrokePath(&hatch, 1, hatching) })
				}
			}
			p.Clip(r, radius, func() {
				if !hasPace {
					paint()
					return
				}
				// A transparent slot 6px wide around the tick.
				at := tick(r, pace)
				p.Clip(ui.Rect{X: r.X, Y: r.Y, W: at - 3 - r.X, H: r.H}, 0, paint)
				p.Clip(ui.Rect{X: at + 3, Y: r.Y, W: r.X + r.W - at - 3, H: r.H}, 0, paint)
			})
		}).
		DrawOver(func(p *ui.Painter, r ui.Rect) {
			now := a.now.Peek()
			// As T3's: the tick first, then the reset chip pinned to the
			// bar's end, which covers the tick where they meet.
			if pace, ok := w.PaceRemaining(now); ok {
				p.Fill(ui.Rect{X: tick(r, pace) - 1, Y: r.Y + 2, W: 2, H: r.H - 4}, barFg, 1)
			}
			if w.ResetsAt.IsZero() {
				return
			}
			l := p.ShapeText("↻ "+limits.FormatDuration(w.ResetsAt.Sub(now)), chipText, 0)
			cw, ch := l.Width+12, l.Height+4
			chip := ui.Rect{X: r.X + r.W - 8 - cw, Y: r.Y + (r.H-ch)/2, W: cw, H: ch}
			p.Fill(chip, barChipBg, 3)
			p.Text(l, chip.X+6, chip.Y+2, barFg)
		})
	// Draw follows no signal: paint again as the clock moves.
	ui.Effect(func() {
		a.now.Get()
		el.Repaint()
	})
}

// The brand marks T3 Code shows (apps/web/src/components/Icons.tsx).
var (
	//go:embed icons/openai.svg
	openaiSVG []byte
	//go:embed icons/claude.svg
	claudeSVG []byte
	// VS Code's codicon (CC BY 4.0).
	//go:embed icons/copilot.svg
	copilotSVG []byte
	// The three bars of the "m" in Amp's wordmark (ampcode.com/favicon.svg).
	//go:embed icons/amp.svg
	ampSVG []byte

	openaiIcon  = ui.MustParseSVG(openaiSVG)
	claudeIcon  = ui.MustParseSVG(claudeSVG)
	copilotIcon = ui.MustParseSVG(copilotSVG)
	ampIcon     = ui.MustParseSVG(ampSVG)
)
