package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSecondVoiceKeepsASavedZeroAndTheOldDefault(t *testing.T) {
	fresh, err := Parse([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if fresh.OctaveSemitones != 12 || !fresh.Compressor || fresh.CompRatio != 20 || fresh.CompAttack != 5 {
		t.Fatalf("defaults %+v", fresh)
	}
	saved, err := Parse([]byte(`{"octaveSemitones":0,"octaveFade":0.25,"compressor":false,"compRatio":4}`))
	if err != nil {
		t.Fatal(err)
	}
	if saved.OctaveSemitones != 0 || saved.OctaveFade != 0.25 || saved.Compressor || saved.CompRatio != 4 || saved.CompRelease != 50 {
		t.Fatalf("saved %+v", saved)
	}
}

func TestMeterColoursRunFromPurpleToGreen(t *testing.T) {
	fresh, err := Parse([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if fresh.RootNote != 0 || fresh.MeterLow == "" || fresh.MeterMid == "" || fresh.MeterHigh == "" {
		t.Fatalf("defaults %+v", fresh.MeterLow)
	}
	low, okL := ParseSeed(fresh.MeterLow)
	mid, okM := ParseSeed(fresh.MeterMid)
	high, okH := ParseSeed(fresh.MeterHigh)
	if !okL || !okM || !okH {
		t.Fatalf("colours %s %s %s", fresh.MeterLow, fresh.MeterMid, fresh.MeterHigh)
	}
	if lightness(low) >= lightness(mid) || lightness(mid) >= lightness(high) {
		t.Fatalf("the meter should lighten toward the peak: %v %v %v", low, mid, high)
	}
	if low.B <= low.G || low.B < 40 {
		t.Fatalf("the quiet end should be a blue purple, got %v", low)
	}
	if mid.G < mid.R || mid.B < mid.R {
		t.Fatalf("the middle should be blue-green, got %v", mid)
	}
	if high.G <= high.R || high.G <= high.B {
		t.Fatalf("the peak should be green, got %v", high)
	}
	saved, err := Parse([]byte(`{"meterLow":"nope","meterMid":"#14919b","rootNote":7}`))
	if err != nil {
		t.Fatal(err)
	}
	if saved.MeterLow != fresh.MeterLow || saved.MeterMid != "#14919b" || saved.RootNote != 7 {
		t.Fatalf("saved %+v", saved)
	}
	if bad, err := Parse([]byte(`{"rootNote":14}`)); err != nil || bad.RootNote != 0 {
		t.Fatalf("root %d %v", bad.RootNote, err)
	}
	if fresh.NoteDetection || !fresh.Meters || fresh.MeterFPS != 30 || fresh.BufferMS != 100 {
		t.Fatalf("detection defaults %+v", fresh)
	}
	off, err := Parse([]byte(`{"noteDetection":true,"meters":false,"meterFPS":15,"bufferMS":200}`))
	if err != nil || !off.NoteDetection || off.Meters || off.MeterFPS != 15 || off.BufferMS != 200 {
		t.Fatalf("saved sound options %+v %v", off, err)
	}
	if odd, err := Parse([]byte(`{"meterFPS":12,"bufferMS":80}`)); err != nil || odd.MeterFPS != 30 || odd.BufferMS != 100 {
		t.Fatalf("fps %d buffer %d %v", odd.MeterFPS, odd.BufferMS, err)
	}
}

func lightness(c ui.Color) int { return int(c.R) + int(c.G) + int(c.B) }

func TestMacLoadsLegacyDesktopSettingsWithoutTrayOrBanners(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"showTray":true,"notifyTrack":true,"closeToTray":true,"volume":42}`), 0o600); err != nil {
		t.Fatal(err)
	}
	want := runtime.GOOS != "darwin"
	for _, s := range []Settings{Defaults(), Load(path)} {
		if s.ShowTray != want || s.NotifyTrack != want {
			t.Fatalf("desktop options on %s: tray=%v, notifications=%v", runtime.GOOS, s.ShowTray, s.NotifyTrack)
		}
	}
	s := Load(path)
	if s.CloseToTray == nil || !*s.CloseToTray || s.Volume != 42 {
		t.Fatal("unrelated playback preferences changed")
	}
}

func TestWriterKeepsTheLastStateAndLoadRepairsIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	w := &Writer{Path: path}
	s := Defaults()
	s.Mode = "dark"
	s.DiscordPresence = true
	s.TrayMark = TrayMarkOMark
	w.Save(&s)
	s.Seed = "#d81b78"
	w.Save(&s)
	s.Seed = "not a colour" // a change after the last save is not written
	w.Wait()

	got := Load(path)
	if got.Mode != "dark" || got.Seed != "#d81b78" || !got.DiscordPresence || got.TrayMark != TrayMarkOMark {
		t.Errorf("loaded %+v", got)
	}

	// A file with values out of range comes back with the defaults for them,
	// and a field it lacks takes its default.
	if err := os.WriteFile(path, []byte(`{"volume":500,"seed":"red","cacheSongs":-1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, want := Load(path), Defaults()
	if got.Volume != want.Volume || got.Seed != want.Seed || got.CacheSongs != want.CacheSongs || got.TrayMark != want.TrayMark || !got.AutoPlay || got.DownloadFormat != DownloadMP3 {
		t.Errorf("repaired %+v", got)
	}
	if err := os.WriteFile(path, []byte(`{"trayMark":"unexpected"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Load(path).TrayMark; got != want.TrayMark {
		t.Errorf("invalid tray mark = %q, want default %q", got, want.TrayMark)
	}
}

func TestTargetBPMDefaultsOff(t *testing.T) {
	got, err := Parse([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.TargetBPMOn || got.TargetBPM != 0 {
		t.Fatalf("target = %v %v", got.TargetBPMOn, got.TargetBPM)
	}
	got, err = Parse([]byte(`{"targetBPMValue":2000}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.TargetBPM != 999 {
		t.Fatalf("clamped target = %v", got.TargetBPM)
	}
}

func TestDownloadFormatDefaultsToMP3(t *testing.T) {
	if got := NormalizeDownloadFormat(""); got != DownloadMP3 {
		t.Fatalf("empty format = %q", got)
	}
	if got := NormalizeDownloadFormat("wav"); got != DownloadMP3 {
		t.Fatalf("unknown format = %q", got)
	}
	if got := NormalizeDownloadFormat(DownloadFLAC); got != DownloadFLAC {
		t.Fatalf("flac = %q", got)
	}
}

func TestParseRejectsAFileStillBeingWritten(t *testing.T) {
	if _, err := Parse([]byte(`{"seed":`)); err == nil {
		t.Fatal("Parse accepted a half-written file")
	}
}

func TestClampKeyRepeatAndSpeedStep(t *testing.T) {
	if ClampKeyRepeat(0) != DefaultKeyRepeat || ClampKeyRepeat(5) != MinKeyRepeat || ClampKeyRepeat(1000) != MaxKeyRepeat {
		t.Fatalf("repeat %d %d %d", ClampKeyRepeat(0), ClampKeyRepeat(5), ClampKeyRepeat(1000))
	}
	if ClampSpeedStep(0) != DefaultSpeedStep || ClampSpeedStep(0.0001) != MinSpeedStep || ClampSpeedStep(2) != MaxSpeedStep {
		t.Fatalf("step %v %v %v", ClampSpeedStep(0), ClampSpeedStep(0.0001), ClampSpeedStep(2))
	}
	got, err := Parse([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.KeyRepeatMS != DefaultKeyRepeat || got.SpeedStep != DefaultSpeedStep {
		t.Fatalf("missing settings became %d and %v", got.KeyRepeatMS, got.SpeedStep)
	}
}

func TestClampSpeedFineKeepsCtrlDragInRange(t *testing.T) {
	for _, tc := range []struct{ in, want float64 }{
		{0, DefaultSpeedFine},
		{-1, DefaultSpeedFine},
		{0.01, MinSpeedFine},
		{0.25, 0.25},
		{2, MaxSpeedFine},
	} {
		if got := ClampSpeedFine(tc.in); got != tc.want {
			t.Errorf("ClampSpeedFine(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestClampZoomKeepsTheInterfaceReadable(t *testing.T) {
	for _, tc := range []struct{ in, want int }{
		{0, DefaultZoom}, // a settings file from before the field
		{50, MinZoom},
		{120, 120},
		{500, MaxZoom},
	} {
		if got := ClampZoom(tc.in); got != tc.want {
			t.Errorf("ClampZoom(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}

	// A file's zoom comes back within the range, and one without the field
	// takes the default.
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"zoom":900}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Load(path).Zoom; got != MaxZoom {
		t.Errorf("loaded zoom = %d, want %d", got, MaxZoom)
	}
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Load(path).Zoom; got != DefaultZoom {
		t.Errorf("zoom of a file without one = %d, want %d", got, DefaultZoom)
	}
}

func TestRememberKeepsRecentSearchesUniqueAndBounded(t *testing.T) {
	var s Settings
	for _, q := range []string{"a", "b", "A", "c", "d", "e", "f", "g", "h", "i"} {
		s.Remember(q)
	}
	if len(s.Recent) != maxRecent || s.Recent[0] != "i" {
		t.Errorf("recent = %v", s.Recent)
	}
	s.Forget("i")
	if s.Recent[0] != "h" {
		t.Errorf("forget left %v", s.Recent)
	}
}

func TestParseColorsReadsMatugenOutputAndRefusesTypos(t *testing.T) {
	// A trimmed colors.json as matugen writes it from the README's template.
	colors, err := ParseColors([]byte(`{
  "light": {"primary": "#006a60", "on_primary": "#ffffff", "surface_container_high": "#e4e9e6"},
  "dark": {"primary": "#82d5c8", "inverse_primary": "#006a60"}
}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := SeedHex(colors.Light["primary"]); got != "#006a60" {
		t.Errorf("light primary = %s", got)
	}
	if got := SeedHex(colors.Dark["inverse_primary"]); got != "#006a60" {
		t.Errorf("dark inverse_primary = %s", got)
	}
	if len(colors.Light) != 3 || len(colors.Dark) != 2 {
		t.Errorf("roles read: %d light, %d dark", len(colors.Light), len(colors.Dark))
	}

	for name, file := range map[string]string{
		"unknown role": `{"dark": {"primry": "#006a60"}}`,
		"bad colour":   `{"light": {"primary": "teal"}}`,
		"cut off":      `{"light": {"primary": "#00`,
		"no colours":   `{"light": {}, "dusk": {"primary": "#006a60"}}`,
	} {
		if _, err := ParseColors([]byte(file)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
