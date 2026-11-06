package main

import (
	"context"
	"encoding/binary"
	"errors"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/elianiva/meiro/internal/key"
	"github.com/elianiva/meiro/internal/proc"
)

// keyState is the key of the track it was read from. done is set when a key
// was found, or when the audio was heard and had none. A read that failed
// before any audio arrived leaves done clear, so the next time the track
// starts it is tried again.
type keyState struct {
	id    string
	note  int
	minor bool
	ok    bool
	done  bool
}

func (k keyState) label() string {
	if !k.ok {
		return "—"
	}
	return key.Name(k.note, k.minor)
}

// How much of a track is read to name its key, from the start.
const (
	keySeconds = 30
	keyRate    = 22050
	keyTimeout = time.Minute
)

// setNoteDetection turns the note readout and the key estimate on or off.
// Off, neither runs.
func (a *app) setNoteDetection(on bool) {
	a.settings.NoteDetection = on
	a.saveSettings()
	a.applyAnalysis()
	a.keyTask.stop()
	a.keys = keyState{}
	if on {
		a.detectKey(a.current.VideoID, a.playbackURL)
	}
}

// detectKey reads the key of id from its audio and, when one is found, makes
// it the root. Episodes are left alone, and a track already analysed is not
// read again. A root the listener has dragged for this track stays put.
func (a *app) detectKey(id, rawURL string) {
	if !a.settings.NoteDetection || id == "" || rawURL == "" || a.current.IsEpisode() {
		return
	}
	if a.keys.id == id && a.keys.done {
		return
	}
	if a.rootHeld != "" && a.rootHeld != id {
		a.rootHeld = ""
	}
	startTask(a, &a.keyTask, keyTimeout, func(ctx context.Context) (key.Result, error) {
		return readKey(ctx, rawURL)
	}, func(found key.Result, err error) {
		if a.current.VideoID != id || !a.settings.NoteDetection {
			return
		}
		if err != nil {
			if errors.Is(err, errNoKey) {
				a.keys = keyState{id: id, done: true}
			}
			log.Printf("key: video_id=%s: %v", id, err)
			return
		}
		a.keys = keyState{id: id, note: found.Note, minor: found.Minor, ok: true, done: true}
		log.Printf("key: video_id=%s %s", id, a.keys.label())
		if a.rootHeld == id || a.settings.RootNote == found.Note {
			return
		}
		a.settings.RootNote = found.Note
		a.saveSettings()
	})
}

func readKey(ctx context.Context, rawURL string) (key.Result, error) {
	ffmpeg, err := proc.Tool("ffmpeg")
	if err != nil {
		return key.Result{}, err
	}
	buf, err := proc.Command(ctx, ffmpeg, keyArgs(rawURL)...).Output()
	if len(buf) < keyRate*2*2 {
		if err != nil {
			return key.Result{}, err
		}
		return key.Result{}, errNoKey
	}
	pcm := make([]int16, len(buf)/2)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(buf[i*2:]))
	}
	found, ok := key.Detect(pcm, keyRate)
	if !ok {
		return key.Result{}, errNoKey
	}
	return found, nil
}

var errNoKey = errors.New("key: no clear key")

func keyArgs(rawURL string) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		args = append(args,
			"-protocol_whitelist", "http,https,httpproxy,tcp,tls,crypto",
			"-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "2",
			"-rw_timeout", strconv.FormatInt((20*time.Second).Microseconds(), 10),
			"-user_agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36",
		)
	}
	args = append(args,
		"-t", strconv.Itoa(keySeconds),
		"-i", rawURL,
		"-vn", "-ac", "1", "-ar", strconv.Itoa(keyRate),
		"-f", "s16le", "pipe:1",
	)
	return args
}
