package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/keymap"
	"github.com/elianiva/meiro/player"
	"github.com/elianiva/meiro/youtube"
)

func TestDownloadShortcutSavesTheCurrentSong(t *testing.T) {
	a := newTestApp(t)
	a.openDownloads(t.TempDir())
	a.current = youtube.MusicItem{VideoID: "vid-9", Title: "Night Bus", Kind: youtube.KindTrack}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyD)
	if !tt.HasText("Could not download") || !tt.HasText("Night Bus") {
		t.Fatalf("the shortcut did not download the song: %q", tt.Texts())
	}
	if _, ok := a.keyMap().Primary(keymap.Download); !ok {
		t.Fatal("download has no shortcut")
	}
}

func TestDroppingAFileAddsItToTheSideQueue(t *testing.T) {
	a := newTestApp(t)
	a.settings.RailExpanded = true
	dir := t.TempDir()
	path := filepath.Join(dir, "Night Drive.mp3")
	if err := os.WriteFile(path, []byte("not audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 700)
	tt.Frame()
	spot, ok := tt.Find("The queue is empty")
	if !ok {
		t.Fatalf("the side queue is missing: %q", tt.Texts())
	}
	if !tt.DropFiles(spot.X+8, spot.Y+8, path, filepath.Join(dir, "notes.txt")) {
		t.Fatal("the side queue did not take the drop")
	}
	tt.Frame()
	if a.queue.len() != 1 || a.queue.at(0).File != path || a.queue.at(0).Title != "Night Drive" {
		t.Fatalf("queue %+v", a.queue.items)
	}
	if !tt.HasText("Night Drive") {
		t.Fatalf("the side queue does not show the file: %q", tt.Texts())
	}
}

func TestAddToDeckOpensTheSecondPlayer(t *testing.T) {
	a := newTestApp(t)
	a.router.Push("/search")
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	if err := tt.Click(searchPlaceholder); err != nil {
		t.Fatal(err)
	}
	tt.Type("yor")
	tt.Frame()
	if err := tt.RightClick("Suggested Song"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Add to deck"); err != nil {
		t.Fatalf("%v in %q", err, tt.Texts())
	}
	tt.Frame()
	if !a.deck.open || len(a.deck.items) != 1 || a.deck.items[0].Title != "Suggested Song" {
		t.Fatalf("deck %+v", a.deck.items)
	}
	for _, text := range []string{"Move deck", "Deck play", "Deck pause", "Deck stop", "Deck speed", "Deck pitch", "Move deck playlist", "Suggested Song"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in %q", text, tt.Texts())
		}
	}
	if a.router.Path() != "/search" {
		t.Fatalf("adding to the deck left the page for %s", a.router.Path())
	}
	bar, ok := tt.Find("Move deck")
	if !ok {
		t.Fatal("no deck handle")
	}
	listX := a.deck.lx
	dragRow(tt, bar.X+40, bar.Y+bar.H/2, bar.X+90, bar.Y+bar.H/2)
	tt.Frame()
	if !a.deck.placed || a.deck.lx < listX+20 {
		t.Fatalf("the playlist did not follow the cluster: x %v to %v, placed %v, snapped %v", listX, a.deck.lx, a.deck.placed, a.deck.snapped)
	}
}

func TestDeckPlaylistCanLeaveTheCluster(t *testing.T) {
	a := newTestApp(t)
	a.deck.open = true
	a.deck.listOpen = true
	a.deck.snapped = true
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	bar, ok := tt.Find("Move deck playlist")
	if !ok {
		t.Fatalf("no playlist handle: %q", tt.Texts())
	}
	dragRow(tt, bar.X+20, bar.Y+bar.H/2, bar.X+20, bar.Y+220)
	tt.Frame()
	if a.deck.snapped {
		t.Fatalf("the playlist stayed attached at %v,%v", a.deck.lx, a.deck.ly)
	}
}

func TestDeckCrossfadeKeepsBothAtTheMiddle(t *testing.T) {
	mainGain, deckGain := deckCrossGains(0.5)
	if mainGain != 1 || deckGain != 1 {
		t.Fatalf("middle is %v, %v", mainGain, deckGain)
	}
	mainGain, deckGain = deckCrossGains(0)
	if mainGain != 1 || deckGain != 0 {
		t.Fatalf("main end is %v, %v", mainGain, deckGain)
	}
	mainGain, deckGain = deckCrossGains(1)
	if mainGain != 0 || deckGain != 1 {
		t.Fatalf("deck end is %v, %v", mainGain, deckGain)
	}
	mainGain, deckGain = deckCrossGains(0.25)
	if mainGain != 1 || math.Abs(deckGain-0.5) > 1e-9 {
		t.Fatalf("quarter is %v, %v", mainGain, deckGain)
	}
	mainGain, deckGain = deckCrossGains(0.75)
	if math.Abs(mainGain-0.5) > 1e-9 || deckGain != 1 {
		t.Fatalf("three quarters is %v, %v", mainGain, deckGain)
	}
}

func TestDeckPlaylistStartsUnderAndSnapsAbove(t *testing.T) {
	a := newTestApp(t)
	a.deck.open = true
	a.deck.listOpen = true
	a.deck.items = []youtube.MusicItem{{Title: "Night Bus", Artist: "Night", VideoID: "v"}}
	tt := ui.NewTester(a.view, 1100, 1100)
	tt.Frame()
	tt.Frame()
	if !a.deck.snapped || !a.deck.snapUnder {
		t.Fatalf("playlist did not start under the cluster: snapped %v under %v above %v", a.deck.snapped, a.deck.snapUnder, a.deck.snapAbove)
	}
	if a.deck.ly+1 < a.deck.y+a.deckClusterHeight() {
		t.Fatalf("playlist top %v is above the cluster bottom %v", a.deck.ly, a.deck.y+a.deckClusterHeight())
	}
	if !tt.HasText("Night - Night Bus") {
		t.Fatalf("playlist row: %q", tt.Texts())
	}
	bar, ok := tt.Find("Move deck playlist")
	if !ok {
		t.Fatal("no playlist handle")
	}
	lift := a.deckClusterHeight() + deckListH
	dragRow(tt, bar.X+20, bar.Y+bar.H/2, bar.X+20, bar.Y+bar.H/2-lift)
	tt.Frame()
	if !a.deck.snapped || !a.deck.snapAbove || a.deck.snapUnder {
		t.Fatalf("playlist did not snap above: snapped %v above %v under %v list %v,%v cluster %v", a.deck.snapped, a.deck.snapAbove, a.deck.snapUnder, a.deck.lx, a.deck.ly, a.deck.y)
	}
}

func TestDeckCrossfadeSliderDucksTheMainPlayer(t *testing.T) {
	a := newTestApp(t)
	a.volume = 100
	a.deck.volume = 100
	a.deck.open = true
	a.applyOutputVolumes()
	if math.Abs(a.player.Volume()-1) > 0.02 || math.Abs(a.deckPlayer.Volume()-1) > 0.02 {
		t.Fatalf("center mix main %v deck %v", a.player.Volume(), a.deckPlayer.Volume())
	}
	tt := ui.NewTester(a.view, 1100, 1100)
	tt.Frame()
	slider, ok := tt.Find("Deck crossfade")
	if !ok {
		t.Fatalf("no crossfader: %q", tt.Texts())
	}
	y := slider.Y + slider.H/2
	dragRow(tt, slider.X+4, y, slider.X+slider.W-4, y)
	tt.Frame()
	if a.deck.cross < 0.75 || a.player.Volume() > 0.55 || a.deckPlayer.Volume() < 0.9 {
		t.Fatalf("cross %v main %v deck %v", a.deck.cross, a.player.Volume(), a.deckPlayer.Volume())
	}
}

func TestDeckValuesBassAndFineDrag(t *testing.T) {
	a := newTestApp(t)
	a.settings.SpeedFine = 0.25
	a.deck.open = true
	tt := ui.NewTester(a.view, 1100, 1100)
	tt.Frame()
	if err := tt.Click("Deck values"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !a.deck.values || !a.settings.DeckValues || !tt.HasText("1.00×") {
		t.Fatalf("values did not show: on %v texts %q", a.deck.values, tt.Texts())
	}
	if err := tt.Click("Deck bass"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.deck.bassOn || !a.settings.DeckBassOn {
		t.Fatal("the deck bass stayed off")
	}
}

func TestDeckCtrlDragScales(t *testing.T) {
	a := newTestApp(t)
	a.settings.SpeedFine = 0.25
	if got := a.scaleFineDrag("deck-pitch", 0, 4, true, true); got != 0 {
		t.Fatalf("the drag jumped to %v", got)
	}
	if got := a.scaleFineDrag("deck-pitch", 9, 12, true, true); math.Abs(got-2) > 0.001 {
		t.Fatalf("ctrl drag %v, want 2", got)
	}
	if got := deckEQQ(1, 40, 0.25); math.Abs(got-1.8) > 0.001 {
		t.Fatalf("Q %v, want 1.8", got)
	}
}

func TestDeckEQDragAndOrder(t *testing.T) {
	a := newTestApp(t)
	a.settings.SpeedFine = 0.25
	a.deck.open = true
	tt := ui.NewTester(a.view, 1100, 1100)
	tt.Frame()
	graph, ok := tt.Find("Deck EQ")
	if !ok {
		t.Fatalf("no equaliser: %q", tt.Texts())
	}
	if err := tt.Click("EQ after bass"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.deck.eqAfter || a.settings.ParametricAfter {
		t.Fatal("the equaliser stayed after the bass")
	}
	graph, ok = tt.Find("Deck EQ")
	if !ok {
		t.Fatal("the equaliser moved")
	}
	px, py := eqXY(1000, 0, graph.W, graph.H)
	x, y := graph.X+px, graph.Y+py
	dragRow(tt, x, y, x-16, y-10)
	tt.Frame()
	moved := a.deck.eq[2]
	if moved.Freq >= 1000 || moved.Gain <= 0 || moved.Q != 1 {
		t.Fatalf("drag did not set frequency and gain: %+v", a.deck.eq)
	}
	assertCurve := func(name string, points []player.EQPoint, after bool) {
		t.Helper()
		if after {
			t.Fatalf("%s equaliser is still after the bass", name)
		}
		for _, point := range points {
			if point.GainDB > 0 {
				return
			}
		}
		t.Fatalf("%s equaliser has no boost: %+v", name, points)
	}
	mainPoints, mainAfter := a.player.Parametric()
	deckPoints, deckAfter := a.deckPlayer.Parametric()
	assertCurve("main", mainPoints, mainAfter)
	assertCurve("deck", deckPoints, deckAfter)
}

func TestDeckPitchReadsAsSemitones(t *testing.T) {
	if pitchShiftLabel(0) != "0" || pitchShiftLabel(12) != "+12" || pitchShiftLabel(-5) != "-5" || pitchShiftLabel(1.24) != "+1.2" {
		t.Fatalf("labels %q %q %q %q", pitchShiftLabel(0), pitchShiftLabel(12), pitchShiftLabel(-5), pitchShiftLabel(1.24))
	}
	if pitchSemitone(3.6) != 4 || pitchSemitone(-0.4) != 0 {
		t.Fatalf("semitone steps %v %v", pitchSemitone(3.6), pitchSemitone(-0.4))
	}
	a := newTestApp(t)
	a.deck.open = true
	a.deck.values = true
	a.deck.pitch = -5
	tt := ui.NewTester(a.view, 1100, 1100)
	tt.Frame()
	if !slicesContains(tt.Texts(), "-5") || slicesContains(tt.Texts(), "-5.0") {
		t.Fatalf("pitch readout %q", tt.Texts())
	}
	speed, ok := tt.Find("Deck speed")
	if !ok {
		t.Fatal("no deck speed slider")
	}
	tt.Move(speed.X+speed.W/2, speed.Y+speed.H/2)
	tt.Advance(700 * time.Millisecond)
	if tt.HasText("Hold Ctrl and drag") {
		t.Fatal("the deck slider still shows the Ctrl-drag tip")
	}
}

func slicesContains(texts []string, want string) bool {
	for _, text := range texts {
		if text == want {
			return true
		}
	}
	return false
}

func TestDeckClockFollowsPlayback(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	tone := filepath.Join(t.TempDir(), "tone.wav")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=30", tone).CombinedOutput(); err != nil {
		t.Fatalf("making a tone: %v: %s", err, out)
	}
	a := newTestApp(t)
	a.deck.open = true
	a.deck.items = []youtube.MusicItem{{
		VideoID: "local-tone", Title: "Tone", File: tone, Duration: "0:30", Kind: youtube.KindTrack,
	}}
	a.playDeck(0)
	deadline := time.Now().Add(8 * time.Second)
	for a.deckPlayer.Position() < 1200*time.Millisecond {
		if time.Now().After(deadline) {
			t.Fatalf("deck playback did not move: %v playing %v failure %q", a.deckPlayer.Position(), a.deckPlayer.Playing(), a.deckPlayer.Failure())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !a.playbackDue(false, false) {
		t.Fatal("a playing deck did not wake the clock")
	}
	if a.player.Playing() || a.player.Active() {
		t.Fatal("the main player started with the deck")
	}
	tt := ui.NewTester(a.view, 1100, 900)
	tt.Frame()
	if a.deck.scrub < 1 {
		t.Fatalf("deck time stayed at %v", a.deck.scrub)
	}
	first := a.deck.scrub
	time.Sleep(200 * time.Millisecond)
	tt.Frame()
	if a.deck.scrub <= first {
		t.Fatalf("deck time did not keep moving: %v then %v", first, a.deck.scrub)
	}
}

func TestDeckDoubleClickResetsSpeedPitchAndCrossfade(t *testing.T) {
	a := newTestApp(t)
	a.deck.open = true
	a.deck.listOpen = false
	a.deck.speed = 1.3
	a.deck.pitch = 0
	a.deck.cross = 0.2
	tt := ui.NewTester(a.view, 1100, 900)
	tt.Frame()
	doubleClickSlider(t, tt, "Deck speed", 0.2)
	if math.Abs(a.deck.speed-1) > 0.001 {
		t.Fatalf("speed reset to %v", a.deck.speed)
	}
	doubleClickSlider(t, tt, "Deck pitch", 0.8)
	if math.Abs(a.deck.pitch) > 0.001 {
		t.Fatalf("pitch reset to %v", a.deck.pitch)
	}
	doubleClickSlider(t, tt, "Deck crossfade", 0.85)
	if math.Abs(a.deck.cross-0.5) > 0.001 {
		t.Fatalf("crossfade reset to %v", a.deck.cross)
	}
	if math.Abs(a.settings.DeckCrossfade-0.5) > 0.001 {
		t.Fatalf("saved crossfade is %v", a.settings.DeckCrossfade)
	}
}

func doubleClickSlider(t *testing.T, tt *ui.Tester, label string, along float32) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("%s is not on screen", label)
	}
	x := r.X + r.W*along
	y := r.Y + r.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
}

func TestDeckSizeToggleAndPlaylistSnap(t *testing.T) {
	a := newTestApp(t)
	a.deck.open = true
	tt := ui.NewTester(a.view, 1400, 900)
	tt.Frame()
	before, ok := tt.Find("Move deck")
	if !ok {
		t.Fatal("deck is not on screen")
	}
	if err := tt.Click("Deck size"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	grown, ok := tt.Find("Move deck")
	if !ok || grown.W < before.W*1.5 {
		t.Fatalf("deck grew from %v to %v", before.W, grown.W)
	}
	if err := tt.Click("Deck size"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	back, ok := tt.Find("Move deck")
	if !ok || math.Abs(float64(back.W-before.W)) > 1 {
		t.Fatalf("deck returned to %v from %v", back.W, before.W)
	}
	edge, ok := tt.Find("Resize deck playlist")
	if !ok {
		t.Fatal("playlist cannot be resized")
	}
	dragRow(tt, edge.X+edge.W/2, edge.Y+edge.H/2, edge.X+edge.W/2+60, edge.Y+edge.H/2)
	tt.Frame()
	if math.Abs(float64(a.deck.listW-deckW)) > 1 {
		t.Fatalf("playlist width %v did not snap to the deck", a.deck.listW)
	}
	bottom, ok := tt.Find("Resize deck playlist height")
	if !ok {
		t.Fatal("playlist height cannot be resized")
	}
	dragRow(tt, bottom.X+bottom.W/2, bottom.Y+bottom.H/2, bottom.X+bottom.W/2, bottom.Y+bottom.H/2+48)
	tt.Frame()
	if a.deck.listH < deckListH+30 {
		t.Fatalf("playlist height stayed %v", a.deck.listH)
	}
}

func TestDeckPlaybackShortcuts(t *testing.T) {
	a := newTestApp(t)
	a.navigate(routeExplore)
	a.deck.open = true
	a.deck.items = []youtube.MusicItem{
		{VideoID: "a", Title: "One", Kind: youtube.KindTrack},
		{VideoID: "b", Title: "Two", Kind: youtube.KindTrack},
		{VideoID: "c", Title: "Three", Kind: youtube.KindTrack},
	}
	a.deck.index = 1
	tt := ui.NewTester(a.view, 1100, 900)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.Key3)
	if a.deck.index != 2 {
		t.Fatalf("Deck next went to %d", a.deck.index)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.Key2)
	if a.deck.index != 1 {
		t.Fatalf("Deck previous went to %d", a.deck.index)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.Key1)
	if a.deck.index != 1 || !tt.HasText("could not play") {
		t.Fatalf("Deck play or pause index %d texts %q", a.deck.index, tt.Texts())
	}
	if a.router.Path() != "/explore" {
		t.Fatalf("deck shortcuts left the page for %s", a.router.Path())
	}
}
