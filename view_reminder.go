package main

import (
	"math"
	"strconv"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/uzuki-P/pray-time-mygo/internal/prayer"
)

const (
	cardWidth  = 304
	cardInset  = 12 // room around the card for its shadow
	cardRadius = 18
)

var (
	pressSpring = spring{0.4, stiffnessMedium}
	bumpSpring  = spring{0.45, stiffnessMediumLow}
	droopSpring = spring{0.3, stiffnessLow}
	droopMillis = droopSpring.settle(1)
)

// cardMotion is where the reminder card's animations are at a moment.
type cardMotion struct {
	prayedPress, snoozePress float32
	// Mark as prayed: a teal flood from the button, a confetti burst, a
	// drawn check, a small bump, and the card lifting away.
	flood, confetti, check, bump, lift float32
	// Snooze: a shake of the head, then the card drops on one corner,
	// greys out, and sinks.
	shake, droop, grey, sink float32
	snoozed                  bool
	snoozedFade              float32
	end                      float64 // when the sequence is over
}

func restingCard() cardMotion {
	return cardMotion{prayedPress: 1, snoozePress: 1, bump: 1}
}

// cardMotionAt plays the Kotlin app's sequences: t is milliseconds since
// the button was pressed.
func cardMotionAt(o outcome, t float64) cardMotion {
	m := restingCard()
	switch o {
	case outcomePrayed:
		if t < 80 {
			m.prayedPress = tween(t, 0, 80, 1, 0.92, fastOutSlowIn)
		} else {
			m.prayedPress = pressSpring.at(t, 80, 0.92, 1)
		}
		m.flood = tween(t, 80, 360, 0, 1, fastOutSlowIn)
		m.confetti = tween(t, 200, 900, 0, 1, linearOutSlowIn)
		switch {
		case t < 530:
			m.bump = tween(t, 440, 90, 1, 1.04, fastOutSlowIn)
		default:
			m.bump = bumpSpring.at(t, 530, 1.04, 1)
		}
		m.check = tween(t, 440, 320, 0, 1, fastOutSlowIn)
		m.lift = tween(t, 1320, 260, 0, 1, fastOutLinearIn)
		m.end = 1580
	case outcomeSnoozed:
		if t < 80 {
			m.snoozePress = tween(t, 0, 80, 1, 0.95, fastOutSlowIn)
		} else {
			m.snoozePress = tween(t, 80, 160, 0.95, 1, fastOutSlowIn)
		}
		m.shake = keyframes(t, 80, []keyframe{{0, 0}, {60, -5}, {130, 5}, {200, -3}, {270, 3}, {360, 0}})
		m.snoozed = t >= 440
		m.snoozedFade = tween(t, 440, 220, 0, 1, fastOutSlowIn)
		m.grey = tween(t, 440, 420, 0, 1, fastOutSlowIn)
		m.droop = droopSpring.at(t, 440, 0, 1)
		sinkAt := 440 + droopMillis + 250
		m.sink = tween(t, sinkAt, 420, 0, 1, fastOutLinearIn)
		m.end = sinkAt + 420
	}
	return m
}

func (a *app) reminderView() {
	ui.Shortcut(0, ui.KeyEscape, func() {
		a.dismissReminder()
	})
	a.themed(a.reminderBody)
}

func (a *app) reminderBody(p Palette) {
	// The window is transparent: the card floats in it with room to move.
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	ui.Dynamic(func() {
		a.reminderChanged.Get()
		t := a.reminderPrayer()
		if t.Name == "" {
			return
		}
		if a.anim == outcomeNone {
			a.reminderCard(p, t, restingCard())
			return
		}
		if a.animStart.IsZero() {
			a.animStart = c.Now()
		}
		motion := ui.NewSignal(cardMotionAt(a.anim, 0))
		ui.OnFrame(func(f ui.Frame) bool {
			if a.anim == outcomeNone {
				return false
			}
			elapsed := float64(f.Now.Sub(a.animStart).Microseconds()) / 1000
			m := cardMotionAt(a.anim, elapsed)
			if elapsed >= m.end {
				a.finishAnimation()
				return false
			}
			motion.Set(m)
			return true
		})
		ui.Dynamic(func() { a.reminderCard(p, t, motion.Get()) })
	})
}

func (a *app) reminderCard(p Palette, t prayer.Time, m cardMotion) {
	snooze := "Dismiss"
	if a.state.SnoozeEnabled() {
		snooze = "Snooze " + strconv.Itoa(a.state.SnoozeMinutes()) + " min"
	}
	sky := skyColors[t.Name]

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(cardInset), s.Align(s.Start)).Children(func() {
		wrap := ui.Column().Style(s.Width(cardWidth))
		scale := m.bump * (1 - 0.08*m.lift)
		wrap.Style(s.Scale(scale), s.Rotate(3.5*m.droop+2*m.sink), s.Translate(m.shake, -6*m.lift+22*m.sink))
		if m.droop > 0 {
			// A sign losing one nail: it swings from its top-left corner.
			wrap.Style(s.Origin(0.04, 0))
		}
		wrap.Style(ui.LiveOpacity(1 - max(m.lift, m.sink)))
		wrap.Children(func() {
			card := ui.Row().Style(s.Radius(cardRadius), s.Background(p.Surface), s.Overflow(s.Clip), s.Align(s.Stretch), s.Shadow(s.BoxShadow{X: 0, Y: 3, Blur: 14, Spread: 0, Color: s.RGBA(0, 0, 0, 0.32)}))
			card.Draw(func(_ *ui.Painter, r ui.Rect) { a.cardLaidOut(r) })
			card.Children(func() {
				ui.Box().Style(s.Width(4), s.Background(greyed(sky, m.grey)))
				ui.Column().Style(s.Grow(1), s.Padding(12, 14, 14, 14)).Children(func() {
					ui.Row().Style(s.Align(s.Center)).Children(func() {
						display(t.Name, 24, 700).Style(s.TextColor(p.OnSurface), s.Grow(1))
						display(prayer.ArabicNames[t.Name], 17, 500).Style(s.TextColor(p.Muted()))
					})
					if m.snoozed {
						figures(a.snoozedLabel(), 12, 400).Style(s.TextColor(p.Muted()), s.Opacity(m.snoozedFade))
					} else {
						ui.Text(func() string { return prayer.DueDetail(t, a.clock.Get()) }).Style(s.FontSize(12), s.FontWeight(400), s.FontFeatures(tabularNums)).Style(s.TextColor(p.Muted()))
					}
					ui.Box().Style(s.Height(12))
					ui.Row().Style(s.Gap(8)).Children(func() {
						prayed := pill("Mark as prayed", greyed(p.Prayed, m.grey), p.OnPrayed, true, m.prayedPress)
						prayed.OnClick(func() {
							b, cb := prayed.Bounds(), card.Bounds()
							a.burst = [2]float32{b.X + b.W/2 - cb.X, b.Y + b.H/2 - cb.Y}
							a.prayedFromReminder()
						})
						pill(snooze, p.Raised, p.OnSurface, false, m.snoozePress).OnClick(func() {
							a.dismissReminder()
						})
					})
				})
				if m.grey > 0 {
					ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Surface.Alpha(0.25*m.grey)))
				}
				if m.flood > 0 {
					burst, flood := a.burst, m.flood
					ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill)).Draw(func(pt *ui.Painter, r ui.Rect) {
						rad := float32(math.Hypot(float64(r.W), float64(r.H))) * flood
						x, y := r.X+burst[0], r.Y+burst[1]
						pt.Fill(ui.Rect{X: x - rad, Y: y - rad, W: rad * 2, H: rad * 2}, p.Prayed, rad)
					})
					progress := m.check
					ui.Column().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(2), s.Opacity(max(progress, 0.001))).Children(func() {
						ui.Box().Style(s.Width(40), s.Height(40)).Draw(func(pt *ui.Painter, r ui.Rect) {
							strokeCheck(pt, r.X, r.Y, 40, 3.5, progress, p.OnPrayed)
						})
						display(t.Name+" marked as prayed", 16, 700).Style(s.TextColor(p.OnPrayed))
					})
				}
			})
			if m.confetti > 0 && m.confetti < 1 {
				colors := []s.Color{p.Accent, s.RGB(255, 255, 255), sky, p.Due}
				burst, progress := a.burst, m.confetti
				ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill)).Draw(func(pt *ui.Painter, r ui.Rect) {
					drawConfetti(pt, progress, r.X+burst[0], r.Y+burst[1], colors)
				})
			}
		})
	})
}

// cardLaidOut has the reminder's window take the mouse on the card only:
// the window is larger, for the card's shadow and motion, and clicks there
// go to what is behind it. The card's height depends on its text, so the
// region is the box the card was laid out in.
func (a *app) cardLaidOut(r ui.Rect) {
	x, y := int(math.Floor(float64(r.X))), int(math.Floor(float64(r.Y)))
	region := mygo.Rectangle{
		X: x, Y: y,
		Width:  int(math.Ceil(float64(r.X+r.W))) - x,
		Height: int(math.Ceil(float64(r.Y+r.H))) - y,
	}
	if region == a.cardRegion {
		return
	}
	a.cardRegion = region
	if w := a.reminderWin; w != nil {
		w.SetInputRegion([]mygo.Rectangle{region})
	}
}

// pill is the reminder's rounded button, pressed in by scale.
func pill(label string, bg, fg s.Color, check bool, scale float32) ui.Element {
	b := ui.Row().Style(s.Padding(7, 12), s.Radius(10), s.Background(bg), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer)).Role(ui.RoleButton).Focusable().Label(label)
	if scale != 1 {
		b.Style(s.Scale(scale))
	}
	b.Children(func() {
		if check {
			ui.Box().Style(s.Width(14), s.Height(14)).Draw(func(pt *ui.Painter, r ui.Rect) {
				strokeCheck(pt, r.X, r.Y, 14, 2, 1, fg)
			})
		}
		body(label, 12, 600).Style(s.TextColor(fg))
	})
	return b
}

const confettiPieces = 22

// drawConfetti bursts the pieces out from x, y as t goes 0 to 1: each flies
// its own way, slows down, falls a little, shrinks, and fades at the end.
func drawConfetti(pt *ui.Painter, t, x, y float32, colors []s.Color) {
	travel := 1 - (1-t)*(1-t)
	alpha := float32(1)
	if t >= 0.6 {
		alpha = (1 - t) / 0.4
	}
	for i := 0; i < confettiPieces; i++ {
		// A fixed, uneven spread, so every burst looks the same but loose.
		angle := (float64(i)*360/confettiPieces + float64(i*37%23) - 11) * math.Pi / 180
		distance := float64(52+i*53%48) * float64(travel)
		fall := 22 * t * t
		cx := x + float32(math.Cos(angle)*distance)
		cy := y + float32(math.Sin(angle)*distance) + fall
		radius := float32(3)
		if i%3 == 0 {
			radius = 4.5
		}
		radius *= 1 - 0.4*t
		pt.Fill(ui.Rect{X: cx - radius, Y: cy - radius, W: radius * 2, H: radius * 2},
			colors[i%len(colors)].Alpha(alpha), radius)
	}
}
