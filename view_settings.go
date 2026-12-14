package main

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/uzuki-P/pray-time-mygo/internal/cities"
	"github.com/uzuki-P/pray-time-mygo/internal/prayer"
	"github.com/uzuki-P/pray-time-mygo/internal/store"
)

var themeModes = []store.ThemeMode{store.ThemeSystem, store.ThemeLight, store.ThemeDark}

func anchorLabels() []string {
	out := make([]string, len(store.Anchors))
	for i, a := range store.Anchors {
		out[i] = a.Label()
	}
	return out
}

func anchorFromLabel(label string) store.Anchor {
	for _, a := range store.Anchors {
		if a.Label() == label {
			return a
		}
	}
	return store.TopRight
}

func coordinates(r prayer.Region) string {
	f := func(v float64, pos, neg rune) string {
		h := pos
		if v < 0 {
			h = neg
		}
		return fmt.Sprintf("%.2f°%c", math.Abs(v), h)
	}
	return f(r.Latitude, 'N', 'S') + " " + f(r.Longitude, 'E', 'W') + " · " + r.TimezoneID
}

func (a *app) settingsView() {
	ui.Shortcut(0, ui.KeyEscape, func() { a.settingsWin.Hide() })
	a.themed(a.settingsBody)
}

func (a *app) settingsBody(p Palette) {
	ui.Dynamic(func() {
		a.settingsChanged.Get()
		a.settingsPanel(p)
	})
}

func (a *app) settingsPanel(p Palette) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.Surface), style.Padding(12, 12, 16, 18)).Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Padding(0, 0, 0, 0)).DragWindow().Children(func() {
			display("Settings", 22, 700).Style(style.TextColor(p.OnSurface), style.Grow(1))
			closeButton(p, "Close settings").OnClick(func() { a.settingsWin.Hide() })
		})
		ui.Box().Style(style.Height(8))
		segmented(p, "Settings section", a.tab, func(i int) { a.tab = i; notify(a.settingsChanged) }, "Region", "Reminders", "General").Style(style.Margin(0, 6, 0, 0))
		ui.Box().Style(style.Height(16))
		ui.Column().Style(style.Grow(1), style.Margin(0, 6, 0, 0)).Children(func() {
			switch a.tab {
			case 1:
				a.remindersTab(p)
			case 2:
				a.generalTab(p)
			default:
				a.regionTab(p)
			}
		})
	})
}

func (a *app) regionTab(p Palette) {
	selected := a.sched.Region()
	ui.Column().Style(style.Radius(12), style.Background(p.Raised), style.Padding(10, 14), style.Gap(1)).Children(func() {
		body("Prayer times are calculated for", 11, 400).Style(style.TextColor(p.Muted()))
		body(selected.Name, 16, 600).Style(style.TextColor(p.OnSurface))
		body(selected.Subtitle(), 12, 400).Style(style.TextColor(p.Muted()))
		figures(coordinates(selected), 11, 400).Style(style.TextColor(p.Faint()))
	})
	ui.Box().Style(style.Height(12))
	query := ui.NewSignal(a.query)
	ui.SearchField(query).Placeholder("Search for a city or district").Label("Search regions").OnChange(func() {
		a.query = query.Peek()
		a.search(a.query)
	})
	ui.Box().Style(style.Height(6))
	ui.ScrollView().Key("regions").Style(style.Grow(1)).Children(func() {
		ui.Dynamic(func() {
			a.resultsChanged.Get()
			q := strings.TrimSpace(query.Get())
			if q == "" {
				if len(a.recents) > 0 {
					groupLabel(p, "Recent")
					a.regionRows("recent", p, a.recents, selected)
				}
				groupLabel(p, "Suggested")
				a.regionRows("suggested", p, prayer.BuiltInRegions, selected)
				return
			}
			local := a.localMatches(q)
			done := a.resultsFor == q
			merged := local
			if done {
				for _, r := range a.results {
					if !containsPlace(local, r) {
						merged = append(merged, r)
					}
				}
			}
			if done && len(merged) == 0 {
				msg := fmt.Sprintf("Nothing matches \"%s\". Try a city, district, or kelurahan name.", q)
				if a.searchErr != "" {
					msg = "The world list is unavailable: " + a.searchErr
				}
				body(msg, 12, 400).Style(style.TextColor(p.Muted()), style.Padding(12, 10))
				return
			}
			a.regionRows("results", p, merged, selected)
			if !done {
				groupLabel(p, "Searching the world list…")
			}
		})
	})
}

func containsPlace(list []prayer.Region, r prayer.Region) bool {
	for _, x := range list {
		if x.SamePlace(r) {
			return true
		}
	}
	return false
}

// localMatches is the built-in list and the recents matching q, as the
// Kotlin app showed them before the world list answers.
func (a *app) localMatches(q string) []prayer.Region {
	lq := strings.ToLower(q)
	var out []prayer.Region
	for _, r := range prayer.BuiltInRegions {
		if strings.Contains(strings.ToLower(r.DisplayName()), lq) {
			out = append(out, r)
		}
	}
	for _, r := range a.recents {
		if strings.Contains(strings.ToLower(r.DisplayName()), lq) && !containsPlace(prayer.BuiltInRegions, r) {
			out = append(out, r)
		}
	}
	return out
}

// search looks q up in the world list 250 ms after the last keystroke, off
// the main thread; only the latest search's results are kept.
func (a *app) search(q string) {
	gen := a.searchGen.Add(1)
	q = strings.TrimSpace(q)
	if q == "" {
		a.results, a.resultsFor, a.searchErr = nil, "", ""
		return
	}
	go func() {
		time.Sleep(250 * time.Millisecond)
		if a.searchGen.Load() != gen {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		results, err := a.catalog.Search(ctx, q, cities.DefaultLimit)
		apply := func() {
			if a.searchGen.Load() != gen {
				return
			}
			a.results, a.resultsFor, a.searchErr = results, q, ""
			if err != nil {
				a.searchErr = err.Error()
			}
			notify(a.resultsChanged)
		}
		mygo.RunOnMain(apply)
	}()
}

func groupLabel(p Palette, s string) {
	body(strings.ToUpper(s), 10, 700).Style(style.TextColor(p.Faint()), style.LetterSpacing(0.8), style.Padding(12, 10, 4, 10))
}

func (a *app) regionRows(group string, p Palette, list []prayer.Region, selected prayer.Region) {
	for i, r := range list {
		isSelected := r.SamePlace(selected)
		row := ui.Row().Key(group+":"+strconv.Itoa(i)).Style(style.Padding(7, 10), style.Radius(10), style.Gap(10), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(r.DisplayName())
		if isSelected {
			row.Style(style.Background(p.Accent.Alpha(0.14)))
		} else {
			row.Style(style.Hover(style.Background(p.OnSurface.Alpha(0.05))))
		}
		row.Children(func() {
			ui.Column().Style(style.Grow(1), style.Shrink(1)).Children(func() {
				color := p.OnSurface
				if isSelected {
					color = p.Accent
				}
				body(r.Name, 13, 600).Style(style.TextColor(color), style.SingleLine(true))
				body(r.Subtitle(), 11, 400).Style(style.TextColor(p.Muted()), style.SingleLine(true))
			})
			if isSelected {
				body("✓", 14, 700).Style(style.TextColor(p.Accent))
			}
		})
		row.OnClick(func() {
			a.selectRegion(r)
		})
	}
}

// settingRow is a title and description with a control at the end.
func settingRow(p Palette, title, description string, enabled bool, control func()) {
	ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.Gap(2)).Children(func() {
			color := p.OnSurface
			if !enabled {
				color = p.Faint()
			}
			body(title, 13, 600).Style(style.TextColor(color))
			if description != "" {
				body(description, 11, 400).Style(style.TextColor(p.Muted()))
			}
		})
		control()
	})
}

func (a *app) remindersTab(p Palette) {
	ui.ScrollView().Key("reminders").Style(style.Grow(1), style.Gap(18)).Children(func() {
		desc := "Dismissing hides the reminder until the next prayer is due."
		if a.snoozeOn {
			desc = "Snoozing hides the reminder, and it returns while the prayer is still not marked as prayed."
		}
		settingRow(p, "Snooze due reminders", desc, true, func() {
			on := ui.NewSignal(a.snoozeOn)
			ui.Switch(on, "").Label("Snooze due reminders").Style(style.Cursor(style.CursorPointer)).OnChange(func() {
				a.snoozeOn = on.Peek()
				a.state.SaveSnoozeEnabled(a.snoozeOn)
				notify(a.settingsChanged)
				notify(a.reminderChanged)
			})
		})
		settingRow(p, "Snooze for", "", a.snoozeOn, func() { a.minutesStepper(p, a.snoozeOn) })
		settingRow(p, "Reminder position", "Where due reminders appear.", true, func() {
			pos := ui.NewSignal(a.reminderPos)
			ui.Select(pos, anchorLabels()).Label("Reminder position").Style(style.Width(150), style.Cursor(style.CursorPointer)).OnChange(func() {
				a.reminderPos = pos.Peek()
				a.state.SaveReminderAnchor(anchorFromLabel(pos.Peek()))
			})
		})
		ui.Button("Show a test reminder").Style(style.Cursor(style.CursorPointer)).OnClick(func() {
			a.showTestReminder()
		})
	})
}

func (a *app) generalTab(p Palette) {
	ui.ScrollView().Key("general").Style(style.Grow(1), style.Gap(18)).Children(func() {
		settingRow(p, "Theme", "", true, func() {
			segmented(p, "Theme", a.themeIndex, func(i int) {
				a.themeIndex = i
				a.state.SaveThemeMode(themeModes[i])
				a.themeMode.Set(themeModes[i])
			}, "System", "Light", "Dark")
		})
		settingRow(p, "Start on login", "Opens Pray Time in the tray when you sign in.", true, func() {
			on := ui.NewSignal(a.autostart)
			ui.Switch(on, "").Label("Start on login").Style(style.Cursor(style.CursorPointer)).OnChange(func() {
				a.autostart = on.Peek()
				a.autostartErr = ""
				if err := mygo.App.SetOpenAtLogin(a.autostart); err != nil {
					a.autostartErr = err.Error()
				}
				a.autostart = mygo.App.OpenAtLogin()
				notify(a.settingsChanged)
			})
		})
		if a.autostartErr != "" {
			body(a.autostartErr, 11, 400).Style(style.TextColor(p.Due))
		}
		settingRow(p, "Popup position", "Where the prayer times popup opens.", true, func() {
			pos := ui.NewSignal(a.popupPos)
			ui.Select(pos, anchorLabels()).Label("Popup position").Style(style.Width(150), style.Cursor(style.CursorPointer)).OnChange(func() {
				a.popupPos = pos.Peek()
				a.state.SaveMainAnchor(anchorFromLabel(pos.Peek()))
			})
		})
		ui.Spacer()
		figures("Pray Time "+appVersion(), 11, 400).Style(style.TextColor(p.Faint()))
	})
}

// appVersion is the version the build stamped (scripts/version), or "dev"
// when the app runs from source.
func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return "dev"
}

// closeButton is a round ✕ drawn with lines, so it sits centered in its
// circle whatever fonts the system has.
func closeButton(p Palette, label string) ui.Element {
	b := ui.Box().Style(style.Width(28), style.Height(28), style.Radius(14), style.Cursor(style.CursorPointer)).Role(ui.RoleButton).Focusable().Label(label)
	color := p.Muted()
	b.Style(style.Hover(style.Background(p.OnSurface.Alpha(0.08))))
	b.OnHover(func(in bool) {
		color = p.Muted()
		if in {
			color = p.OnSurface
		}
		b.Repaint()
	})
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy, h := r.X+r.W/2, r.Y+r.H/2, float32(4.5)
		pt.StrokePolyline([][2]float32{{cx - h, cy - h}, {cx + h, cy + h}}, 1.6, color)
		pt.StrokePolyline([][2]float32{{cx + h, cy - h}, {cx - h, cy + h}}, 1.6, color)
	})
	return b
}

// segmented is the Kotlin app's segmented control, built on
// ui.SegmentedBase so that each segment shows the pointer: the stock
// control's segments set the arrow, over any cursor given to the whole.
func segmented(p Palette, label string, selected int, change func(int), labels ...string) ui.Element {
	index := ui.NewSignal(selected)
	seg := ui.SegmentedBase(index)
	ui.Watch(index.Get, func(i, prev int) {
		if i != selected {
			change(i)
		}
	})
	seg.Group.Label(label).Style(style.Padding(3), style.Radius(10), style.Background(p.Raised), style.Gap(2)).Children(func() {
		for i, l := range labels {
			s := seg.Segment().Style(style.Padding(5, 12), style.Radius(8), style.Cursor(style.CursorPointer)).Label(l)
			chosen := i == selected
			weight, color := 500, p.Muted()
			if chosen {
				s.Style(style.Background(p.Surface))
				weight, color = 600, p.OnSurface
			} else {
				s.Style(style.Hover(style.Background(p.OnSurface.Alpha(0.05))))
			}
			s.Children(func() {
				body(l, 12, weight).Style(style.TextColor(color))
			})
		}
	})
	return seg.Group
}

func (a *app) minutesStepper(p Palette, enabled bool) {
	adjust := func(delta int) {
		a.state.SaveSnoozeMinutes(int(a.snoozeMinutes) + delta)
		a.snoozeMinutes = float64(a.state.SnoozeMinutes())
		notify(a.settingsChanged)
		notify(a.reminderChanged)
	}
	ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
		stepButton(p, "Fewer snooze minutes", false, enabled && a.snoozeMinutes > store.MinReminderMinutes).OnClick(func() { adjust(-1) })
		color := p.OnSurface
		if !enabled {
			color = p.Faint()
		}
		figures(fmt.Sprintf("%d min", int(a.snoozeMinutes)), 13, 600).Style(style.TextColor(color), style.MinWidth(50), style.TextAlign(style.Center))
		stepButton(p, "More snooze minutes", true, enabled && a.snoozeMinutes < store.MaxReminderMinutes).OnClick(func() { adjust(1) })
	})
}

func stepButton(p Palette, label string, plus, enabled bool) ui.Element {
	b := ui.Box().Style(style.Width(26), style.Height(26), style.Radius(13), style.Background(p.Raised)).Role(ui.RoleButton).Focusable().
		Label(label).Disabled(!enabled)
	if enabled {
		b.Style(style.Cursor(style.CursorPointer), style.Hover(style.Background(p.Raised.Mix(p.OnSurface, 0.1))))
	} else {
		b.Style(ui.LiveOpacity(0.4))
	}
	color := p.OnSurface
	b.Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy, h := r.X+r.W/2, r.Y+r.H/2, float32(5)
		pt.Line(cx-h, cy, cx+h, cy, 1.6, color)
		if plus {
			pt.Line(cx, cy-h, cx, cy+h, 1.6, color)
		}
	})
	return b
}
