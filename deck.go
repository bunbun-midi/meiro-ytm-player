package main

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/audio"
	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/m3"
	"github.com/elianiva/meiro/player"
	"github.com/elianiva/meiro/youtube"
)

// The second player is a small window in the shape of classic Winamp: a
// button cluster, and a playlist that can sit against it and travel with it.
const (
	deckW        float32 = 292
	deckH        float32 = 250
	deckListW    float32 = 240
	deckListH    float32 = 200
	deckListMinW float32 = 160
	deckListMinH float32 = 96
	deckListMaxW float32 = 720
	deckListMaxH float32 = 900
	deckSnap     float32 = 20
	// deckScaleLarge is how much Deck size grows the cluster and playlist.
	deckScaleLarge float32 = 1.6
)

var (
	deckBG    = ui.RGB(32, 36, 40)
	deckInset = ui.RGB(16, 20, 18)
	deckGreen = ui.RGB(92, 220, 128)
	deckDim   = ui.RGB(168, 176, 168)
	deckLine  = ui.RGB(52, 60, 56)
)

// deck is the second player. The main thread owns it.
type deck struct {
	items        []youtube.MusicItem
	index        int
	open         bool
	listOpen     bool
	snapped      bool
	snapUnder    bool
	snapAbove    bool
	clusterH     float32
	cross        float64
	values       bool
	bassOn       bool
	bassDB       float64
	eqAfter      bool
	eq           []settings.EQBand
	eqIndex      int
	eqMoved      bool
	eqQ          bool
	eqOriginQ    float64
	eqAnchorY    float32
	large        bool
	listW        float32
	listH        float32
	sizing       bool
	sliderReset  string
	placed       bool
	listPlaced   bool
	dragging     bool
	listDragging bool
	x, y         float32
	lx, ly       float32
	volume       float64
	speed        float64
	pitch        float64
	scrub        float64
	seeking      bool
	total        time.Duration
	current      youtube.MusicItem
	err          string
	list         ui.ListState
}

// addToDeck puts item on the second player's playlist and shows that
// player. The first track starts when the deck is idle, so it can be heard
// with the main player.
func (a *app) addToDeck(item youtube.MusicItem) {
	if item.VideoID == "" && item.File == "" {
		return
	}
	a.deck.open = true
	a.deck.listOpen = true
	a.deck.items = append(a.deck.items, item)
	a.settings.DeckOpen = true
	a.settings.DeckListOpen = true
	a.saveDeckList()
	a.notice = "Added " + songTitle(item) + " to the deck"
	if a.deckPlayer != nil && !a.deckPlayer.Playing() && !a.deckPlayer.Paused() && !a.deckTask.busy() {
		a.playDeck(len(a.deck.items) - 1)
	}
}

// playDeck starts the track at index on the second player.
func (a *app) playDeck(index int) {
	if a.deckPlayer == nil || index < 0 || index >= len(a.deck.items) {
		return
	}
	item := a.deck.items[index]
	a.deck.index = index
	a.deck.current = item
	a.deck.scrub = 0
	a.deck.total = parseDuration(item.Duration)
	a.deck.err = ""
	speed, pitch, volume := a.deck.speed, a.deck.pitch, a.deck.volume
	_, deckGain := deckCrossGains(a.deck.cross)
	local := ""
	if item.File == "" {
		local = a.downloaded(item.VideoID)
	}
	streams, cache := a.streams, a.currentAudioCache()
	startTask(a, &a.deckTask, audio.ResolveTimeout, func(ctx context.Context) (resolvedAudio, error) {
		a.deckPlayer.Stop()
		if err := a.deckPlayer.SetPlayback(ctx, speed, pitch); err != nil {
			return resolvedAudio{}, err
		}
		a.deckPlayer.SetVolume(volume / 100 * deckGain)
		if item.File == "" && cache == nil {
			return resolvedAudio{}, context.Canceled
		}
		found, err := findAudio(ctx, streams, item, local, cache)
		if err != nil || ctx.Err() != nil {
			return found, err
		}
		found.playErr = a.deckPlayer.PlayAtContext(ctx, found.url, 0, false)
		return found, nil
	}, func(found resolvedAudio, err error) {
		if err != nil || found.playErr != nil {
			a.deck.err = "could not open"
			a.notice = "Deck could not play “" + songTitle(item) + "”"
			return
		}
		a.deck.err = ""
		if found.total > 0 {
			a.deck.total = found.total
		}
	})
}

func (a *app) deckPlay() {
	if a.deckPlayer == nil {
		return
	}
	if a.deckPlayer.Paused() {
		a.deckPlayer.Toggle()
		return
	}
	if a.deckPlayer.Playing() {
		return
	}
	i := a.deck.index
	if i < 0 || i >= len(a.deck.items) {
		i = 0
	}
	a.playDeck(i)
}

func (a *app) deckPause() {
	if a.deckPlayer != nil && a.deckPlayer.Playing() {
		a.deckPlayer.Pause()
	}
}

func (a *app) deckStop() {
	if a.deckPlayer != nil {
		a.deckPlayer.Stop()
	}
	a.deck.scrub = 0
}

func (a *app) deckSkip(delta int) {
	if len(a.deck.items) == 0 {
		return
	}
	next := a.deck.index + delta
	if next < 0 {
		next = 0
	}
	if next >= len(a.deck.items) {
		a.deckStop()
		return
	}
	a.playDeck(next)
}

// pollDeck follows the second player and starts the track after one that
// has finished. It runs even when the main player is idle.
func (a *app) pollDeck() {
	if a.deckPlayer == nil || a.deckTask.busy() || a.deck.seeking {
		return
	}
	if a.deckPlayer.Active() {
		a.deck.scrub = a.deckPlayer.Position().Seconds()
	}
	if a.deckPlayer.Ended() {
		a.deckSkip(1)
	}
}

func (a *app) deckSeek(at time.Duration) {
	if a.deckPlayer == nil {
		return
	}
	if a.deckPlayer.Jump(at) {
		a.deck.scrub = a.deckPlayer.Position().Seconds()
		return
	}
	position := at
	a.run(func() { a.deckPlayer.Seek(position) })
}

func (a *app) deckApplyRate() {
	if a.deckPlayer == nil {
		return
	}
	_ = a.deckPlayer.SetPlayback(context.Background(), a.deck.speed, a.deck.pitch)
}

// restoreDeck puts the saved second player back.
func (a *app) restoreDeck() {
	s := a.settings
	a.deck.open = s.DeckOpen
	a.deck.listOpen = s.DeckListOpen
	a.deck.snapped = s.DeckSnapped
	a.deck.snapUnder = s.DeckSnapUnder
	a.deck.snapAbove = s.DeckSnapAbove
	a.deck.cross = s.DeckCrossfade
	a.deck.values = s.DeckValues
	a.deck.bassOn = s.DeckBassOn
	a.deck.bassDB = settings.ClampBassBoost(s.DeckBassDB)
	a.deck.eqAfter = s.ParametricAfter
	a.deck.eq = append([]settings.EQBand(nil), s.Parametric...)
	a.deck.eqIndex = -1
	a.applyParametric()
	a.applyDeckBass()
	a.applyOutputVolumes()
	a.deck.large = s.DeckLarge
	a.deck.listW = float32(s.DeckListW)
	a.deck.listH = float32(s.DeckListH)
	a.deck.placed = s.DeckPlaced
	a.deck.listPlaced = s.DeckListPlaced
	a.deck.x, a.deck.y = float32(s.DeckX), float32(s.DeckY)
	a.deck.lx, a.deck.ly = float32(s.DeckListX), float32(s.DeckListY)
	a.deck.items = a.deck.items[:0]
	for _, track := range s.Deck {
		if track.VideoID == "" && track.File == "" {
			continue
		}
		a.deck.items = append(a.deck.items, youtube.MusicItem{
			VideoID: track.VideoID, Title: track.Title, Artist: track.Artist,
			Album: track.Album, Duration: track.Duration, File: track.File, Kind: youtube.KindTrack,
		})
	}
}

func (a *app) saveDeckList() {
	tracks := make([]settings.DeckTrack, 0, len(a.deck.items))
	for _, item := range a.deck.items {
		tracks = append(tracks, settings.DeckTrack{
			Title: item.Title, Artist: item.Artist, Album: item.Album,
			Duration: item.Duration, VideoID: item.VideoID, File: item.File,
		})
	}
	a.settings.Deck = tracks
	a.settings.DeckOpen = a.deck.open
	a.settings.DeckListOpen = a.deck.listOpen
	a.saveSettings()
}

func (a *app) saveDeckPlace() {
	a.settings.DeckOpen = a.deck.open
	a.settings.DeckListOpen = a.deck.listOpen
	a.settings.DeckSnapped = a.deck.snapped
	a.settings.DeckSnapUnder = a.deck.snapUnder
	a.settings.DeckSnapAbove = a.deck.snapAbove
	a.settings.DeckPlaced = a.deck.placed
	a.settings.DeckListPlaced = a.deck.listPlaced
	a.settings.DeckX, a.settings.DeckY = float64(a.deck.x), float64(a.deck.y)
	a.settings.DeckListX, a.settings.DeckListY = float64(a.deck.lx), float64(a.deck.ly)
	a.settings.DeckLarge = a.deck.large
	a.settings.DeckListW, a.settings.DeckListH = float64(a.deck.listW), float64(a.deck.listH)
	a.saveSettings()
}

func (a *app) deckScale() float32 {
	if a.deck.large {
		return deckScaleLarge
	}
	return 1
}

func (a *app) deckPx(v float32) float32 { return v * a.deckScale() }

func (a *app) deckClusterWidth() float32 { return a.deckPx(deckW) }

// deckListBox is the playlist's size on screen. A stored size of 0 is the
// default, and Deck size multiplies that size.
func (a *app) deckListBox() (float32, float32) {
	w, h := a.deck.listW, a.deck.listH
	if w <= 0 {
		w = deckListW
	}
	if h <= 0 {
		h = deckListH
	}
	return a.deckPx(w), a.deckPx(h)
}

// deckTrySnap attaches the playlist to the cluster when it was dropped
// against the cluster's top, bottom, or right side.
func (a *app) deckTrySnap() {
	h := a.deckClusterHeight()
	_, listH := a.deckListBox()
	clusterW := a.deckClusterWidth()
	nearRight := abs32(a.deck.lx-(a.deck.x+clusterW)) <= deckSnap && abs32(a.deck.ly-a.deck.y) <= deckSnap
	nearUnder := abs32(a.deck.ly-(a.deck.y+h)) <= deckSnap && abs32(a.deck.lx-a.deck.x) <= deckSnap
	nearAbove := abs32((a.deck.ly+listH)-a.deck.y) <= deckSnap && abs32(a.deck.lx-a.deck.x) <= deckSnap
	switch {
	case nearAbove:
		a.deck.snapped, a.deck.snapAbove, a.deck.snapUnder = true, true, false
	case nearUnder:
		a.deck.snapped, a.deck.snapAbove, a.deck.snapUnder = true, false, true
	case nearRight:
		a.deck.snapped, a.deck.snapAbove, a.deck.snapUnder = true, false, false
	default:
		a.deck.snapped = false
	}
	a.deckStick()
}

func (a *app) deckClusterHeight() float32 {
	if a.deck.clusterH > 0 {
		return a.deck.clusterH
	}
	return deckH
}

func (a *app) deckStick() {
	if !a.deck.snapped {
		return
	}
	_, listH := a.deckListBox()
	switch {
	case a.deck.snapAbove:
		a.deck.lx, a.deck.ly = a.deck.x, a.deck.y-listH
	case a.deck.snapUnder:
		a.deck.lx, a.deck.ly = a.deck.x, a.deck.y+a.deckClusterHeight()
	default:
		a.deck.lx, a.deck.ly = a.deck.x+a.deckClusterWidth(), a.deck.y
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// deckView draws the button cluster and, beside or under it, the playlist.
func (a *app) deckView(c *ui.Context) {
	if !a.deck.open {
		return
	}
	ui.Overlay(c, func() { a.deckOverlay(c) })
}

func (a *app) deckOverlay(c *ui.Context) {
	windowW, windowH := c.Size()
	listW, listH := a.deckListBox()
	if !a.deck.placed {
		a.deck.x = windowW - a.deckClusterWidth() - listW - 24
		if a.deck.x < 16 {
			a.deck.x = 16
		}
		// The playlist is taller than the cluster. Leave room for it while
		// they start side by side, and keep that spot when the playlist
		// is pulled away. Basing it on the snap flag would drop the
		// cluster as the drag began and the playlist would snap back.
		span := a.deckClusterHeight()
		if a.deck.listOpen && !a.deck.snapAbove {
			if a.deck.snapUnder {
				span += listH
			} else if listH > span {
				span = listH
			}
		}
		a.deck.y = windowH - playerHeight - span - 24
		if a.deck.listOpen && a.deck.snapAbove && a.deck.y < listH+16 {
			a.deck.y = listH + 16
		}
		if a.deck.y < 16 {
			a.deck.y = 16
		}
	}
	if a.deck.snapped && !a.deck.listDragging {
		a.deckStick()
	} else if !a.deck.listPlaced {
		a.deck.lx, a.deck.ly = a.deck.x+a.deckClusterWidth(), a.deck.y
	}
	a.deckCluster(c, windowW, windowH)
	if a.deck.listOpen {
		a.deckPlaylist(c, windowW, windowH)
	}
}

func (a *app) deckCluster(c *ui.Context, windowW, windowH float32) {
	panel := ui.Column(c.Key("deck")).Absolute().Width(a.deckClusterWidth()).Left(a.deck.x).Top(a.deck.y).
		Padding(a.deckPx(8), a.deckPx(8)).Gap(a.deckPx(6)).Radius(6).Background(deckBG).Border(1, deckLine).Clip()
	panel.Children(func() {
		bar := ui.Row(c).Height(a.deckPx(22)).AlignItems(ui.Center).Cursor(ui.CursorMove).Label("Move deck")
		dx, dy, held := bar.Dragged()
		bar.Children(func() {
			title := songTitle(a.deck.current)
			if title == "" {
				title = "Deck"
			}
			ui.Text(c, title).Grow(1).MinWidth(0).FontSize(a.deckPx(12)).SingleLine().TextColor(deckGreen).PassThrough()
			if a.deckIconButton(c, deckIconGrow, "Deck size", a.deck.large).Clicked() {
				a.deck.large = !a.deck.large
				a.saveDeckPlace()
			}
			if a.deckIconButton(c, deckIconUp, "Deck values", a.deck.values).Clicked() {
				a.deck.values = !a.deck.values
				a.settings.DeckValues = a.deck.values
				a.saveSettings()
			}
			if a.deckIconButton(c, m3.IconPlaylist, "Deck list", a.deck.listOpen).Clicked() {
				a.deck.listOpen = !a.deck.listOpen
				a.settings.DeckListOpen = a.deck.listOpen
				a.saveSettings()
			}
			if a.deckIconButton(c, deckIconClose, "Close deck", false).Clicked() {
				a.deck.open = false
				a.settings.DeckOpen = false
				a.saveSettings()
			}
		})
		a.deckDragCluster(held, dx, dy, panel, windowW, windowH)
		a.deckReadout(c)
		a.deckTransport(c)
		a.deckRates(c)
		a.deckCrossfade(c)
		a.deckBass(c)
		a.deckEQ(c)
		if b := panel.Bounds(); b.H > 0 {
			a.deck.clusterH = b.H
		}
	})
}

func (a *app) deckDragCluster(held bool, dx, dy float32, panel ui.Element, windowW, windowH float32) {
	if held && (dx != 0 || dy != 0) && a.deck.open {
		if !a.deck.placed {
			if b := panel.Bounds(); b.W > 0 {
				a.deck.x, a.deck.y = b.X, b.Y
			}
			a.deck.placed = true
		}
		a.deck.x += dx
		a.deck.y += dy
		a.deck.x = min(max(a.deck.x, 0), max(windowW-48, 0))
		a.deck.y = min(max(a.deck.y, 0), max(windowH-48, 0))
		if a.deck.snapped {
			a.deckStick()
		}
		a.deck.dragging = true
		return
	}
	if a.deck.dragging {
		a.deck.dragging = false
		a.saveDeckPlace()
	}
}

func (a *app) deckReadout(c *ui.Context) {
	// The clock follows the player on every frame, so a redraw shows where
	// the deck is even between polls. A drag keeps the pointer's place.
	if !a.deck.seeking && a.deckPlayer != nil && a.deckPlayer.Active() {
		a.deck.scrub = a.deckPlayer.Position().Seconds()
	}
	span := a.deck.total.Seconds()
	known := span > 0
	at := a.deck.scrub
	if known {
		at = min(at, span)
		a.deck.scrub = at
	} else if at > span {
		// No length yet: the track grows with the playhead so the time
		// still moves, and the handle stays at the end of what has played.
		span = max(at, 1)
	} else {
		span = 1
	}
	ui.Row(c).Height(a.deckPx(28)).Padding(a.deckPx(4), a.deckPx(6)).Radius(3).Background(deckInset).AlignItems(ui.Center).Gap(a.deckPx(8)).Children(func() {
		ui.Text(c, clock(time.Duration(at*float64(time.Second)))).FontSize(a.deckPx(16)).TextColor(deckGreen).
			FontFeatures("tnum").Label("Deck time")
		slider := m3.Slider(c, &a.deck.scrub, 0, span, m3.SliderSpec{
			Label: "Deck position", Key: "deck-scrub", Thickness: 3, Disabled: !known,
		})
		slider.Grow(1)
		if slider.Pressed() {
			a.deck.seeking = true
		}
		if a.deck.seeking && !slider.Pressed() {
			a.deck.seeking = false
			a.deckSeek(time.Duration(a.deck.scrub * float64(time.Second)))
		} else if slider.Changed() && !slider.Pressed() {
			a.deckSeek(time.Duration(a.deck.scrub * float64(time.Second)))
		}
	})
}

func (a *app) deckPrevious() {
	if a.deck.scrub > 3 {
		a.deckSeek(0)
		return
	}
	a.deckSkip(-1)
}

// deckToggle pauses the deck while it plays and starts or resumes it otherwise.
func (a *app) deckToggle() {
	if a.deckPlayer != nil && a.deckPlayer.Playing() {
		a.deckPause()
		return
	}
	a.deckPlay()
}

func (a *app) deckTransport(c *ui.Context) {
	ui.Row(c).Height(a.deckPx(26)).Gap(a.deckPx(4)).AlignItems(ui.Center).Children(func() {
		if a.deckIconButton(c, m3.IconPrevious, "Deck previous", false).Clicked() {
			a.deckPrevious()
		}
		if a.deckIconButton(c, m3.IconPlay, "Deck play", false).Clicked() {
			a.deckPlay()
		}
		if a.deckIconButton(c, m3.IconPause, "Deck pause", false).Clicked() {
			a.deckPause()
		}
		if a.deckIconButton(c, deckIconStop, "Deck stop", false).Clicked() {
			a.deckStop()
		}
		if a.deckIconButton(c, m3.IconNext, "Deck next", false).Clicked() {
			a.deckSkip(1)
		}
		ui.Box(c).Grow(1)
		ui.Text(c, "Vol").FontSize(a.deckPx(11)).TextColor(deckDim)
		if a.deckSlider(c, &a.deck.volume, 0, 100, 1, "Deck volume", "deck-volume", 72) {
			a.applyDeckVolume()
		}
	})
}

func (a *app) deckRates(c *ui.Context) {
	if a.deck.values {
		ui.Row(c).Gap(a.deckPx(8)).AlignItems(ui.Start).Children(func() {
			a.deckRateColumn(c, "Speed", "Deck speed", "deck-speed", &a.deck.speed, 0.5, 1.5, 0.01, func(v float64) string {
				return strconv.FormatFloat(v, 'f', 2, 64) + "×"
			})
			a.deckRateColumn(c, "Pitch", "Deck pitch", "deck-pitch", &a.deck.pitch, -12, 12, 0.1, pitchShiftLabel)
		})
		return
	}
	ui.Row(c).Height(a.deckPx(22)).Gap(a.deckPx(6)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Speed").FontSize(a.deckPx(11)).TextColor(deckDim)
		speedMoved := a.deckSlider(c, &a.deck.speed, 0.5, 1.5, 0.01, "Deck speed", "deck-speed", 70)
		ui.Text(c, "Pitch").FontSize(a.deckPx(11)).TextColor(deckDim)
		pitchMoved := a.deckSlider(c, &a.deck.pitch, -12, 12, 0.1, "Deck pitch", "deck-pitch", 56)
		ui.Text(c, pitchShiftLabel(a.deck.pitch)).FontSize(a.deckPx(11)).TextColor(deckGreen).FontFeatures("tnum")
		if speedMoved || pitchMoved {
			a.deckApplyRate()
		}
	})
}

func (a *app) deckRateColumn(c *ui.Context, title, label, key string, value *float64, lo, hi, step float64, format func(float64) string) {
	ui.Column(c).Gap(1).Grow(1).Children(func() {
		ui.Text(c, title).FontSize(a.deckPx(11)).TextColor(deckDim)
		if a.deckSlider(c, value, lo, hi, step, label, key, 110) {
			a.deckApplyRate()
		}
		ui.Text(c, format(*value)).FontSize(a.deckPx(11)).TextColor(deckGreen).FontFeatures("tnum")
	})
}

func (a *app) deckCrossfade(c *ui.Context) {
	ui.Row(c).Height(a.deckPx(22)).Gap(a.deckPx(6)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Main").FontSize(a.deckPx(11)).TextColor(deckDim)
		if a.deckSlider(c, &a.deck.cross, 0, 1, 0.01, "Deck crossfade", "deck-crossfade", 150) {
			a.settings.DeckCrossfade = a.deck.cross
			a.applyOutputVolumes()
			a.saveSettings()
		}
		ui.Text(c, "Deck").FontSize(a.deckPx(11)).TextColor(deckDim)
	})
}

func (a *app) deckBass(c *ui.Context) {
	ui.Row(c).Height(a.deckPx(22)).Gap(a.deckPx(6)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Bass").FontSize(a.deckPx(11)).TextColor(deckDim)
		if a.deckSlider(c, &a.deck.bassDB, 0, settings.MaxBassBoost, 0.5, "Deck bass amount", "deck-bass", 120) {
			a.deck.bassDB = settings.ClampBassBoost(a.deck.bassDB)
			a.settings.DeckBassDB = a.deck.bassDB
			a.applyDeckBass()
			a.saveSettings()
		}
		if a.deckTinySwitch(c, &a.deck.bassOn, "Deck bass") {
			a.settings.DeckBassOn = a.deck.bassOn
			a.applyDeckBass()
			a.saveSettings()
		}
	})
}

func (a *app) deckPlaylist(c *ui.Context, windowW, windowH float32) {
	listW, listH := a.deckListBox()
	panel := ui.Column(c.Key("deck-playlist")).Absolute().Width(listW).Height(listH).
		Left(a.deck.lx).Top(a.deck.ly).Padding(a.deckPx(6), a.deckPx(6)).Radius(6).Background(deckBG).Border(1, deckLine).Clip()
	panel.Children(func() {
		bar := ui.Row(c).Height(a.deckPx(22)).AlignItems(ui.Center).Cursor(ui.CursorMove).Label("Move deck playlist")
		dx, dy, held := bar.Dragged()
		bar.Children(func() {
			ui.Text(c, "Playlist").Grow(1).FontSize(a.deckPx(12)).TextColor(deckGreen).PassThrough()
			if a.deckIconButton(c, deckIconClose, "Close deck playlist", false).Clicked() {
				a.deck.listOpen = false
				a.settings.DeckListOpen = false
				a.saveSettings()
			}
		})
		a.deckDragList(held, dx, dy, panel, windowW, windowH)
		a.deckListResize(c)
		if len(a.deck.items) == 0 {
			ui.Text(c, "Deck playlist is empty").FontSize(a.deckPx(12)).TextColor(deckDim).Padding(a.deckPx(4), a.deckPx(2))
			return
		}
		list := &a.deck.list
		list.Key = func(row int) any { return "deck-" + a.deck.items[row].VideoID + "#" + itoa(row) }
		ui.List(c, list, len(a.deck.items), func(row int) {
			if row < 0 || row >= len(a.deck.items) {
				return
			}
			item := a.deck.items[row]
			colour := deckDim
			if row == a.deck.index {
				colour = deckGreen
			}
			label := deckTrackLabel(item)
			rowBox := ui.Row(c).Height(a.deckPx(20)).Padding(0, a.deckPx(4)).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(label)
			if rowBox.Clicked() {
				a.playDeck(row)
			}
			rowBox.Children(func() {
				ui.Text(c, label).FontSize(a.deckPx(12)).SingleLine().TextColor(colour).Grow(1).MinWidth(0).PassThrough()
			})
		}).Height(listH - a.deckPx(40))
	})
}

// deckListResize changes the playlist from its right and bottom edges.
// A width that lands near the cluster's width takes that width.
func (a *app) deckListResize(c *ui.Context) {
	right := ui.Box(c.Key("deck-list-ew")).Absolute().Top(0).Bottom(a.deckPx(12)).Right(0).Width(a.deckPx(6)).
		Cursor(ui.CursorResizeEW).Label("Resize deck playlist")
	bottom := ui.Box(c.Key("deck-list-ns")).Absolute().Left(0).Right(a.deckPx(12)).Bottom(0).Height(a.deckPx(6)).
		Cursor(ui.CursorResizeNS).Label("Resize deck playlist height")
	corner := ui.Box(c.Key("deck-list-corner")).Absolute().Right(0).Bottom(0).Size(a.deckPx(12), a.deckPx(12)).
		Cursor(ui.CursorResizeNWSE).Label("Resize deck playlist corner")
	dx, _, heldX := right.Dragged()
	_, dy, heldY := bottom.Dragged()
	cdx, cdy, heldC := corner.Dragged()
	if heldX || heldY || heldC {
		a.deck.sizing = true
		a.deckResizeList(dx+cdx, dy+cdy)
		return
	}
	if a.deck.sizing {
		a.deck.sizing = false
		a.saveDeckPlace()
	}
}

func (a *app) deckResizeList(dx, dy float32) {
	s := a.deckScale()
	w, h := a.deck.listW, a.deck.listH
	if w <= 0 {
		w = deckListW
	}
	if h <= 0 {
		h = deckListH
	}
	if dx != 0 {
		w = min(max(w+dx/s, deckListMinW), deckListMaxW)
		if abs32(w*s-a.deckClusterWidth()) <= deckSnap {
			w = deckW
		}
	}
	if dy != 0 {
		h = min(max(h+dy/s, deckListMinH), deckListMaxH)
	}
	a.deck.listW, a.deck.listH = w, h
}

func (a *app) deckDragList(held bool, dx, dy float32, panel ui.Element, windowW, windowH float32) {
	if held && (dx != 0 || dy != 0) {
		if !a.deck.listPlaced {
			if b := panel.Bounds(); b.W > 0 {
				a.deck.lx, a.deck.ly = b.X, b.Y
			}
			a.deck.listPlaced = true
		}
		a.deck.snapped = false
		a.deck.lx += dx
		a.deck.ly += dy
		a.deck.lx = min(max(a.deck.lx, 0), max(windowW-48, 0))
		a.deck.ly = min(max(a.deck.ly, 0), max(windowH-48, 0))
		a.deck.listDragging = true
		return
	}
	// A frame with the button still down and no new movement is the
	// middle of the drag, not a drop.
	if held {
		return
	}
	if a.deck.listDragging {
		a.deck.listDragging = false
		a.deckTrySnap()
		a.saveDeckPlace()
	}
}

func deckTrackLabel(item youtube.MusicItem) string {
	title := songTitle(item)
	artist := strings.TrimSpace(item.Artist)
	if artist == "" || artist == title {
		return title
	}
	return artist + " - " + title
}

// deckCrossGains is the mix between the two players. The middle plays both
// at their own volumes. Toward either end, that player stays and the other
// turns down.
func deckCrossGains(pos float64) (main, deck float64) {
	if math.IsNaN(pos) {
		pos = 0.5
	}
	pos = min(max(pos, 0), 1)
	if pos <= 0.5 {
		return 1, pos * 2
	}
	return (1 - pos) * 2, 1
}

// mainPlaybackVolume is the main player's gain: its own volume, loudness and
// the crossfader. At the middle of the crossfader the gain is the volume alone.
func (a *app) mainPlaybackVolume() float64 {
	base := playbackVolume(a.volume, a.loudness, a.loudnessOK && a.settings.NormalizeLoudness, a.settings.LogVolume)
	main, _ := deckCrossGains(a.deck.cross)
	return base * main
}

// applyOutputVolumes sets both players from their volumes and the crossfader.
func (a *app) applyOutputVolumes() {
	if a.player != nil {
		a.player.SetVolume(a.mainPlaybackVolume())
	}
	a.applyDeckVolume()
}

func (a *app) applyDeckVolume() {
	if a.deckPlayer == nil {
		return
	}
	_, deck := deckCrossGains(a.deck.cross)
	a.deckPlayer.SetVolume(a.deck.volume / 100 * deck)
}

func (a *app) applyDeckBass() {
	if a.deckPlayer == nil {
		return
	}
	a.deckPlayer.SetBass(a.deck.bassOn, a.deck.bassDB)
}

func (a *app) applyParametric() {
	points := make([]player.EQPoint, len(a.deck.eq))
	for i, band := range a.deck.eq {
		points[i] = player.EQPoint{FreqHz: band.Freq, GainDB: band.Gain, Q: band.Q}
	}
	if a.player != nil {
		a.player.SetParametric(points, a.deck.eqAfter)
	}
	if a.deckPlayer != nil {
		a.deckPlayer.SetParametric(points, a.deck.eqAfter)
	}
}

// deckSlider is one of the deck's sliders. Holding Ctrl moves it by the
// Ctrl-drag factor in settings. It reports whether the value changed.
func (a *app) deckSlider(c *ui.Context, value *float64, lo, hi, step float64, label, key string, width float32) bool {
	before := *value
	ctrl := c.Modifiers()&ui.Ctrl != 0
	alt := c.Modifiers()&ui.Alt != 0
	semitone := key == "deck-pitch" && alt
	slider := m3.Slider(c, value, lo, hi, m3.SliderSpec{
		Label: label, Key: key, Thickness: 3, Step: step,
		Adjust: func(absolute float64, pressed bool) float64 {
			if semitone && pressed {
				if a.speedFine.key == key {
					a.speedFine.key = ""
				}
				return pitchSemitone(absolute)
			}
			return a.scaleFineDrag(key, before, absolute, pressed, ctrl)
		},
	})
	if width > 0 {
		slider.Width(a.deckPx(width))
	} else {
		slider.Grow(1)
	}
	if reset, neutral := deckNeutral(key); reset {
		// The click that completes the double-click also lands on a value.
		// Put the resting value back, including on the release after it.
		if slider.DoubleClicked() {
			*value = neutral
			a.deck.sliderReset = key
		} else if a.deck.sliderReset == key {
			*value = neutral
			if !slider.Pressed() {
				a.deck.sliderReset = ""
			}
		}
	}
	if *value == before && !slider.Changed() {
		return false
	}
	*value = min(max(*value, lo), hi)
	return true
}

// deckNeutral is the resting value a double-click restores: speed at 1.00×,
// pitch at 0 semitones, and the crossfader in the middle.
func deckNeutral(key string) (bool, float64) {
	switch key {
	case "deck-speed":
		return true, 1
	case "deck-pitch":
		return true, 0
	case "deck-crossfade":
		return true, 0.5
	default:
		return false, 0
	}
}

// pitchSemitone is where an Alt-drag of the pitch slider lands: the nearest
// whole semitone.
func pitchSemitone(absolute float64) float64 { return math.Round(absolute) }

// pitchShiftLabel writes a pitch in semitones, with a sign when it is not
// zero: "+12", "-5", "0". A fraction keeps one decimal, as "+1.2".
func pitchShiftLabel(v float64) string {
	if math.IsNaN(v) {
		return "0"
	}
	tenths := math.Round(v*10) / 10
	if math.Abs(tenths) < 0.05 {
		return "0"
	}
	if math.Abs(tenths-math.Round(tenths)) < 0.05 {
		n := int(math.Round(tenths))
		if n > 0 {
			return "+" + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	}
	text := strconv.FormatFloat(math.Abs(tenths), 'f', 1, 64)
	if tenths > 0 {
		return "+" + text
	}
	return "-" + text
}

// scaleFineDrag moves a Ctrl-drag by the factor in settings, from the value
// where the drag began.
func (a *app) scaleFineDrag(key string, before, absolute float64, pressed, ctrl bool) float64 {
	if !pressed {
		if a.speedFine.key == key {
			a.speedFine.key = ""
		}
		return absolute
	}
	if a.speedFine.key != key {
		if !ctrl {
			return absolute
		}
		a.speedFine = speedFineDrag{key: key, origin: before, anchor: absolute}
	}
	factor := settings.ClampSpeedFine(a.settings.SpeedFine)
	return a.speedFine.origin + (absolute-a.speedFine.anchor)*factor
}

var (
	deckIconUp    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M12 4 L21 20 H3 Z"/></svg>`))
	deckIconStop  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M6 6h12v12H6z"/></svg>`))
	deckIconClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M18.3 5.71 12 12l6.3 6.29-1.41 1.42L10.59 13.4 4.29 19.71 2.88 18.3 9.17 12 2.88 5.71 4.29 4.29l6.3 6.3 6.29-6.3z"/></svg>`))
	deckIconGrow  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M3 9V3h6v2H5v4H3zm12-6h6v6h-2V5h-4V3zM3 15v6h6v-2H5v-4H3zm16 6v-6h2v6h-6v-2h4z"/></svg>`))
)

func (a *app) deckIconButton(c *ui.Context, icon *ui.SVG, label string, on bool) ui.Element {
	bg := deckLine
	if on {
		bg = ui.RGB(48, 72, 56)
	}
	n := a.deckPx(22)
	box := ui.Box(c.Key(label)).Size(n, n).Radius(2).Background(bg).
		Cursor(ui.CursorPointer).Label(label).AlignItems(ui.Center).Justify(ui.Center)
	box.Children(func() {
		ui.Icon(c, icon).FontSize(a.deckPx(14)).TextColor(deckGreen)
	})
	return box
}

// deckTinySwitch draws a small pill. It reports whether the click changed it.
func (a *app) deckTinySwitch(c *ui.Context, on *bool, label string) bool {
	v := *on
	box := ui.Box(c.Key("switch-"+label)).Size(a.deckPx(22), a.deckPx(14)).Radius(a.deckPx(7)).Label(label).
		Cursor(ui.CursorPointer).Shrink(0)
	changed := box.Clicked()
	if changed {
		*on = !*on
		v = *on
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		col := deckLine
		if v {
			col = deckGreen
		}
		p.Fill(r, col, r.H/2)
		knob := r.H - 4
		x := r.X + 2
		if v {
			x = r.X + r.W - knob - 2
		}
		p.Fill(ui.Rect{X: x, Y: r.Y + 2, W: knob, H: knob}, deckBG, knob/2)
	})
	return changed
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
