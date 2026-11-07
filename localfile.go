package main

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/elianiva/meiro/youtube"
)

// localTrack builds a queue item for an audio file on this computer.
// Directories and other files are refused.
func localTrack(path string) (youtube.MusicItem, bool) {
	path = filepath.Clean(path)
	if !audioExtension(path) {
		return youtube.MusicItem{}, false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return youtube.MusicItem{}, false
	}
	ext := filepath.Ext(path)
	title := strings.TrimSuffix(filepath.Base(path), ext)
	if title == "" {
		title = filepath.Base(path)
	}
	return youtube.MusicItem{
		VideoID: localID(path),
		Title:   title,
		Artist:  "Local file",
		File:    path,
		Kind:    youtube.KindTrack,
	}, true
}

func localID(path string) string {
	sum := sha1.Sum([]byte(filepath.Clean(path)))
	return "local-" + hex.EncodeToString(sum[:8])
}

func audioExtension(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".m4a", ".aac", ".flac", ".wav", ".ogg", ".opus", ".wma", ".aiff", ".aif", ".mp4":
		return true
	default:
		return false
	}
}

// addDroppedFiles puts audio files on the queue beside the rail, which is
// also Up Next. The first one plays when the queue was empty.
func (a *app) addDroppedFiles(paths []string) {
	n := 0
	var last string
	for _, path := range paths {
		item, ok := localTrack(path)
		if !ok {
			continue
		}
		a.enqueueItem(item, false, false)
		n++
		last = item.Title
	}
	switch n {
	case 0:
	case 1:
		a.notice = "Added " + last + " to the queue"
	default:
		a.notice = "Added " + strconv.Itoa(n) + " files to the queue"
	}
}
