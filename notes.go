package main

import (
	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/m3"
	"github.com/elianiva/meiro/player"
)

// rootStep is how far a drag moves, in DIPs, before the root note changes.
const rootStep float32 = 18

// noteReadout sits under the meters: a root the listener drags through the
// note names, the bass, middle and high notes measured from it, and a
// one-octave keyboard that marks the three.
func (a *app) noteReadout(c *ui.Context, level player.Level) {
	root := a.settings.RootNote
	if root < 0 || root > 11 {
		root = 0
	}
	ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
		a.rootNote(c, root)
		ui.Row(c).Grow(1).Gap(4).AlignItems(ui.Stretch).Children(func() {
			a.toneColumn(c, "Bass", level.Tones.Bass, root, level.Tones)
			a.toneColumn(c, "Mid", level.Tones.Mid, root, level.Tones)
			a.toneColumn(c, "High", level.Tones.High, root, level.Tones)
		})
	})
	a.pitchKeys(c, root, level.Tones)
}

func (a *app) rootNote(c *ui.Context, root int) {
	sc := m3.Of(c).Scheme
	ui.Column(c).Width(80).Shrink(0).Gap(2).AlignItems(ui.Center).Children(func() {
		centeredLine(c, m3.LabelSmall, "Root", sc.OnSurfaceVariant)
		box := ui.Column(c.Key("root-note")).Width(64).Height(36).Radius(8).
			Background(sc.SurfaceContainerHighest).Border(1, sc.Outline).
			AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorResizeRow).Label("Root note")
		_, dy, held := box.Dragged()
		if held {
			a.rootDrag += dy
			for a.rootDrag <= -rootStep {
				a.rootDrag += rootStep
				a.stepRoot(1)
			}
			for a.rootDrag >= rootStep {
				a.rootDrag -= rootStep
				a.stepRoot(-1)
			}
		} else {
			a.rootDrag = 0
		}
		box.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputScroll {
				return false
			}
			if ev.DY < 0 || (ev.DY == 0 && ev.DX < 0) {
				a.stepRoot(1)
			} else if ev.DY > 0 || ev.DX > 0 {
				a.stepRoot(-1)
			}
			return true
		})
		box.Children(func() {
			m3.Text(c, m3.LabelLarge, player.NoteName(root)).TextAlign(ui.Center).
				FontFeatures("tnum").PassThrough()
		})
		centeredLine(c, m3.LabelSmall, a.keys.label(), sc.OnSurfaceVariant)
	})
}

func (a *app) stepRoot(delta int) {
	n := a.settings.RootNote + delta
	n = (n%12 + 12) % 12
	if n == a.settings.RootNote {
		return
	}
	a.settings.RootNote = n
	a.rootHeld = a.current.VideoID
	a.saveSettings()
}

func (a *app) toneColumn(c *ui.Context, title string, p player.Pitch, root int, tones player.Tones) {
	sc := m3.Of(c).Scheme
	letter, span, name, hz, cents := "—", "—", "—", "—", "—"
	if p.OK {
		letter = player.NoteName(p.Note)
		floor := player.SameClassFloor(tones, p.Note)
		span, name = player.IntervalText(p.Note, root, floor > 0 && p.Freq > floor*1.5)
		hz = player.FormatHz(p.Freq)
		cents = player.FormatCents(p.Cents)
	}
	ui.Column(c).Grow(1).MinWidth(72).Gap(0).Children(func() {
		centeredLine(c, m3.LabelSmall, title, sc.OnSurfaceVariant)
		centeredLine(c, m3.LabelLarge, letter, sc.OnSurface)
		centeredLine(c, m3.LabelLarge, span, sc.OnSurface)
		centeredLine(c, m3.BodyMedium, name, sc.OnSurface)
		centeredLine(c, m3.BodySmall, hz, sc.OnSurfaceVariant)
		centeredLine(c, m3.BodySmall, cents, sc.OnSurfaceVariant)
	})
}

func centeredLine(c *ui.Context, role m3.Role, text string, color ui.Color) {
	m3.Text(c, role, text).FillWidth().TextAlign(ui.Center).FontFeatures("tnum").
		NoWrap().TextColor(color).Shrink(0)
}

func (a *app) pitchKeys(c *ui.Context, root int, tones player.Tones) {
	sc := m3.Of(c).Scheme
	low, mid, high := a.meterPalette()
	ui.Box(c).Height(56).FillWidth().Radius(m3.ExtraSmall).Clip().
		Background(sc.SurfaceContainerHighest).Border(1, sc.OutlineVariant).Label("Pitch classes").
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.AnimationFrameRate(float32(a.meterFrameRate()))
			paintPitchKeys(p, r, root, tones, low, mid, high, sc.Surface, sc.OnSurface, sc.OutlineVariant, sc.Primary)
		})
}

func paintPitchKeys(p *ui.Painter, r ui.Rect, root int, tones player.Tones, low, mid, high, white, black, edge, outline ui.Color) {
	const gap float32 = 2
	bed := ui.Rect{X: r.X + 4, Y: r.Y, W: r.W - 8, H: r.H}
	w := (bed.W - gap*11) / 12
	if w < 2 {
		return
	}
	keysY := bed.Y + 14
	paintSpan(p, bed, w, gap, root, tones.High, 0, high)
	paintSpan(p, bed, w, gap, root, tones.Mid, 1, mid)
	paintSpan(p, bed, w, gap, root, tones.Bass, 2, low)
	for i := range 12 {
		x := bed.X + float32(i)*(w+gap)
		key := ui.Rect{X: x, Y: keysY, W: w, H: bed.Y + bed.H - keysY - 4}
		if blackKey(i) {
			key.H *= 0.62
			p.Fill(key, black, 2)
		} else {
			p.Fill(key, white, 2)
			p.Stroke(key, edge, 2, 1)
		}
		if i == root {
			p.Stroke(key, outline, 2, 1.5)
		}
		caps := 0
		for _, mark := range []struct {
			note int
			ok   bool
			col  ui.Color
		}{
			{tones.High.Note, tones.High.OK, high},
			{tones.Mid.Note, tones.Mid.OK, mid},
			{tones.Bass.Note, tones.Bass.OK, low},
		} {
			if mark.ok && mark.note == i {
				p.Fill(ui.Rect{X: x + 1, Y: key.Y + 2 + float32(caps)*4, W: w - 2, H: 3}, mark.col, 1)
				caps++
			}
		}
	}
}

func paintSpan(p *ui.Painter, r ui.Rect, w, gap float32, root int, tone player.Pitch, lane int, color ui.Color) {
	if !tone.OK {
		return
	}
	y := r.Y + 1 + float32(lane)*3
	up := (tone.Note - root) % 12
	if up < 0 {
		up += 12
	}
	if up == 0 {
		x := r.X + float32(tone.Note)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: y, W: w, H: 2}, color, 1)
		return
	}
	var a, b int
	if up <= 6 {
		a, b = root, root+up
	} else {
		a, b = root-(12-up), root
	}
	paintKeyRange(p, r, w, gap, a, b, y, color)
}

func paintKeyRange(p *ui.Painter, r ui.Rect, w, gap float32, a, b int, y float32, color ui.Color) {
	switch {
	case a < 0:
		paintKeyRange(p, r, w, gap, a+12, 11, y, color)
		paintKeyRange(p, r, w, gap, 0, b, y, color)
	case b > 11:
		paintKeyRange(p, r, w, gap, a, 11, y, color)
		paintKeyRange(p, r, w, gap, 0, b-12, y, color)
	case b >= a:
		x0 := r.X + float32(a)*(w+gap)
		x1 := r.X + float32(b)*(w+gap) + w
		p.Fill(ui.Rect{X: x0, Y: y, W: x1 - x0, H: 2}, color, 1)
	}
}

func blackKey(n int) bool {
	switch n {
	case 1, 3, 6, 8, 10:
		return true
	default:
		return false
	}
}
