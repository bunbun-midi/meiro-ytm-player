package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNoteReadoutSitsUnderTheMeters(t *testing.T) {
	a, _ := playbackApp(t)
	a.settings.NoteDetection = true
	tt := ui.NewTester(a.view, 1280, 1800)
	tt.Frame()
	if err := tt.Click("Playback"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	level, ok := tt.Find("Level")
	spectrum, okSpectrum := tt.Find("Spectrum")
	if !ok || !okSpectrum {
		t.Fatalf("meters missing: %q", tt.Texts())
	}
	if level.X >= spectrum.X {
		t.Fatalf("level at %v is not left of the spectrum at %v", level.X, spectrum.X)
	}
	for _, text := range []string{"Root", "Root note", "Bass", "Mid", "High", "Pitch classes"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in %q", text, tt.Texts())
		}
	}
	if _, ok := tt.Find("C"); !ok {
		t.Fatalf("the root does not read C: %q", tt.Texts())
	}
	box, ok := tt.Find("Root note")
	if !ok {
		t.Fatal("no root control")
	}
	x, y := box.X+box.W/2, box.Y+box.H/2
	tt.Wheel(x, y, 0, -40)
	tt.Frame()
	if a.settings.RootNote != 1 {
		t.Fatalf("a wheel up left the root at %d", a.settings.RootNote)
	}
	if _, ok := tt.Find("C#"); !ok {
		t.Fatalf("the root does not read C#: %q", tt.Texts())
	}
	box, ok = tt.Find("Root note")
	if !ok {
		t.Fatal("the root control disappeared")
	}
	x, y = box.X+box.W/2, box.Y+box.H/2
	tt.Press(x, y)
	tt.Move(x, y+24)
	tt.Frame()
	tt.Release(x, y+24)
	tt.Frame()
	if a.settings.RootNote != 0 {
		t.Fatalf("a drag down left the root at %d", a.settings.RootNote)
	}
	box, ok = tt.Find("Root note")
	if !ok {
		t.Fatal("the root control disappeared after the drag")
	}
	x, y = box.X+box.W/2, box.Y+box.H/2
	tt.Wheel(x, y, 0, 40)
	tt.Frame()
	if a.settings.RootNote != 11 {
		t.Fatalf("a wheel down left the root at %d, want B", a.settings.RootNote)
	}
	if _, ok := tt.Find("B"); !ok {
		t.Fatalf("the root does not read B: %q", tt.Texts())
	}
	if dashesBetween(tt.Texts(), "Bass", "Mid") < 5 {
		t.Fatalf("a tone column is missing its note letter: %q", tt.Texts())
	}
	if a.rootHeld != a.current.VideoID {
		t.Fatalf("dragging the root did not keep it for this song")
	}
}

func TestMetersAndNotesCanBeHidden(t *testing.T) {
	a, _ := playbackApp(t)
	a.settings.NoteDetection = true
	a.settings.Meters = false
	tt := ui.NewTester(a.view, 1280, 1800)
	tt.Frame()
	if err := tt.Click("Playback"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Level") || tt.HasText("Spectrum") {
		t.Fatalf("the meters are still shown: %q", tt.Texts())
	}
	if !tt.HasText("Root note") || !tt.HasText("Pitch classes") {
		t.Fatalf("the notes were hidden with the meters: %q", tt.Texts())
	}
	a.settings.Meters = true
	a.settings.NoteDetection = false
	tt.Frame()
	if !tt.HasText("Level") || !tt.HasText("Spectrum") {
		t.Fatalf("the meters were hidden with the notes: %q", tt.Texts())
	}
	if tt.HasText("Root note") || tt.HasText("Pitch classes") {
		t.Fatalf("the notes are still shown: %q", tt.Texts())
	}
}

func TestBassBoostIsInThePlaybackPanel(t *testing.T) {
	a, _ := playbackApp(t)
	tt := ui.NewTester(a.view, 1280, 1800)
	tt.Frame()
	if err := tt.Click("Playback"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Dynamic bass boost on"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.BassBoostOn {
		t.Fatal("the playback panel did not turn the bass boost on")
	}
}

func TestNoteDetectionAndMeterRateAreInSoundSettings(t *testing.T) {
	a := newTestApp(t)
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 4400)
	tt.Frame()
	for _, text := range []string{"Playback buffer", "50 ms", "100 ms", "150 ms", "200 ms", "Note detection on", "Meters on", "15 fps", "30 fps", "60 fps"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in %q", text, tt.Texts())
		}
	}
	if a.settings.NoteDetection {
		t.Fatal("note detection starts on")
	}
	if a.settings.BufferMS != 100 {
		t.Fatalf("buffer %d", a.settings.BufferMS)
	}
	if err := tt.Click("Note detection on"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.NoteDetection {
		t.Fatal("note detection stayed off")
	}
	if err := tt.Click("200 ms"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.BufferMS != 200 {
		t.Fatalf("buffer %d", a.settings.BufferMS)
	}
	if err := tt.Click("Meters on"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.Meters {
		t.Fatal("the meters stayed on")
	}
	if err := tt.Click("15 fps"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.MeterFPS != 15 {
		t.Fatalf("meter rate %d", a.settings.MeterFPS)
	}
}

func dashesBetween(texts []string, from, to string) int {
	start, end := -1, -1
	for i, text := range texts {
		if start < 0 && text == from {
			start = i
		}
		if start >= 0 && text == to {
			end = i
			break
		}
	}
	if start < 0 || end < 0 {
		return 0
	}
	n := 0
	for _, text := range texts[start+1 : end] {
		if text == "—" {
			n++
		}
	}
	return n
}

func TestMeterColoursAreInSoundSettings(t *testing.T) {
	a := newTestApp(t)
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 4400)
	tt.Frame()
	for _, text := range []string{"Level meter", "Meter low", "Meter mid", "Meter high", "Meter low hue"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in %q", text, tt.Texts())
		}
	}
}
