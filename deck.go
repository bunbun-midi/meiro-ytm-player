package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/audio"
	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/m3"
	"github.com/elianiva/meiro/youtube"
)

// The second player is a small window in the shape of classic Winamp: a
// button cluster, and a playlist that can sit against it and travel with it.
const (
	deckW     float32 = 292
	deckH     float32 = 150
	deckListW float32 = 240
	deckListH float32 = 200
	deckSnap  float32 = 20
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
		a.deckPlayer.SetVolume(volume / 100)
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
	a.settings.DeckPlaced = a.deck.placed
	a.settings.DeckListPlaced = a.deck.listPlaced
	a.settings.DeckX, a.settings.DeckY = float64(a.deck.x), float64(a.deck.y)
	a.settings.DeckListX, a.settings.DeckListY = float64(a.deck.lx), float64(a.deck.ly)
	a.saveSettings()
}

// deckTrySnap attaches the playlist to the cluster when it was dropped
// against the cluster's right side or its bottom edge.
func (a *app) deckTrySnap() {
	nearRight := abs32(a.deck.lx-(a.deck.x+deckW)) <= deckSnap && abs32(a.deck.ly-a.deck.y) <= deckSnap
	nearUnder := abs32(a.deck.ly-(a.deck.y+deckH)) <= deckSnap && abs32(a.deck.lx-a.deck.x) <= deckSnap
	switch {
	case nearRight:
		a.deck.snapped, a.deck.snapUnder = true, false
	case nearUnder:
		a.deck.snapped, a.deck.snapUnder = true, true
	default:
		a.deck.snapped = false
	}
	a.deckStick()
}

func (a *app) deckStick() {
	if !a.deck.snapped {
		return
	}
	if a.deck.snapUnder {
		a.deck.lx, a.deck.ly = a.deck.x, a.deck.y+deckH
		return
	}
	a.deck.lx, a.deck.ly = a.deck.x+deckW, a.deck.y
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
	windowW, windowH := c.Size()
	if !a.deck.placed {
		a.deck.x = windowW - deckW - deckListW - 24
		if a.deck.x < 16 {
			a.deck.x = 16
		}
		// The playlist is taller than the cluster. Leave room for it while
		// they start side by side, and keep that spot when the playlist
		// is pulled away. Basing it on the snap flag would drop the
		// cluster as the drag began and the playlist would snap back.
		span := deckH
		if a.deck.listOpen && !a.deck.snapUnder {
			span = deckListH
		}
		a.deck.y = windowH - playerHeight - span - 24
		if a.deck.y < 16 {
			a.deck.y = 16
		}
	}
	if a.deck.snapped && !a.deck.listDragging {
		a.deckStick()
	} else if !a.deck.listPlaced {
		a.deck.lx, a.deck.ly = a.deck.x+deckW, a.deck.y
	}
	a.deckCluster(c, windowW, windowH)
	if a.deck.listOpen {
		a.deckPlaylist(c, windowW, windowH)
	}
}

func (a *app) deckCluster(c *ui.Context, windowW, windowH float32) {
	panel := ui.Column(c.Key("deck")).Absolute().Width(deckW).Left(a.deck.x).Top(a.deck.y).
		Padding(8, 8).Radius(6).Background(deckBG).Border(1, deckLine).Clip()
	panel.Children(func() {
		bar := ui.Row(c).Height(22).AlignItems(ui.Center).Cursor(ui.CursorMove).Label("Move deck")
		dx, dy, held := bar.Dragged()
		bar.Children(func() {
			title := songTitle(a.deck.current)
			if title == "" {
				title = "Deck"
			}
			ui.Text(c, title).Grow(1).MinWidth(0).FontSize(12).SingleLine().TextColor(deckGreen).PassThrough()
			if deckTextButton(c, "List", "Deck list").Clicked() {
				a.deck.listOpen = !a.deck.listOpen
				a.settings.DeckListOpen = a.deck.listOpen
				a.saveSettings()
			}
			if deckTextButton(c, "×", "Close deck").Clicked() {
				a.deck.open = false
				a.settings.DeckOpen = false
				a.saveSettings()
			}
		})
		a.deckDragCluster(held, dx, dy, panel, windowW, windowH)
		a.deckReadout(c)
		a.deckTransport(c)
		a.deckRates(c)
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
	total := a.deck.total.Seconds()
	known := total > 0
	if !known {
		total = 1
	}
	a.deck.scrub = min(a.deck.scrub, total)
	ui.Row(c).Height(28).Padding(4, 6).Radius(3).Background(deckInset).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, clock(time.Duration(a.deck.scrub*float64(time.Second)))).FontSize(16).TextColor(deckGreen).
			FontFeatures("tnum").Label("Deck time")
		slider := m3.Slider(c, &a.deck.scrub, 0, total, m3.SliderSpec{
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

func (a *app) deckTransport(c *ui.Context) {
	ui.Row(c).Height(26).Gap(4).AlignItems(ui.Center).Children(func() {
		if deckTextButton(c, "|<", "Deck previous").Clicked() {
			if a.deck.scrub > 3 {
				a.deckSeek(0)
			} else {
				a.deckSkip(-1)
			}
		}
		if deckTextButton(c, ">", "Deck play").Clicked() {
			a.deckPlay()
		}
		if deckTextButton(c, "||", "Deck pause").Clicked() {
			a.deckPause()
		}
		if deckTextButton(c, "[]", "Deck stop").Clicked() {
			a.deckStop()
		}
		if deckTextButton(c, ">|", "Deck next").Clicked() {
			a.deckSkip(1)
		}
		ui.Box(c).Grow(1)
		ui.Text(c, "Vol").FontSize(11).TextColor(deckDim)
		vol := m3.Slider(c, &a.deck.volume, 0, 100, m3.SliderSpec{Label: "Deck volume", Key: "deck-volume", Thickness: 3})
		vol.Width(72)
		if vol.Changed() {
			if a.deckPlayer != nil {
				a.deckPlayer.SetVolume(a.deck.volume / 100)
			}
		}
	})
}

func (a *app) deckRates(c *ui.Context) {
	ui.Row(c).Height(22).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Speed").FontSize(11).TextColor(deckDim)
		speed := m3.Slider(c, &a.deck.speed, 0.5, 1.5, m3.SliderSpec{Label: "Deck speed", Key: "deck-speed", Thickness: 3, Step: 0.01})
		speed.Width(70)
		ui.Text(c, "Pitch").FontSize(11).TextColor(deckDim)
		pitch := m3.Slider(c, &a.deck.pitch, -12, 12, m3.SliderSpec{Label: "Deck pitch", Key: "deck-pitch", Thickness: 3, Step: 0.1})
		pitch.Width(70)
		if speed.Changed() || pitch.Changed() {
			a.deckApplyRate()
		}
	})
}

func (a *app) deckPlaylist(c *ui.Context, windowW, windowH float32) {
	panel := ui.Column(c.Key("deck-playlist")).Absolute().Width(deckListW).Height(deckListH).
		Left(a.deck.lx).Top(a.deck.ly).Padding(6, 6).Radius(6).Background(deckBG).Border(1, deckLine).Clip()
	panel.Children(func() {
		bar := ui.Row(c).Height(22).AlignItems(ui.Center).Cursor(ui.CursorMove).Label("Move deck playlist")
		dx, dy, held := bar.Dragged()
		bar.Children(func() {
			ui.Text(c, "Playlist").Grow(1).FontSize(12).TextColor(deckGreen).PassThrough()
			if deckTextButton(c, "×", "Close deck playlist").Clicked() {
				a.deck.listOpen = false
				a.settings.DeckListOpen = false
				a.saveSettings()
			}
		})
		a.deckDragList(held, dx, dy, panel, windowW, windowH)
		if len(a.deck.items) == 0 {
			ui.Text(c, "Deck playlist is empty").FontSize(12).TextColor(deckDim).Padding(4, 2)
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
			rowBox := ui.Row(c).Height(20).Padding(0, 4).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label(item.Title)
			if rowBox.Clicked() {
				a.playDeck(row)
			}
			rowBox.Children(func() {
				ui.Text(c, item.Title).FontSize(12).SingleLine().TextColor(colour).Grow(1).MinWidth(0).PassThrough()
			})
		}).Height(deckListH - 40)
	})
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

func deckTextButton(c *ui.Context, glyph, label string) ui.Element {
	box := ui.Box(c.Key(label)).Height(20).Padding(0, 5).Radius(2).Background(deckLine).
		Cursor(ui.CursorPointer).Label(label)
	box.Children(func() {
		ui.Text(c, glyph).FontSize(11).TextColor(deckGreen).PassThrough()
	})
	return box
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
