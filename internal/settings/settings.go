// Package settings is what the user chose, kept between runs.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/elianiva/meiro/internal/audio"
	"github.com/elianiva/meiro/internal/fsutil"
	"github.com/elianiva/meiro/internal/history"
	"github.com/elianiva/meiro/m3"
)

// Settings is what the user chose. The zero value is not the defaults; use
// Defaults or Load.
type Settings struct {
	// Seed is the colour the theme grows from, as "#rrggbb".
	Seed string `json:"seed"`
	// Mode is "system", "light" or "dark".
	Mode string `json:"mode"`
	// Style is how the seed is spent: see m3.Style.
	Style int `json:"style"`
	// Dynamic takes the seed from the artwork of the track playing.
	Dynamic bool `json:"dynamic"`
	// Matugen takes the colours from colors.json, which matugen writes, in
	// place of the seed. Dynamic and Matugen are never both on.
	Matugen bool `json:"matugen,omitempty"`
	// RailExpanded keeps the queue open beside the navigation rail. The rail
	// itself stays at its compact width.
	RailExpanded bool `json:"railExpanded"`
	// SideQueueWidth is that queue's width, in DIPs. 0 is the usual width.
	SideQueueWidth float64 `json:"sideQueueWidth,omitempty"`
	// Zoom is how large the interface is, as a percentage: 100 shows it at
	// its own size.
	Zoom int `json:"zoom,omitempty"`
	// Volume is the player's, from 0 to 100.
	Volume float64 `json:"volume"`
	// LogVolume makes the volume slider follow a logarithmic curve, with finer
	// steps at low volumes. Off keeps the slider linear.
	LogVolume bool `json:"logVolume,omitempty"`
	// OutputDevice is the Windows playback endpoint, or empty to follow the
	// device Windows is using.
	OutputDevice string `json:"outputDevice,omitempty"`
	// AutoPlay adds YouTube Music's generated queue after the selected tracks.
	AutoPlay bool `json:"autoPlay"`
	// AutoSkipDisliked skips tracks known to have a thumbs-down.
	AutoSkipDisliked bool `json:"autoSkipDisliked,omitempty"`
	// NormalizeLoudness applies YouTube's per-track loudness correction when signed in.
	NormalizeLoudness bool `json:"normalizeLoudness"`
	// CacheSongs is how many recently played audio files to keep on disk.
	CacheSongs int `json:"cacheSongs"`
	// CacheDirectory is the parent folder for the app-managed audio cache.
	CacheDirectory string `json:"cacheDirectory,omitempty"`
	// Recent holds the searches submitted, newest first.
	Recent []string `json:"recent,omitempty"`
	// Channel is the signed-in account's channel to act as, or empty for the
	// account's default one.
	Channel string `json:"channel,omitempty"`
	// SignInSource is the browser the session was imported from, or empty for
	// one that was pasted. YouTube retires the cookie of a browser session as
	// the browser goes on using it, so this is where the session is read again
	// when YouTube stops accepting the saved one.
	SignInSource string `json:"signInSource,omitempty"`
	// StaticLyrics shows lyrics as plain text even when a track has them timed.
	StaticLyrics bool `json:"staticLyrics,omitempty"`
	// NotifyTrack shows a desktop notification when a new track starts,
	// except on macOS, where playback is presented by the notch or menu bar.
	NotifyTrack bool `json:"notifyTrack"`
	// GlobalShortcut plays or pauses from anywhere with
	// CmdOrCtrl+Shift+Space.
	GlobalShortcut bool `json:"globalShortcut"`
	// ShowTray keeps an icon with transport controls on platforms with a tray.
	// On macOS the menu bar follows ShowNotch and display availability instead.
	ShowTray bool `json:"showTray"`
	// ShowNotch prefers the compact player around a MacBook's camera housing;
	// macOS uses the menu bar mini player when it is off or no notch is available.
	ShowNotch bool `json:"showNotch"`
	// ShowArt draws album art on Home and Explore. Off, those pages keep
	// their tiles and skip the pictures.
	ShowArt bool `json:"showArt"`
	// TrayMark is the menu bar icon style on macOS and Linux.
	TrayMark TrayMark `json:"trayMark"`
	// DiscordPresence shares the current track with the running Discord client.
	DiscordPresence bool `json:"discordPresence,omitempty"`
	// CloseToTray hides the window instead of quitting when the user closes
	// it. macOS reopens from the Dock, notch or menu bar; other platforms keep
	// a tray icon.
	// Empty means the user has not chosen yet, so closing asks.
	CloseToTray *bool `json:"closeToTray,omitempty"`
	// OpenAtLogin starts Meiro when the user logs in.
	OpenAtLogin bool `json:"openAtLogin"`
	// LastFMUser is the Last.fm account plays are scrobbled to, or empty when
	// none is connected. Its session key is not kept here: see
	// secretfile.File.
	LastFMUser string `json:"lastfmUser,omitempty"`
	// LastFMPaused keeps the account connected and stops scrobbling.
	LastFMPaused bool `json:"lastfmPaused,omitempty"`
	// Shortcuts holds the keyboard shortcuts the user changed, by action ID
	// (see package keymap), written as "Shift+Cmd+K". An action not listed
	// keeps its default.
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
	// EQOn enables the equaliser's bands.
	EQOn bool `json:"eqOn"`
	// BassBoostOn raises the loudest low notes, and BassDB is how many dB
	// that raise may reach. 0 is none.
	BassBoostOn bool    `json:"bassBoost,omitempty"`
	BassDB      float64 `json:"bassBoostDB"`
	// EQBands holds each band's gain in dB, low to high, one per the player's
	// equaliser frequencies.
	EQBands []float64 `json:"eqBands,omitempty"`
	// Crossfade fades the end of a track into the start of the next, for
	// CrossfadeSeconds.
	Crossfade        bool `json:"crossfade,omitempty"`
	CrossfadeSeconds int  `json:"crossfadeSeconds,omitempty"`
	// PodcastSpeed is how fast podcast episodes play, and MusicSpeed how fast
	// everything else does, 1 or 0 for their own pace. PodcastPitch and
	// MusicPitch are how many semitones sharp each plays, 0 for the key
	// it was recorded in.
	PodcastSpeed float64 `json:"podcastSpeed,omitempty"`
	MusicSpeed   float64 `json:"musicSpeed,omitempty"`
	PodcastPitch float64 `json:"podcastPitch,omitempty"`
	MusicPitch   float64 `json:"musicPitch,omitempty"`
	// HistoryLimit is how many plays are kept. 0 means the default.
	HistoryLimit int `json:"historyLimit,omitempty"`
	// TimeStretch is how the speed slider stretches time: "Bungee",
	// "Phase vocoder" or "Overlap-add". Empty means Bungee.
	TimeStretch string `json:"timeStretch,omitempty"`
	// SpeedFine is how far a Ctrl-drag moves the speed slider compared with
	// a normal drag. 0 means the default.
	SpeedFine float64 `json:"speedFine,omitempty"`
	// KeyRepeatMS is how often a held volume or speed shortcut repeats, in
	// milliseconds. 0 means the default.
	KeyRepeatMS int `json:"keyRepeatMS,omitempty"`
	// SpeedStep is how much a speed shortcut moves the playback speed.
	// 0 means the default.
	SpeedStep float64 `json:"speedStep,omitempty"`
	// GlobalKeys names shortcuts that keep working while another app is
	// focused, by action ID. Missing means the shortcut stays inside Meiro.
	GlobalKeys map[string]bool `json:"globalKeys,omitempty"`
	// BPMDetection finds a track's tempo and marks its measures. Off until
	// the listener turns it on.
	BPMDetection bool `json:"bpmDetection,omitempty"`
	// DownloadDir is where saved songs go. Empty keeps them in the app's
	// own Downloads folder.
	DownloadDir string `json:"downloadDir,omitempty"`
	// DownloadFormat is the audio a download is saved as: mp3, m4a, opus,
	// flac, or original. Empty means MP3.
	DownloadFormat string `json:"downloadFormat,omitempty"`
	// MeasureSnap makes the measure-jump buttons land on the measure grid.
	// Off, they add the measure's time to the current position.
	MeasureSnap bool `json:"measureSnap,omitempty"`
	// SeekFade fades the audio out and back in across a seek. Off, a seek
	// cuts at the zero crossings nearest the current time and the landing.
	SeekFade bool `json:"seekFade,omitempty"`
	// MeterLow, MeterMid and MeterHigh colour the peak meter from the quiet
	// end to the loudest peak, as "#rrggbb". RootNote is the pitch class the
	// listener calls the root, 0 for C.
	MeterLow  string `json:"meterLow,omitempty"`
	MeterMid  string `json:"meterMid,omitempty"`
	MeterHigh string `json:"meterHigh,omitempty"`
	RootNote  int    `json:"rootNote,omitempty"`
	// NoteDetection names the bass, middle and high notes and estimates a
	// song's key when it starts. It is off until turned on. Meters draws
	// the spectrum and the level meter and runs until turned off. MeterFPS
	// is how often they draw: 15, 30 or 60. 0 means 30.
	NoteDetection bool `json:"noteDetection"`
	Meters        bool `json:"meters"`
	MeterFPS      int  `json:"meterFPS,omitempty"`
	// BufferMS is how much audio the playback device keeps ready, in
	// milliseconds: 50, 100, 150 or 200. 0 means 100. A larger buffer
	// hides a late mix and answers a little later.
	BufferMS int `json:"bufferMS,omitempty"`
	// WaveformPlaced is a waveform panel the listener has dragged.
	// WaveformX and WaveformY are where its top left sits, in DIPs.
	WaveformPlaced bool    `json:"waveformPlaced,omitempty"`
	WaveformX      float64 `json:"waveformX,omitempty"`
	WaveformY      float64 `json:"waveformY,omitempty"`
	// DeckOpen shows the second player. DeckListOpen shows its playlist.
	// DeckSnapped keeps that playlist attached to the button cluster, so
	// dragging the cluster carries the playlist with it. The positions are
	// the top left of each window, in DIPs. Deck is the playlist.
	DeckOpen       bool    `json:"deckOpen"`
	DeckListOpen   bool    `json:"deckListOpen"`
	DeckSnapped    bool    `json:"deckSnapped"`
	DeckPlaced     bool    `json:"deckPlaced,omitempty"`
	DeckListPlaced bool    `json:"deckListPlaced,omitempty"`
	DeckX          float64 `json:"deckX,omitempty"`
	DeckY          float64 `json:"deckY,omitempty"`
	DeckListX      float64 `json:"deckListX,omitempty"`
	DeckListY      float64 `json:"deckListY,omitempty"`
	// DeckLarge draws the cluster and playlist at 1.6×. DeckListW and
	// DeckListH are that playlist's size before the scale. 0 keeps the
	// default size.
	DeckLarge     bool    `json:"deckLarge,omitempty"`
	DeckListW     float64 `json:"deckListW,omitempty"`
	DeckListH     float64 `json:"deckListH,omitempty"`
	DeckSnapUnder bool    `json:"deckSnapUnder"`
	// DeckSnapAbove keeps the playlist on top of the button cluster.
	// DeckCrossfade is the mix between the main player and the deck: 0 is
	// the main player alone, 1 is the deck alone, and 0.5 plays both at
	// their own volumes. DeckValues draws the speed and pitch numbers
	// under those sliders. DeckBassOn and DeckBassDB are the deck's own
	// dynamic bass boost.
	DeckSnapAbove bool        `json:"deckSnapAbove"`
	DeckCrossfade float64     `json:"deckCrossfade"`
	DeckValues    bool        `json:"deckValues,omitempty"`
	DeckBassOn    bool        `json:"deckBass,omitempty"`
	DeckBassDB    float64     `json:"deckBassDB"`
	Deck          []DeckTrack `json:"deck,omitempty"`
	// Parametric is the graphical equaliser. ParametricAfter puts it
	// after the dynamic bass boost.
	Parametric      []EQBand `json:"parametric,omitempty"`
	ParametricAfter bool     `json:"parametricAfter"`
	// TargetBPMOn sets the speed of each new track so the tempo at that
	// speed matches TargetBPM. Off, the speed stays where it was left.
	TargetBPMOn bool `json:"targetBPM,omitempty"`
	// TargetBPM is that tempo, in beats per minute. 0 sets nothing.
	TargetBPM float64 `json:"targetBPMValue,omitempty"`
	// OctaveSemitones is how far the second voice sits above the pitch
	// slider. 12 is an octave above. OctaveFade is the fader, 0 for the
	// main voice only and 1 for as far toward the second voice as it goes.
	// OctaveCrossfade trades one voice for the other; off, the main voice
	// stays at full volume and the fader adds the second.
	OctaveSemitones float64 `json:"octaveSemitones"`
	OctaveFade      float64 `json:"octaveFade"`
	OctaveCrossfade bool    `json:"octaveCrossfade"`
	// Compressor limits the mix. Threshold, Knee and Makeup are dB. Ratio
	// is the reduction above the threshold. Attack and Release are
	// milliseconds. A zero ratio or attack in an old file is filled in
	// from the defaults by Parse.
	Compressor    bool    `json:"compressor"`
	CompThreshold float64 `json:"compThreshold"`
	CompRatio     float64 `json:"compRatio"`
	CompAttack    float64 `json:"compAttack"`
	CompRelease   float64 `json:"compRelease"`
	CompKnee      float64 `json:"compKnee"`
	CompMakeup    float64 `json:"compMakeup"`
	// PlaybackPlaced is a playback panel the listener has dragged.
	// PlaybackX and PlaybackY are where its top left sits, in DIPs.
	PlaybackPlaced bool    `json:"playbackPlaced,omitempty"`
	PlaybackX      float64 `json:"playbackX,omitempty"`
	PlaybackY      float64 `json:"playbackY,omitempty"`
}

// TrayMark names one of the menu bar icon styles.
// EQBand is one peak of the parametric equaliser. Freq is hertz, Gain is
// dB, and Q is the width, wider as Q gets smaller.
type EQBand struct {
	Freq float64 `json:"freq"`
	Gain float64 `json:"gain"`
	Q    float64 `json:"q"`
}

// DeckTrack is one song on the second player's playlist. File is set for
// a track that lives on this computer. VideoID is set for a YouTube track.
type DeckTrack struct {
	Title    string `json:"title,omitempty"`
	Artist   string `json:"artist,omitempty"`
	Album    string `json:"album,omitempty"`
	Duration string `json:"duration,omitempty"`
	VideoID  string `json:"videoId,omitempty"`
	File     string `json:"file,omitempty"`
}

type TrayMark string

const (
	// TrayMarkWordmark uses the optically centered Meiro wordmark.
	TrayMarkWordmark TrayMark = "wordmark"
	// TrayMarkOMark uses the smaller standalone O mark.
	TrayMarkOMark TrayMark = "o"
)

// Defaults is what a first run starts with.
func Defaults() Settings {
	return Settings{
		Seed: "#6750a4", Mode: "system", Volume: 70, AutoPlay: true, CacheSongs: audio.DefaultLimit, NotifyTrack: runtime.GOOS != "darwin", ShowTray: runtime.GOOS != "darwin", TrayMark: TrayMarkWordmark,
		Zoom: DefaultZoom, ShowNotch: true, ShowArt: true, CrossfadeSeconds: DefaultCrossfade,
		SpeedFine: DefaultSpeedFine, KeyRepeatMS: DefaultKeyRepeat, SpeedStep: DefaultSpeedStep,
		BassDB: 6, DownloadFormat: DownloadMP3,
		OctaveSemitones: 12, Compressor: true, CompRatio: 20, CompAttack: 5, CompRelease: 50,
		MeterLow:      MeterColor(MeterLowHue, MeterLowChroma, MeterLowTone),
		MeterMid:      MeterColor(MeterMidHue, MeterMidChroma, MeterMidTone),
		MeterHigh:     MeterColor(MeterHighHue, MeterHighChroma, MeterHighTone),
		NoteDetection: false, Meters: true, MeterFPS: 30, BufferMS: 100,
		DeckListOpen: true, DeckSnapped: true, DeckSnapUnder: true,
		DeckCrossfade: 0.5, DeckBassDB: 6, ParametricAfter: true,
		Parametric: DefaultParametric(),
	}
}

// DefaultParametric is the curve a new equaliser shows: five peaks with no
// gain, spread from the bass to the top.
func DefaultParametric() []EQBand {
	return []EQBand{
		{Freq: 60, Q: 1},
		{Freq: 250, Q: 1},
		{Freq: 1000, Q: 1},
		{Freq: 4000, Q: 1},
		{Freq: 12000, Q: 1},
	}
}

// The peak meter's three colours: a dark saturated purple, a blue-green, and
// a lighter green. A hue slider keeps each one's depth and only moves the hue.
const (
	MeterLowHue    = 292.0
	MeterLowChroma = 0.16
	MeterLowTone   = 26.0

	MeterMidHue    = 188.0
	MeterMidChroma = 0.13
	MeterMidTone   = 48.0

	MeterHighHue    = 145.0
	MeterHighChroma = 0.11
	MeterHighTone   = 84.0
)

// The crossfade lengths the settings offer, in seconds.
const (
	MinCrossfade     = 1
	MaxCrossfade     = 12
	DefaultCrossfade = 5
)

// How far a Ctrl-drag moves the speed slider compared with a normal drag.
const (
	// MinSpeedFine is the slowest Ctrl-drag, and MaxSpeedFine matches a
	// normal drag.
	MinSpeedFine = 0.05
	MaxSpeedFine = 1
	// DefaultSpeedFine is a quarter of a normal drag.
	DefaultSpeedFine = 0.25
)

// How often a held volume or speed shortcut repeats, in milliseconds.
const (
	MinKeyRepeat     = 20
	MaxKeyRepeat     = 400
	DefaultKeyRepeat = 60
)

// How much one press of a speed shortcut moves the playback speed.
const (
	MinSpeedStep     = 0.001
	MaxSpeedStep     = 0.1
	DefaultSpeedStep = 0.01
)

// ClampTargetBPM keeps a target tempo in beats per minute. Zero, a
// negative value and a value that is not a number mean no target. Anything
// else is kept between 1 and 999, to the nearest thousandth.
func ClampTargetBPM(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	v = math.Round(v*1000) / 1000
	if v < 1 {
		return 1
	}
	if v > 999 {
		return 999
	}
	return v
}

// ClampSpeedFine keeps a Ctrl-drag factor between the ones the settings
// offer, and reads the zero value of a settings file that has none as the
// default.
func ClampSpeedFine(factor float64) float64 {
	if factor <= 0 {
		return DefaultSpeedFine
	}
	return min(max(factor, MinSpeedFine), MaxSpeedFine)
}

// ClampKeyRepeat keeps a held-shortcut repeat between the ones the settings
// offer, in milliseconds. Zero, the value of a file that has none, is the
// default.
func ClampKeyRepeat(ms int) int {
	if ms <= 0 {
		return DefaultKeyRepeat
	}
	return min(max(ms, MinKeyRepeat), MaxKeyRepeat)
}

// ClampSpeedStep keeps a speed-shortcut step between the ones the settings
// offer. Zero, the value of a file that has none, is the default. The step
// is kept to the nearest thousandth.
func ClampSpeedStep(step float64) float64 {
	if step <= 0 || math.IsNaN(step) {
		return DefaultSpeedStep
	}
	step = math.Round(step*1000) / 1000
	return min(max(step, MinSpeedStep), MaxSpeedStep)
}

// ClampCrossfade keeps a crossfade length between the ones the settings
// offer, and reads the zero value of a settings file that has none as the
// default.
func ClampCrossfade(seconds int) int {
	if seconds == 0 {
		return DefaultCrossfade
	}
	return min(max(seconds, MinCrossfade), MaxCrossfade)
}

// The interface zooms the app offers, as percentages, and the step between
// them.
const (
	// MinZoom is the smallest the interface gets, and MaxZoom the largest.
	MinZoom = 80
	MaxZoom = 200
	// ZoomStep is how much one shortcut or button moves the zoom.
	ZoomStep = 10
	// DefaultZoom is the interface at its own size.
	DefaultZoom = 100
)

// ClampZoom keeps a zoom between the ones the app offers, and reads the zero
// value of a settings file that has none as the default.
func ClampZoom(percent int) int {
	if percent == 0 {
		return DefaultZoom
	}
	return min(max(percent, MinZoom), MaxZoom)
}

// How many plays the listening history keeps.
const (
	// MaxHistoryLimit is as large as the history setting goes. Past this the
	// file and the memory it takes stop being reasonable.
	MaxHistoryLimit = 1_000_000
)

// The time-stretch algorithms the speed slider can use. Empty in a settings
// file means Bungee.
const (
	TimeStretchBungee       = "Bungee"
	TimeStretchPhaseVocoder = "Phase vocoder"
	TimeStretchOverlapAdd   = "Overlap-add"
)

// ClampHistoryLimit reads 0, and anything below 1, as the default cap.
// Larger values stop at MaxHistoryLimit.
func ClampHistoryLimit(n int) int {
	if n < 1 {
		return history.MaxEntries
	}
	if n > MaxHistoryLimit {
		return MaxHistoryLimit
	}
	return n
}

// clone returns a copy that shares no memory with s, for work that outlives
// the caller's use of the settings.
func (s *Settings) clone() Settings {
	c := *s
	c.Recent = slices.Clone(s.Recent)
	c.Shortcuts = maps.Clone(s.Shortcuts)
	c.GlobalKeys = maps.Clone(s.GlobalKeys)
	return c
}

// Theme returns the theme configuration the settings describe, set in font.
func (s *Settings) Theme(font string) m3.Config {
	seed := m3.DefaultSeed
	if parsed, ok := ParseSeed(s.Seed); ok {
		seed = parsed
	}
	mode := m3.System
	switch s.Mode {
	case "light":
		mode = m3.Light
	case "dark":
		mode = m3.Dark
	}
	style := m3.Style(s.Style)
	if style < 0 || int(style) >= len(m3.Styles()) {
		style = m3.TonalSpot
	}
	return m3.Config{Seed: seed, Mode: mode, Style: style, Font: font}
}

// SetMode keeps a theme mode.
func (s *Settings) SetMode(mode m3.Mode) {
	s.Mode = strings.ToLower(mode.String())
}

// ParseSeed reads "#rrggbb", and says no to anything else a file may hold.
func ParseSeed(text string) (ui.Color, bool) {
	digits, ok := strings.CutPrefix(text, "#")
	if !ok || len(digits) != 6 {
		return ui.Color{}, false
	}
	rgb, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return ui.Color{}, false
	}
	return ui.RGB(uint8(rgb>>16), uint8(rgb>>8), uint8(rgb)), true
}

// SeedHex writes a colour as "#rrggbb".
func SeedHex(c ui.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

// MeterColor is one stop of the peak meter at a hue, keeping the depth of
// that stop: dark at the quiet end, light at the peak.
func MeterColor(hue, chroma, tone float64) string {
	return SeedHex(m3.Palette{Hue: hue, Chroma: chroma}.Tone(tone))
}

// Remember puts a submitted search at the top of the recent ones.
func (s *Settings) Remember(query string) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	s.Recent = slices.DeleteFunc(s.Recent, func(q string) bool { return strings.EqualFold(q, query) })
	s.Recent = append([]string{query}, s.Recent...)
	if len(s.Recent) > maxRecent {
		s.Recent = s.Recent[:maxRecent]
	}
}

// maxRecent is how many submitted searches the settings keep.
const maxRecent = 8

// Forget takes a search out of the recent ones.
func (s *Settings) Forget(query string) {
	s.Recent = slices.DeleteFunc(s.Recent, func(q string) bool { return q == query })
}

// Load reads the settings file, and returns the defaults for one that is
// missing or unreadable.
func Load(path string) Settings {
	if path == "" {
		return Defaults()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("reading settings: %v", err)
		}
		return Defaults()
	}
	s, err := Parse(data)
	if err != nil {
		// The next save replaces the file, so say what was lost.
		log.Printf("settings in %s are not readable, starting from the defaults: %v", path, err)
		return Defaults()
	}
	return s
}

// Parse reads settings from data and repairs values a hand-edited file may
// hold. It reports an error for data that is not settings JSON, so a watcher
// can wait for the rest of a file that is still being written.
func Parse(data []byte) (Settings, error) {
	// Start from defaults so settings added later get their default when an
	// older settings file does not contain the new field yet.
	defaults := Defaults()
	read := defaults
	if err := json.Unmarshal(data, &read); err != nil {
		return defaults, err
	}
	if len(read.Recent) > maxRecent {
		read.Recent = read.Recent[:maxRecent]
	}
	if read.Volume < 0 || read.Volume > 100 {
		read.Volume = defaults.Volume
	}
	read.CacheSongs = audio.ValidLimit(read.CacheSongs)
	if _, ok := ParseSeed(read.Seed); !ok {
		read.Seed = defaults.Seed
	}
	if read.Mode == "" {
		read.Mode = defaults.Mode
	}
	if read.TrayMark != TrayMarkWordmark && read.TrayMark != TrayMarkOMark {
		read.TrayMark = defaults.TrayMark
	}
	read.Zoom = ClampZoom(read.Zoom)
	if runtime.GOOS == "darwin" {
		// macOS has no track banners; its menu bar follows the notch choice and
		// available display, not the legacy ShowTray preference.
		read.NotifyTrack, read.ShowTray = false, false
	}
	read.CrossfadeSeconds = ClampCrossfade(read.CrossfadeSeconds)
	if read.HistoryLimit < 0 {
		read.HistoryLimit = 0
	} else if read.HistoryLimit > MaxHistoryLimit {
		read.HistoryLimit = MaxHistoryLimit
	}
	switch read.TimeStretch {
	case TimeStretchPhaseVocoder, TimeStretchOverlapAdd:
	default:
		read.TimeStretch = ""
	}
	read.SpeedFine = ClampSpeedFine(read.SpeedFine)
	read.KeyRepeatMS = ClampKeyRepeat(read.KeyRepeatMS)
	read.SpeedStep = ClampSpeedStep(read.SpeedStep)
	read.BassDB = ClampBassBoost(read.BassDB)
	read.DeckBassDB = ClampBassBoost(read.DeckBassDB)
	read.DeckCrossfade = min(max(read.DeckCrossfade, 0), 1)
	read.DeckListW = clampDeckList(read.DeckListW, 160, 720)
	read.DeckListH = clampDeckList(read.DeckListH, 96, 900)
	if len(read.Parametric) == 0 {
		read.Parametric = DefaultParametric()
	}
	if len(read.Parametric) > 8 {
		read.Parametric = read.Parametric[:8]
	}
	for i := range read.Parametric {
		band := &read.Parametric[i]
		if band.Freq <= 0 || math.IsNaN(band.Freq) {
			band.Freq = 1000
		}
		band.Freq = min(max(band.Freq, 20), 20000)
		if math.IsNaN(band.Gain) {
			band.Gain = 0
		}
		band.Gain = min(max(band.Gain, -12), 12)
		if band.Q <= 0 || math.IsNaN(band.Q) {
			band.Q = 1
		}
		band.Q = min(band.Q, 10)
	}
	read.DownloadFormat = NormalizeDownloadFormat(read.DownloadFormat)
	read.TargetBPM = ClampTargetBPM(read.TargetBPM)
	read.SideQueueWidth = ClampSideQueueWidth(read.SideQueueWidth)
	read.OctaveSemitones = ClampOctave(read.OctaveSemitones)
	read.OctaveFade = ClampUnitInterval(read.OctaveFade)
	read.CompThreshold = clampSetting(read.CompThreshold, -60, 0)
	read.CompRatio = clampSetting(read.CompRatio, 1, 20)
	read.CompAttack = clampSetting(read.CompAttack, 0.1, 200)
	read.CompRelease = clampSetting(read.CompRelease, 5, 2000)
	read.CompKnee = clampSetting(read.CompKnee, 0, 24)
	read.CompMakeup = clampSetting(read.CompMakeup, 0, 24)
	if _, ok := ParseSeed(read.MeterLow); !ok {
		read.MeterLow = defaults.MeterLow
	}
	if _, ok := ParseSeed(read.MeterMid); !ok {
		read.MeterMid = defaults.MeterMid
	}
	if _, ok := ParseSeed(read.MeterHigh); !ok {
		read.MeterHigh = defaults.MeterHigh
	}
	if read.RootNote < 0 || read.RootNote > 11 {
		read.RootNote = 0
	}
	switch read.MeterFPS {
	case 15, 30, 60:
	default:
		read.MeterFPS = defaults.MeterFPS
	}
	switch read.BufferMS {
	case 50, 100, 150, 200:
	default:
		read.BufferMS = defaults.BufferMS
	}
	return read, nil
}

// ClampOctave keeps the second voice within an octave of the pitch slider.
// A value that is not a number is an octave above.
func ClampOctave(v float64) float64 {
	if math.IsNaN(v) {
		return 12
	}
	return min(max(v, -12), 12)
}

// ClampUnitInterval keeps a fader between fully left and fully right.
func ClampUnitInterval(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampSetting(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return min(max(v, lo), hi)
}

// ClampSideQueueWidth keeps a queue width beside the rail between 96 and
// 640 DIPs. Zero means the usual width, chosen where the queue is drawn.
func ClampSideQueueWidth(w float64) float64 {
	if math.IsNaN(w) || w <= 0 {
		return 0
	}
	return min(max(w, 96), 640)
}

// The audio a download can be saved as. DownloadMP3 is the one a new
// settings file uses.
const (
	DownloadMP3      = "mp3"
	DownloadM4A      = "m4a"
	DownloadOpus     = "opus"
	DownloadFLAC     = "flac"
	DownloadOriginal = "original"
)

// NormalizeDownloadFormat returns format when it is one Meiro can write,
// and MP3 otherwise.
func NormalizeDownloadFormat(format string) string {
	switch format {
	case DownloadM4A, DownloadOpus, DownloadFLAC, DownloadOriginal:
		return format
	default:
		return DownloadMP3
	}
}

// MaxBassBoost is the loudest the dynamic bass boost setting goes, in dB.
const MaxBassBoost = 15

// ClampBassBoost keeps a bass-boost amount inside 0 to MaxBassBoost.
// clampDeckList keeps a saved playlist size, and leaves 0 as the default.
func clampDeckList(v, lo, hi float64) float64 {
	if v == 0 || v != v {
		return 0
	}
	return min(max(v, lo), hi)
}

func ClampBassBoost(db float64) float64 {
	if db != db || db < 0 {
		return 0
	}
	if db > MaxBassBoost {
		return MaxBassBoost
	}
	return db
}

// save writes the settings atomically.
func (s *Settings) save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, data, 0o600)
}

// writeDelay gives a burst of settings changes time to settle before
// writing the final state to disk.
const writeDelay = 400 * time.Millisecond

// Writer saves settings off the main thread, one write at a time. A save
// asked for while another runs replaces any waiting one, and the writer waits
// for writeDelay before each write so a slider drag costs one write instead
// of one for each frame. The zero value writes nowhere; set Path.
type Writer struct {
	// Path is where the settings are written; empty keeps them in memory.
	Path string

	mu      sync.Mutex
	next    *Settings
	running bool
	done    chan struct{}
	flush   chan struct{}
}

// Save writes s soon. It keeps its own copy of s.
func (w *Writer) Save(s *Settings) {
	if w.Path == "" {
		return
	}
	c := s.clone()
	w.mu.Lock()
	w.next = &c
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.done = make(chan struct{})
	w.flush = make(chan struct{}, 1)
	done := w.done
	w.mu.Unlock()
	go w.drain(done)
}

func (w *Writer) drain(done chan struct{}) {
	defer close(done)
	for {
		w.mu.Lock()
		if w.next == nil {
			w.running = false
			w.mu.Unlock()
			return
		}
		flush := w.flush
		w.mu.Unlock()
		select {
		case <-time.After(writeDelay):
		case <-flush:
		}

		w.mu.Lock()
		s := w.next
		w.next = nil
		w.mu.Unlock()
		if err := s.save(w.Path); err != nil {
			log.Printf("saving settings: %v", err)
		}
	}
}

// Pending reports whether a save is waiting or on its way to disk.
func (w *Writer) Pending() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running
}

// Wait flushes the latest pending settings state and returns once its write is
// complete.
func (w *Writer) Wait() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	done := w.done
	select {
	case w.flush <- struct{}{}:
	default:
	}
	w.mu.Unlock()
	<-done
}

// ParseColors reads the colours file: an object with "light" and "dark"
// objects that map role names, such as "primary" or "surface_container_high",
// to "#rrggbb". It says no to a file that is not that, or that names a colour
// it cannot read or a role that does not exist, or one with no colours at all, so a typo is not lost quietly.
func ParseColors(data []byte) (*m3.Colors, error) {
	var file struct {
		Light, Dark map[string]string
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	if len(file.Light) == 0 && len(file.Dark) == 0 {
		return nil, errors.New("no colours: expected \"light\" or \"dark\" objects")
	}
	read := func(appearance string, in map[string]string) (map[string]ui.Color, error) {
		out := make(map[string]ui.Color, len(in))
		var scratch m3.Scheme
		for role, text := range in {
			if scratch.Role(role) == nil {
				return nil, fmt.Errorf("%s: %q is not a colour role", appearance, role)
			}
			colour, ok := ParseSeed(text)
			if !ok {
				return nil, fmt.Errorf("%s.%s: %q is not #rrggbb", appearance, role, text)
			}
			out[role] = colour
		}
		return out, nil
	}
	light, err := read("light", file.Light)
	if err != nil {
		return nil, err
	}
	dark, err := read("dark", file.Dark)
	if err != nil {
		return nil, err
	}
	return &m3.Colors{Light: light, Dark: dark}, nil
}
