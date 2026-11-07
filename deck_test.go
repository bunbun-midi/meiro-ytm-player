package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/keymap"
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
	dragRow(tt, bar.X+20, bar.Y+bar.H/2, bar.X+70, bar.Y+bar.H/2)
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
