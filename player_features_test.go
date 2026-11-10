package main

import (
	"context"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/artwork"
	"github.com/elianiva/meiro/internal/bpm"
	"github.com/elianiva/meiro/internal/history"
	"github.com/elianiva/meiro/internal/playstate"
	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/youtube"
)

func TestGlobalShortcutCheckbox(t *testing.T) {
	a := newTestApp(t)
	a.saver.Path = filepath.Join(t.TempDir(), "settings.json")
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 5400)
	tt.Frame()
	if !tt.HasText("Global Shuffle") || !tt.HasText("Global Bring Meiro forward") {
		t.Fatal("a shortcut is missing its global switch")
	}
	if err := tt.Click("Global Play or pause"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.GlobalKeys["playPause"] {
		t.Fatalf("global keys = %v", a.settings.GlobalKeys)
	}
	a.saver.Wait()
	if got := settings.Load(a.saver.Path).GlobalKeys["playPause"]; !got {
		t.Fatal("the global shortcut was not saved")
	}
	if err := tt.Click("Global Play or pause"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.GlobalKeys["playPause"] {
		t.Fatal("the checkbox did not turn the global shortcut off")
	}
}

func TestBPMDetectionSwitch(t *testing.T) {
	a := newTestApp(t)
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 4400)
	tt.Frame()
	if a.settings.BPMDetection {
		t.Fatal("BPM detection starts on")
	}
	if err := tt.Click("BPM detection on"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.BPMDetection {
		t.Fatal("the switch did not turn BPM detection on")
	}
}

func TestMeasureJumpsAndTicksSeek(t *testing.T) {
	a := newTestApp(t)
	a.current = tracks("song")[0]
	a.total = 8 * time.Second
	a.settings.BPMDetection = true
	a.beats = beatState{
		id: "song", ok: true, done: true,
		grid: bpm.Grid{BPM: 120, Beat: 500 * time.Millisecond, Measure: 2 * time.Second},
	}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	if _, ok := tt.Find("Measure starts"); !ok {
		t.Fatal("the seek bar has no measure marks")
	}
	if err := tt.Click("1×"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, label := range []string{
		"Jump forward 1 measure", "Jump forward 1/2 measure", "Jump forward 1/4 measure",
		"Jump forward 1/8 measure", "Jump forward 2 measures", "Jump forward 4 measures",
		"Jump forward 8 measures", "Jump back 1 measure", "Jump back 1/2 measure",
		"Jump back 1/4 measure", "Jump back 1/8 measure", "Jump back 2 measures",
		"Jump back 4 measures", "Jump back 8 measures",
	} {
		box, ok := tt.Find(label)
		if !ok || box.Y < 0 || box.Y+box.H > 700 || box.X < 0 || box.X+box.W > 1000 {
			t.Errorf("%s at %v, found %v", label, box, ok)
		}
	}
	if err := tt.Click("Jump forward 1 measure"); err != nil {
		t.Fatalf("no measure jump: %v in %q", err, tt.Texts())
	}
	if a.seekTarget != 2*time.Second {
		t.Fatalf("forward jump landed at %v, want 2s", a.seekTarget)
	}
	if err := tt.Click("Snap to measures"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.MeasureSnap {
		t.Fatal("the switch did not snap jumps to the measure grid")
	}
	if err := tt.Click("Measure starts"); err != nil {
		t.Fatal(err)
	}
	if a.seekTarget != 4*time.Second {
		t.Fatalf("clicking the marks landed at %v, want 4s", a.seekTarget)
	}
	if !tt.HasText("120 · 120 BPM") {
		t.Fatalf("tempo readout = %q", tt.Texts())
	}
	if err := a.player.SetSpeed(context.Background(), 1.5); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("120 · 180 BPM") {
		t.Fatalf("adjusted tempo readout = %q", tt.Texts())
	}
}

func TestEpisodeHasNoMeasureGrid(t *testing.T) {
	a := newTestApp(t)
	a.current = tracks("ep")[0]
	a.current.Kind = youtube.KindEpisode
	a.settings.BPMDetection = true
	a.beats = beatState{id: "ep", ok: true, grid: bpm.Grid{Measure: time.Second}}
	if _, ok := a.currentGrid(); ok {
		t.Fatal("an episode used a measure grid")
	}
}

func TestPlaybackHistoryQueuesTheRecordedTrack(t *testing.T) {
	a := newTestApp(t)
	a.queue.restore(playstate.State{Items: tracks("a", "b"), Index: 0, RecStart: -1})
	a.current = a.queue.current()
	a.history = []history.Entry{{VideoID: "old-1", Title: "Old Song", Artist: "Someone"}}
	a.historyLoaded = true
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	if err := tt.Click("Playback history"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.RightClick("Old Song"); err != nil {
		t.Fatalf("no history row: %v in %q", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("Add Next"); err != nil {
		t.Fatalf("no Add Next: %v in %q", err, tt.Texts())
	}
	if a.queue.at(1).VideoID != "old-1" {
		t.Fatalf("next is %s, want old-1", a.queue.at(1).VideoID)
	}
	// The "will play next" toast sits on this menu's second row.
	tt.Advance(5 * time.Second)
	if err := tt.RightClick("Old Song"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Add to Queue"); err != nil {
		t.Fatalf("no Add to Queue: %v in %q", err, tt.Texts())
	}
	if got := a.queue.at(a.queue.len() - 1).VideoID; got != "old-1" {
		t.Fatalf("end of the queue is %s, want old-1", got)
	}
}

func TestHistoryPageQueuesTheRecordedTrack(t *testing.T) {
	a := newTestApp(t)
	a.queue.restore(playstate.State{Items: tracks("a", "b"), Index: 0, RecStart: -1})
	a.current = a.queue.current()
	a.historyLoaded = true
	a.history = []history.Entry{{
		VideoID: "old-1", Title: "Old Song", Artist: "Someone",
		PlayedAt: time.Date(2026, 6, 1, 15, 0, 0, 0, time.Local),
	}}
	a.navigate(routeHistory)
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	if err := tt.RightClick("Old Song"); err != nil {
		t.Fatalf("no history row: %v in %q", err, tt.Texts())
	}
	tt.Frame()
	if err := tt.Click("Add Next"); err != nil {
		t.Fatalf("no Add Next: %v in %q", err, tt.Texts())
	}
	if a.queue.at(1).VideoID != "old-1" {
		t.Fatalf("next is %s, want old-1", a.queue.at(1).VideoID)
	}
}

func TestDownloadFormatDefaultsToMP3(t *testing.T) {
	a := newTestApp(t)
	a.saver.Path = filepath.Join(t.TempDir(), "settings.json")
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 1600)
	tt.Frame()
	if err := tt.Click("Search settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("mp3")
	tt.Frame()
	if err := tt.Click("M4A"); err != nil {
		t.Fatalf("no format choice: %v in %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settings.DownloadFormat != settings.DownloadM4A {
		t.Fatalf("format = %q", a.settings.DownloadFormat)
	}
	a.saver.Wait()
	if got := settings.Load(a.saver.Path).DownloadFormat; got != settings.DownloadM4A {
		t.Fatalf("saved format = %q", got)
	}
}

func TestTargetBPMSetsTheSpeedUntilTheSliderMoves(t *testing.T) {
	a := newTestApp(t)
	a.current = tracks("song")[0]
	a.settings.BPMDetection = true
	a.beats = beatState{id: "song", ok: true, done: true, grid: bpm.Grid{BPM: 100}}
	a.settings.TargetBPM = 150
	a.applyTargetBPM()
	if got := a.speedFor(a.current); got != 1 {
		t.Fatalf("with the target off the speed is %v", got)
	}
	a.settings.TargetBPM = 0

	tt := ui.NewTester(a.view, 1180, 1000)
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	if err := tt.Click("1×"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Target BPM"); err != nil {
		t.Fatalf("no target tempo: %v in %q", err, tt.Texts())
	}
	tt.Type("150")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.settings.TargetBPM != 150 || a.speedFor(a.current) != 1 {
		t.Fatalf("after typing, target %v speed %v", a.settings.TargetBPM, a.speedFor(a.current))
	}
	if err := tt.Click("Target BPM on"); err != nil {
		t.Fatalf("no target switch: %v in %q", err, tt.Texts())
	}
	tt.Frame()
	if !a.settings.TargetBPMOn || a.speedFor(a.current) != 1.5 {
		t.Fatalf("target on = %v, speed = %v, want 1.5×", a.settings.TargetBPMOn, a.speedFor(a.current))
	}

	a.setSpeedFromSlider(1.2346)
	if got := a.speedFor(a.current); got != 1.235 {
		t.Fatalf("slider speed = %v, want 1.235×", got)
	}
	a.applyTargetBPM()
	if got := a.speedFor(a.current); got != 1.235 {
		t.Fatalf("after the slider moved, speed = %v, want it left at 1.235×", got)
	}

	a.enterTrack(tracks("next")[0], true)
	a.settings.BPMDetection = true
	a.beats = beatState{id: "next", ok: true, done: true, grid: bpm.Grid{BPM: 120}}
	a.applyTargetBPM()
	if got := a.speedFor(a.current); got != 1.25 {
		t.Fatalf("the next track plays at %v×, want 1.25×", got)
	}
}

func TestBringMeiroForwardDoesNotLeaveHome(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.view, 800, 600)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Alt|ui.Shift, ui.KeyM)
	if a.router.Path() != "/home" {
		t.Fatalf("bring forward opened %s", a.router.Path())
	}
}

func TestQuickOptionsSkipsHomeAndExploreArt(t *testing.T) {
	a := newTestApp(t)
	on := &countArt{}
	a.thumbs.Close()
	a.thumbs = artwork.New(&http.Client{Transport: on}, func() {})
	a.router.Push("/home")
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetTitleBar(ui.TitleBar{Height: 32, Right: 140})
	tt.Frame()
	if !tt.HasText("Quick picks") {
		t.Fatalf("home = %q", tt.Texts())
	}
	waitArt(t, on, true)
	if err := tt.Click("Quick options"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Show Art (Turn Off For Performance) [X]"); err != nil {
		t.Fatalf("menu: %v texts %q", err, tt.Texts())
	}
	if a.settings.ShowArt {
		t.Fatal("show art stayed on")
	}
	off := &countArt{}
	a.thumbs.Close()
	a.thumbs = artwork.New(&http.Client{Transport: off}, func() {})
	a.router.Push("/home")
	tt.Frame()
	a.router.Push("/explore")
	tt.Frame()
	if !tt.HasText("Moods") || !tt.HasText("Night Drive") {
		t.Fatalf("explore = %q", tt.Texts())
	}
	waitArt(t, off, false)
	if err := tt.Click("Quick options"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Show Art (Turn Off For Performance) [ ]") {
		t.Fatalf("menu = %q", tt.Texts())
	}
	a.settings.ShowArt = true
	again := &countArt{}
	a.thumbs.Close()
	a.thumbs = artwork.New(&http.Client{Transport: again}, func() {})
	a.router.Push("/home")
	tt.Frame()
	if !tt.HasText("Ambient One") {
		t.Fatalf("home = %q", tt.Texts())
	}
	waitArt(t, again, true)
	a.router.Push("/album/MPREb_test")
	tt.Frame()
	if !tt.HasText("Album Track One") {
		t.Fatalf("album = %q", tt.Texts())
	}
}

type countArt struct{ n atomic.Int32 }

func (c *countArt) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return noArtwork{}.RoundTrip(r)
}

func waitArt(t *testing.T, c *countArt, want bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if (c.n.Load() > 0) == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	if want {
		t.Fatal("the page did not ask for a picture")
	}
	t.Fatalf("the page asked for %d pictures", c.n.Load())
}

func TestDownloadButtonSavesTheCurrentSong(t *testing.T) {
	a := newTestApp(t)
	a.openDownloads(t.TempDir())
	a.current = tracks("song")[0]
	a.current.Title = "Saved Song"
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	if err := tt.Click("Download"); err != nil {
		t.Fatalf("no download button: %v in %q", err, tt.Texts())
	}
	if !tt.HasText("Saved Song") {
		t.Fatalf("the download was not reported: %q", tt.Texts())
	}
}
