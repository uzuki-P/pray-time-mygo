package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/uzuki-P/pray-time-mygo/internal/prayer"
	"github.com/uzuki-P/pray-time-mygo/internal/store"
)

const (
	rowHeight   = 34
	railInset   = 11
	listPadX    = 10
	listPadY    = 6
	checkSize   = 22
	tabularNums = "tnum"
)

// palette is the light or dark palette the theme setting picks.
func (a *app) palette() Palette {
	switch a.state.ThemeMode() {
	case store.ThemeLight:
		return lightPalette
	case store.ThemeDark:
		return darkPalette
	}
	if mygo.Theme.IsDark() {
		return darkPalette
	}
	return lightPalette
}

func display(s string, size float32, weight int) ui.Element {
	return ui.Text(s).Style(style.Font(displayFont), style.FontSize(size), style.FontWeight(style.Weight(weight)))
}

func body(s string, size float32, weight int) ui.Element {
	return ui.Text(s).Style(style.FontSize(size), style.FontWeight(style.Weight(weight)))
}

func figures(s string, size float32, weight int) ui.Element {
	return body(s, size, weight).Style(style.FontFeatures(tabularNums))
}

func (a *app) popupView() {
	ui.Shortcut(0, ui.KeyEscape, func() { a.popup.Hide(); a.syncMenu() })
	a.themed(a.popupBody)
}

func (a *app) popupBody(p Palette) {
	// A tick normally affects only the countdown and rail. Rebuild rows
	// when the day, next prayer or completion state changes.
	type key struct {
		date     prayer.Date
		next     prayer.Time
		revision int
	}
	ui.DynamicOn(func() key {
		a.clock.Get()
		return key{a.sched.Today().Date, a.sched.Countdown().Next, a.scheduleChanged.Get()}
	}, func(key) { a.scheduleView(p) })
}

func (a *app) scheduleView(p Palette) {
	day := a.sched.Today()
	cd := a.sched.Countdown()
	now := a.sched.Now()
	due, hasDue := prayer.LatestDue(day, a.sched.CompletedSet(), now)

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.Surface)).Children(func() {
		sky := skyColors["Isha"]
		if cd.OK {
			sky = skyColors[cd.Next.Name]
		}
		header := ui.Column().Style(style.Padding(14, 18, 12, 18), style.Gap(0), ui.GradientFill(ui.LinearGradient{From: sky.Alpha(0.2).Over(p.Surface), To: p.Surface, Angle: 180})).DragWindow()

		header.Children(func() {
			if !cd.OK {
				body("No prayer times for this place today", 13, 500).Style(style.TextColor(p.Muted()))
				return
			}
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				body("Next prayer", 12, 500).Style(style.TextColor(p.Muted()), style.Grow(1))
				display(prayer.ArabicNames[cd.Next.Name], 15, 500).Style(style.TextColor(p.Muted()))
			})
			display(cd.Next.Name, 32, 700).Style(style.TextColor(p.OnSurface))
			ui.Row().Style(style.Align(style.End), style.Gap(6)).Children(func() {
				ui.Text(func() string {
					a.clock.Get()
					return "in " + prayer.CompactRemaining(a.sched.Countdown().Remaining)
				}).Style(style.FontSize(15), style.FontWeight(600), style.FontFeatures(tabularNums)).Style(style.TextColor(p.Accent))
				figures("at "+cd.Next.DisplayTime(), 13, 400).Style(style.TextColor(p.Muted()))
			})
		})

		rail := ui.Column().Style(style.Padding(listPadY, listPadX)).Draw(func(pt *ui.Painter, r ui.Rect) {
			drawRail(pt, r, day, prayer.RailPosition(day, a.clock.Peek()), p)
		})
		ui.Effect(func() { a.clock.Get(); rail.Repaint() })
		rail.Children(func() {
			for _, t := range day.Times {
				a.scheduleRow(p, t, cd, due, hasDue, now)
			}
		})

		ui.Box().Style(style.Height(1), style.Background(p.Divider()))
		footer := ui.Row().Style(style.Padding(9, 18, 10, 18), style.Gap(10), style.Align(style.Center), style.Cursor(style.CursorPointer))
		footer.Style(style.Hover(style.Background(p.OnSurface.Alpha(0.04))))
		footer.Children(func() {
			body(day.Region.DisplayName(), 12, 400).Style(style.TextColor(p.Muted()), style.SingleLine(true), style.Grow(1), style.Shrink(1))
			body("Settings", 12, 600).Style(style.TextColor(p.Accent))
		})
		footer.Label("Settings").OnClick(func() {
			a.showSettings()
		})
	})
}

func (a *app) scheduleRow(p Palette, t prayer.Time, cd prayer.Countdown, due prayer.Time, hasDue bool, now time.Time) {
	done := a.sched.IsCompleted(t)
	isNext := cd.OK && cd.Next.Equal(t)
	isDue := hasDue && due.Equal(t)
	arrived := !t.Instant.After(now)

	row := ui.Row().Style(style.Height(rowHeight), style.Radius(10), style.Align(style.Center), style.Padding(0, 2, 0, railInset*2+6))
	if isDue {
		row.Style(style.Background(p.Due.Alpha(0.12)))
	}
	row.Children(func() {
		if t.IsPrayer() {
			weight, color := 500, p.OnSurface
			if isNext || isDue {
				weight = 700
			}
			if done {
				color = p.Faint()
			} else if isNext {
				color = p.Accent
			}
			display(t.Name, 16, weight).Style(style.TextColor(color), style.Grow(1))
		} else {
			body(t.Name, 12, 400).Style(style.TextColor(p.Faint()), style.Grow(1))
		}
		if isDue {
			body("Due", 11, 700).Style(style.TextColor(p.Due), style.Margin(0, 8, 0, 0))
		}
		size, weight, color := float32(14), 500, p.Muted()
		if !t.IsPrayer() {
			size = 12
		}
		if isNext || isDue {
			weight = 600
		}
		if !t.IsPrayer() || done {
			color = p.Faint()
		} else if isNext {
			color = p.Accent
		}
		figures(t.DisplayTime(), size, weight).Style(style.TextColor(color))
		ui.Row().Style(style.Width(32), style.Justify(style.End)).Children(func() {
			if t.IsPrayer() {
				box := a.prayerCheck(p, t, done, isDue, arrived)
				if arrived {
					box.OnClick(func() {
						if !done {
							a.checked, a.checkedAt = t, ui.Current().Now()
						}
						a.markPrayed(t, !done)
					})
				}
			}
		})
	})
}

var checkPop = spring{0.42, stiffnessMedium}

// prayerCheck is the round check box of a prayer: teal and ticked when
// completed, ringed in coral while due, faint until the prayer arrives.
// Turning completed, it pops in from small and sends out a ring.
func (a *app) prayerCheck(p Palette, t prayer.Time, done, due, enabled bool) ui.Element {
	name := t.Name
	ring := p.OnSurface.Alpha(0.3)
	if due {
		ring = p.Due
	}
	fill := p.Prayed.Alpha(0)
	if done {
		fill, ring = p.Prayed, p.Prayed
	}
	label := "Mark " + name + " as prayed"
	if done {
		label = "Mark " + name + " as not prayed"
	}

	holder := ui.Box().Style(style.Width(checkSize+8), style.Height(checkSize+8), style.Align(style.Center), style.Justify(style.Center))
	pop := ui.NewSignal(float32(1))
	if done && a.checked.Equal(t) && !a.checkedAt.IsZero() {
		start := a.checkedAt
		a.checkedAt = time.Time{}
		burst := float32(0)
		pop.Set(0.55)
		ui.OnFrame(func(f ui.Frame) bool {
			elapsed := float64(f.Now.Sub(start).Microseconds()) / 1000
			burst = tween(elapsed, 0, 380, 0, 1, fastOutSlowIn)
			holder.Repaint()
			if elapsed >= checkPop.settle(0.45) && burst >= 1 {
				pop.Set(1)
				return false
			}
			pop.Set(checkPop.at(elapsed, 0, 0.55, 1))
			return true
		})
		holder.Draw(func(pt *ui.Painter, r ui.Rect) {
			if burst >= 1 {
				return
			}
			rad := checkSize / 2 * (1 + 0.9*burst)
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			pt.Border(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, p.Prayed.Alpha(1-burst), 1.5*(1-burst), rad)
		})
	}
	var box ui.Element
	holder.Children(func() {
		box = ui.Box().Style(style.Width(checkSize), style.Height(checkSize), style.Radius(checkSize/2), style.BorderWidth(2), style.BorderColor(ring), style.Background(fill), style.Scale(pop)).Label(label).Disabled(!enabled)
		if enabled {
			box.Style(style.Cursor(style.CursorPointer))
			if !done {
				box.Style(style.Hover(style.Background(ring.Alpha(0.15))))
			}
		} else {
			box.Style(style.Opacity(0.45))
		}
		if done {
			onPrayed := p.OnPrayed
			box.Draw(func(pt *ui.Painter, r ui.Rect) {
				strokeCheck(pt, r.X+r.W*0.15, r.Y+r.H*0.15, r.W*0.7, 2.2, 1, onPrayed)
			})
		}
	})
	return box
}

// drawRail draws the schedule rail: a line through every row, coloured with
// the sky of each period up to now and faint after it, a node per time, and
// a marker at now.
func drawRail(pt *ui.Painter, r ui.Rect, day prayer.Day, rail float32, p Palette) {
	n := len(day.Times)
	if n == 0 {
		return
	}
	x := r.X + listPadX + railInset
	y := func(pos float32) float32 { return r.Y + listPadY + (pos+0.5)*rowHeight }
	nowY := y(rail)
	last := float32(n - 1)

	pt.Line(x, nowY, x, y(last), 2, p.Divider())
	for i := 0; i < n-1; i++ {
		if rail <= float32(i) {
			break
		}
		top, bottom := y(float32(i)), y(float32(i+1))
		end := min(bottom, nowY)
		from := skyColors[day.Times[i].Name]
		to := from.Mix(skyColors[day.Times[i+1].Name], (end-top)/(bottom-top))
		pt.FillGradient(ui.Rect{X: x - 1.5, Y: top, W: 3, H: end - top},
			ui.LinearGradient{From: from, To: to, Angle: 180}, 1.5)
	}
	for i, t := range day.Times {
		cy := y(float32(i))
		radius := float32(5)
		if !t.IsPrayer() {
			radius = 3.5
		}
		color := skyColors[t.Name]
		dot := ui.Rect{X: x - radius, Y: cy - radius, W: radius * 2, H: radius * 2}
		if float32(i) <= rail {
			pt.Fill(dot, color, radius)
		} else {
			pt.Fill(dot, p.Surface, radius)
			pt.Border(ui.Rect{X: dot.X + 1, Y: dot.Y + 1, W: dot.W - 2, H: dot.H - 2}, color, 2, radius-1)
		}
	}
	if rail != float32(int(rail)) {
		const half = 5
		pt.Line(x-half-1, nowY, x+half+1, nowY, 4, p.Surface)
		pt.Line(x-half, nowY, x+half, nowY, 2, p.OnSurface)
	}
}
