package main

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/player"
)

// deckEQ is the parametric curve. A drag moves a point's frequency and gain.
// Ctrl-drag changes its Q. A click on empty space adds a point, and a right
// click removes one.
func (a *app) deckEQ(c *ui.Context) {
	ui.Row(c).Height(a.deckPx(14)).AlignItems(ui.Center).Gap(a.deckPx(6)).Children(func() {
		ui.Text(c, "EQ").FontSize(a.deckPx(11)).TextColor(deckDim).Grow(1)
		if a.deckTinySwitch(c, &a.deck.eqAfter, "EQ after bass") {
			a.settings.ParametricAfter = a.deck.eqAfter
			a.publishParametric(true)
		}
	})
	box := ui.Box(c.Key("deck-eq")).Height(a.deckPx(72)).FillWidth().Radius(3).Background(deckInset).
		Label("Deck EQ").Clip()
	a.deckEQInput(c, box)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		paintDeckEQ(p, r, a.deck.eq, a.deck.eqIndex)
	})
}

func (a *app) deckEQInput(c *ui.Context, box ui.Element) {
	dx, dy, held := box.Dragged()
	px, py, _ := box.PointerPosition()
	w, h := box.Bounds().W, box.Bounds().H
	if w < 1 || h < 1 {
		w, h = a.deckClusterWidth()-a.deckPx(16), a.deckPx(72)
	}
	if box.RightClicked() {
		if i := eqNearest(a.deck.eq, px, py, w, h); i >= 0 && len(a.deck.eq) > 1 {
			a.deck.eq = append(a.deck.eq[:i], a.deck.eq[i+1:]...)
			a.deck.eqIndex = -1
			a.publishParametric(true)
		}
		return
	}
	if held {
		if a.deck.eqIndex < 0 {
			a.deck.eqIndex = eqNearest(a.deck.eq, px, py, w, h)
			a.deck.eqMoved = false
			a.deck.eqQ = c.Modifiers()&ui.Ctrl != 0
			a.deck.eqAnchorY = py
			if a.deck.eqIndex >= 0 {
				a.deck.eqOriginQ = a.deck.eq[a.deck.eqIndex].Q
			}
		}
		if a.deck.eqIndex >= 0 && (dx != 0 || dy != 0) {
			a.deck.eqMoved = true
			band := &a.deck.eq[a.deck.eqIndex]
			if a.deck.eqQ {
				factor := settings.ClampSpeedFine(a.settings.SpeedFine)
				band.Q = deckEQQ(a.deck.eqOriginQ, float64(a.deck.eqAnchorY-py), factor)
			} else {
				band.Freq, band.Gain = eqAt(px, py, w, h)
			}
			a.publishParametric(false)
		}
		return
	}
	if a.deck.eqMoved {
		a.publishParametric(true)
	} else if box.Clicked() && eqNearest(a.deck.eq, px, py, w, h) < 0 && len(a.deck.eq) < player.ParamBands {
		freq, gain := eqAt(px, py, w, h)
		a.deck.eq = append(a.deck.eq, settings.EQBand{Freq: freq, Gain: gain, Q: 1})
		a.publishParametric(true)
	}
	a.deck.eqIndex = -1
	a.deck.eqMoved = false
}

func (a *app) publishParametric(save bool) {
	a.settings.Parametric = append([]settings.EQBand(nil), a.deck.eq...)
	a.settings.ParametricAfter = a.deck.eqAfter
	a.applyParametric()
	if save {
		a.saveSettings()
	}
}

func paintDeckEQ(p *ui.Painter, r ui.Rect, bands []settings.EQBand, active int) {
	if r.W < 8 || r.H < 8 {
		return
	}
	mid := r.Y + r.H/2
	p.Line(r.X, mid, r.X+r.W, mid, 1, deckLine)
	prevX, prevY := r.X, mid
	points := eqPoints(bands)
	for i := range 32 {
		freq := 20 * math.Pow(1000, float64(i)/31)
		db := player.ResponseDB(points, freq)
		x := r.X + float32(i)/31*r.W
		y := r.Y + float32((12-db)/24)*r.H
		if i > 0 {
			p.Line(prevX, prevY, x, y, 1.5, deckGreen)
		}
		prevX, prevY = x, y
	}
	for i, band := range bands {
		x, y := eqXY(band.Freq, band.Gain, r.W, r.H)
		x += r.X
		y += r.Y
		col := deckDim
		if i == active {
			col = deckGreen
		}
		p.Fill(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, col, 4)
	}
	if active >= 0 && active < len(bands) {
		p.Text(r.X+6, r.Y+12, "Q "+strconv.FormatFloat(bands[active].Q, 'f', 1, 64), 10, deckGreen)
	}
}

// deckEQQ is the quality after a Ctrl-drag. dy is how far the pointer moved
// up, and factor is the Ctrl-drag setting.
func deckEQQ(origin, dy, factor float64) float64 {
	return min(max(origin+dy*0.08*factor, 0.3), 10)
}

func eqPoints(bands []settings.EQBand) []player.EQPoint {
	out := make([]player.EQPoint, len(bands))
	for i, band := range bands {
		out[i] = player.EQPoint{FreqHz: band.Freq, GainDB: band.Gain, Q: band.Q}
	}
	return out
}

func eqAt(x, y, w, h float32) (freq, gain float64) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	t := min(max(float64(x/w), 0), 1)
	freq = 20 * math.Pow(1000, t)
	g := 1 - min(max(float64(y/h), 0), 1)
	return freq, -12 + g*24
}

func eqXY(freq, gain float64, w, h float32) (x, y float32) {
	if freq < 20 {
		freq = 20
	}
	t := math.Log(freq/20) / math.Log(1000)
	return float32(min(max(t, 0), 1)) * w, float32((12-gain)/24) * h
}

func eqNearest(bands []settings.EQBand, px, py, w, h float32) int {
	best := -1
	bestD := float32(14 * 14)
	for i, band := range bands {
		x, y := eqXY(band.Freq, band.Gain, w, h)
		dx, dy := px-x, py-y
		if d := dx*dx + dy*dy; d < bestD {
			best, bestD = i, d
		}
	}
	return best
}
