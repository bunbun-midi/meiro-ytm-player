package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNoteReadoutSitsUnderTheMeters(t *testing.T) {
	a, _ := playbackApp(t)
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
