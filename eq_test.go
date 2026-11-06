package main

import (
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/player"
)

// TestTheSoundCardSwitchAndPreset drives the equaliser the way a user does:
// the switch turns it on, and a preset writes its bands and sends them to
// the player.
func TestTheSoundCardSwitchAndPreset(t *testing.T) {
	a := newTestApp(t)
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 4400)
	tt.Frame()

	// The preset sits under the switch, and disabled presets ignore clicks,
	// so the switch goes first.
	if err := tt.Click("Equaliser on"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.EQOn {
		t.Fatal("the equaliser switch did not turn the equaliser on")
	}

	var rock []float64
	for _, preset := range eqPresets {
		if preset.name == "Rock" {
			rock = preset.bands
		}
	}
	if err := tt.Click("Rock"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !slices.Equal(a.settings.EQBands, rock) {
		t.Errorf("bands = %v, want the Rock preset %v", a.settings.EQBands, rock)
	}
	if !slices.Equal(a.eqApplied[:], rock) {
		t.Errorf("eqApplied = %v, want the Rock preset %v", a.eqApplied, rock)
	}

	// Switching the equaliser off sends nil, which the settings keep and the
	// player clears (covered in the player package too).
	if err := tt.Click("Equaliser on"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.EQOn {
		t.Error("the equaliser switch did not turn the equaliser off")
	}
	if got := a.eqBands(); got != nil {
		t.Errorf("eqBands with the equaliser off = %v, want nil", got)
	}
}

// TestCrossfadeSwitchAndSliderReachThePlayerAndSurviveARestart drives the
// Playback card the way a user does, and reads back what the player holds and
// what the next run loads.
func TestCrossfadeSwitchAndSliderReachThePlayerAndSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a := newTestApp(t)
	a.saver.Path = path
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 4400)
	tt.Frame()
	if got := a.player.Crossfade(); got != 0 {
		t.Fatalf("crossfade starts at %v, want off", got)
	}

	if err := tt.Click("Crossfade on"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if want := settings.DefaultCrossfade * time.Second; a.player.Crossfade() != want {
		t.Errorf("switching it on gave the player %v, want the default %v", a.player.Crossfade(), want)
	}

	// The middle of the slider is about the middle of its range.
	if err := tt.Click("Crossfade duration"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	seconds := a.settings.CrossfadeSeconds
	if seconds <= settings.DefaultCrossfade || seconds >= settings.MaxCrossfade || a.player.Crossfade() != time.Duration(seconds)*time.Second {
		t.Errorf("the slider set %d s, and the player holds %v", seconds, a.player.Crossfade())
	}

	a.saver.Save(&a.settings)
	a.saver.Wait()
	restarted := newTestApp(t)
	restarted.settings = settings.Load(path)
	restarted.applyCrossfade()
	if restarted.player.Crossfade() != time.Duration(seconds)*time.Second {
		t.Errorf("after a restart the player holds %v, want %d s", restarted.player.Crossfade(), seconds)
	}

	if err := tt.Click("Crossfade on"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.player.Crossfade() != 0 || a.settings.CrossfadeSeconds != seconds {
		t.Errorf("switching it off left the player at %v and the length at %d s; want 0 and %d s kept", a.player.Crossfade(), a.settings.CrossfadeSeconds, seconds)
	}
}

func TestCtrlDragFactorSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a := newTestApp(t)
	a.saver.Path = path
	if settings.ClampSpeedFine(a.settings.SpeedFine) != settings.DefaultSpeedFine {
		t.Fatalf("factor starts at %v, want %v", a.settings.SpeedFine, settings.DefaultSpeedFine)
	}
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 4400)
	tt.Frame()
	slider, ok := tt.Find("Ctrl-drag speed")
	if !ok {
		t.Fatalf("no Ctrl-drag slider in %q", tt.Texts())
	}
	tt.ClickAt(slider.X+slider.W-16, slider.Y+slider.H/2)
	tt.Frame()
	if a.settings.SpeedFine < 0.8 || a.settings.SpeedFine > settings.MaxSpeedFine {
		t.Fatalf("the slider set %v, want the fast end of the factor", a.settings.SpeedFine)
	}
	if !tt.HasText(strconv.FormatFloat(a.settings.SpeedFine, 'f', 2, 64) + "×") {
		t.Fatalf("the factor is not shown: %q", tt.Texts())
	}
	a.saver.Save(&a.settings)
	a.saver.Wait()
	restarted := newTestApp(t)
	restarted.settings = settings.Load(path)
	if restarted.settings.SpeedFine != a.settings.SpeedFine {
		t.Fatalf("after a restart the factor is %v, want %v", restarted.settings.SpeedFine, a.settings.SpeedFine)
	}
}

func TestTimeStretchSetting(t *testing.T) {
	a := newTestApp(t)
	if a.player.Stretch() != player.StretchBungee {
		t.Fatalf("stretch = %v, want Bungee", a.player.Stretch())
	}
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1000, 900)
	tt.Frame()
	if err := tt.Click("Search settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("bungee")
	tt.Frame()
	for i := 0; i < 20; i++ {
		r, ok := tt.Find("Phase vocoder")
		if ok && r.H >= 20 && r.Y >= 8 && r.Y+r.H <= 890 {
			break
		}
		dy := float32(250)
		if ok && r.Y > 0 {
			dy = 80
		}
		tt.Scroll(500, 400, 0, dy)
		tt.Frame()
	}
	if err := tt.Click("Phase vocoder"); err != nil {
		t.Fatalf("%v in %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settings.TimeStretch != settings.TimeStretchPhaseVocoder || a.player.Stretch() != player.StretchPhaseVocoder {
		t.Fatalf("setting %q, player %v", a.settings.TimeStretch, a.player.Stretch())
	}
	if err := tt.Click("Overlap-add"); err != nil {
		t.Fatalf("%v in %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settings.TimeStretch != settings.TimeStretchOverlapAdd || a.player.Stretch() != player.StretchOverlapAdd {
		t.Fatalf("setting %q, player %v", a.settings.TimeStretch, a.player.Stretch())
	}
	if err := tt.Click("Bungee"); err != nil {
		t.Fatalf("%v in %q", err, tt.Texts())
	}
	tt.Frame()
	if a.settings.TimeStretch != "" || a.player.Stretch() != player.StretchBungee {
		t.Fatalf("setting %q, player %v", a.settings.TimeStretch, a.player.Stretch())
	}
}
