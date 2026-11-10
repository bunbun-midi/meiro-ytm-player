package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/elianiva/meiro/internal/audio"
	"github.com/elianiva/meiro/internal/lru"
	"github.com/elianiva/meiro/internal/playstate"
	"github.com/elianiva/meiro/internal/settings"
	"github.com/elianiva/meiro/player"
	"github.com/elianiva/meiro/youtube"
)

// playback is the track playing, the queue it plays from, and the work that
// keeps the music going: finding each track's audio and the recommendations
// that follow the queue.
type playback struct {
	current youtube.MusicItem
	queue   queue
	// total is the current track's length, once known.
	total     time.Duration
	scrub     float64
	scrubbing bool
	// scrubMark is set when a click landed on a measure mark, so the slider
	// under the marks does not seek to the raw click on the way back up.
	scrubMark bool
	// rootDrag is how far the root-note control has moved since it last
	// stepped to another note. rootHeld is the track whose root the
	// listener has set by hand, so a detected key does not replace it.
	rootDrag float32
	rootHeld string
	// seekTarget is the position the user last asked for, which seeking moves
	// the player to off the main thread.
	seekTarget  time.Duration
	seekVersion uint64
	volume      float64
	muted       float64 // the last volume above 0, to return to on unmute
	loudness    float64
	loudnessOK  bool
	loudnessMap *lru.Cache[string, youtube.Loudness]
	shuffle     bool
	repeat      repeatMode
	// playErr is the reason the current track does not play, as shown;
	// rawPlayErr is what was reported, which is also what tells one failure
	// from the next.
	playErr, rawPlayErr string
	// skipped counts the tracks in a row that were passed over because they
	// would not play; a track that plays, or one the listener chooses, ends
	// the run.
	skipped int
	// recoveries counts the times in a row the current track's stream broke
	// off and was found again; the count ends when the track plays on.
	recoveries    int
	recoveredFrom time.Duration

	// stream finds the current track's audio; it is busy from the moment a
	// track is chosen until its audio is found.
	stream task
	// notificationArtwork loads the current cover before showing its track
	// notification on Windows.
	notificationArtwork task
	// loudnessLoad and preloadLoudnessLoad ask for the loudness of the current
	// and the next track; a result lands in loudnessMap whenever it arrives.
	loudnessLoad        task
	preloadLoudnessLoad task
	streams             *audio.URLs
	// seeking moves the player to seekTarget; it is busy while the decode is
	// being restarted there.
	seeking task
	// playbackURL is the audio of the track playing, so turning BPM detection
	// on can read it without resolving the track again.
	playbackURL string
	beats       beatState
	beatTask    task
	keys        keyState
	keyTask     task
	// preload resolves the next track and has the player decode it ahead of
	// the end of the current one; preloaded is what it left with the player,
	// and preloadFailed the track it could not, which is not tried again
	// until the track changes.
	preload       task
	preloaded     preloadedAudio
	preloadFailed string
	preloadFor    string
	upNext        upNextState
	// opening is the album or playlist whose songs are being read to play
	// it, so that a second press does not read them again.
	opening    task
	openingKey string

	suspendedWhilePlaying bool

	// resumeID is the restored track that has not played yet; the first play
	// of it starts at a.scrub, where the last run left it.
	resumeID string
	// episodes are where the podcast episodes left part-way through stopped,
	// the one left last first. Playing one again starts there.
	episodes []playstate.Episode
	// episodeProgress is the authenticated YouTube watch-time session for the
	// episode playing. It is nil while signed out or between episodes.
	episodeProgress *episodeProgressSync
}

func newPlayback(streams *audio.URLs, volume float64) playback {
	return playback{queue: newQueue(), streams: streams, volume: volume, loudnessMap: lru.New[string, youtube.Loudness](256)}
}

// play starts item, with tracks as the queue.
func (a *app) play(item youtube.MusicItem, tracks []youtube.MusicItem) {
	a.playFrom(item, tracks, -1, youtube.UpNextOptions{}, "")
}

// playFrom starts an item from a queue, and remembers the context used to
// ask YouTube Music for the generated queue that follows it.
func (a *app) playFrom(item youtube.MusicItem, tracks []youtube.MusicItem, index int, options youtube.UpNextOptions, source string) {
	if item.VideoID == "" {
		return
	}
	a.clearQueueSelection()
	a.queue.replace(item, tracks, index, source)
	clear(a.scrobble.queued) // the queue they were added to is gone
	a.learnCredits(tracks...)
	a.learnCredits(item)
	options.VideoID = item.VideoID
	a.resetUpNext(options)
	if a.loading() && a.current.VideoID == item.VideoID {
		a.ensureUpNext()
		return // this track is already on its way
	}
	if a.shuffle {
		a.queue.shuffleQueue()
	}
	a.start(item)
}

// maxSkips is how many unplayable tracks in a row the queue moves past
// before it stops and shows the error, so that a network that is down does
// not use the whole queue up.
const maxSkips = 3

// start makes item the current track and finds its audio.
func (a *app) start(item youtube.MusicItem) {
	a.skipped = 0
	a.startTrack(item, false)
}

// startNext makes item, which the queue chose, the current track. Last.fm is
// told the listener did not pick it, unless they queued it.
func (a *app) startNext(item youtube.MusicItem) {
	a.skipped = 0
	a.startTrack(item, true)
}

// skipUnplayable moves on to the next track after item failed to play, unless
// maxSkips tracks were passed over already or nothing follows. Then the
// track stays where it is, with the reason it failed.
func (a *app) skipUnplayable(item youtube.MusicItem) {
	if a.current.VideoID != item.VideoID || a.skipped >= maxSkips {
		return
	}
	next, ok := a.queue.nextEligible(a.settings.AutoPlay, a.repeat, a.settings.AutoSkipDisliked)
	if !ok {
		return
	}
	a.skipped++
	a.notice = "Skipped " + item.Title + ": " + strings.TrimSuffix(a.playErr, ".")
	a.noticeHelp = isFormatUnavailable(a.rawPlayErr)
	a.startTrack(a.queue.moveTo(next), true)
}

// startTrack is start without ending a run of skipped tracks. automatic says
// the queue chose item, rather than the listener.
func (a *app) startTrack(item youtube.MusicItem, automatic bool) {
	startAt, changed := a.enterTrack(item, automatic)
	// The old stream is stopped by the work that finds the new one: stopping
	// kills ffmpeg and waits for the audio device, which is not for the main
	// thread to do.
	a.streamAudio(item, startAt, changed)
	a.afterEnter(item, changed)
}

// enterTrack makes item the current track, and says where in it to start and
// whether it is another track than the one before.
func (a *app) enterTrack(item youtube.MusicItem, automatic bool) (time.Duration, bool) {
	a.recoveries = 0
	changed := a.current.VideoID != item.VideoID
	if changed {
		a.finishEpisodeProgress(false)
		a.leaveEpisode()
		a.beatTask.stop()
		a.beats = beatState{}
		a.keyTask.stop()
		a.keys = keyState{}
		a.rootHeld = ""
		a.playbackURL = ""
		a.speedTouched = ""
	}
	a.current = item
	a.total = parseDuration(item.Duration)
	a.loudness, a.loudnessOK = 0, false
	startAt := time.Duration(0)
	switch {
	case a.resumeID == item.VideoID:
		startAt = time.Duration(a.scrub * float64(time.Second))
	case item.IsEpisode():
		startAt = a.takeEpisode(item.VideoID)
	}
	a.resumeID = ""
	a.scrub, a.playErr, a.rawPlayErr = startAt.Seconds(), "", ""
	// A position in the track that is ending is not one for the next one, and
	// the decode the seek was moving is about to be replaced.
	a.seeking.stop()
	a.seekTarget = 0
	// What was being readied was for the track after the old one.
	a.preload.stop()
	a.preloaded, a.preloadFailed = preloadedAudio{}, ""
	// Entering a track is not playing it: Last.fm hears of it once playback
	// is confirmed, which the polls see.
	a.beginListen(item, automatic)
	return startAt, changed
}

// afterEnter is what a track entered asks for besides its audio.
func (a *app) afterEnter(item youtube.MusicItem, changed bool) {
	if changed {
		a.notch.resetLyrics()
	}
	a.ensureUpNext()
	a.loadPanel()
	if changed {
		if runtime.GOOS != "darwin" && a.settings.NotifyTrack {
			a.notifyTrack(item)
		} else {
			a.notificationArtwork.stop()
		}
	}
	a.syncSystemMedia()
}

// notifyTrack waits for a fresh Windows cover so the native notification can
// show it instead of the app icon. Other platforms keep their normal
// notification path.
func (a *app) notifyTrack(item youtube.MusicItem) {
	if a.desktop == nil {
		return
	}
	if !notificationArtworkNeeded() || a.thumbs == nil {
		a.notificationArtwork.stop()
		a.desktop.notify(item, nil)
		return
	}
	startTask(a, &a.notificationArtwork, 8*time.Second, func(ctx context.Context) ([]byte, error) {
		return a.thumbs.NotificationIcon(ctx, item.Thumbnail)
	}, func(icon []byte, err error) {
		if a.current.VideoID != item.VideoID {
			return
		}
		if err != nil {
			log.Printf("fetching track notification artwork: %v", err)
			icon = nil // The coloured app icon is the safe fallback.
		}
		a.desktop.notify(item, icon)
	})
}

// loading reports whether the track chosen is not making sound yet: its audio
// is being found, or ffmpeg is still opening it.
func (a *app) loading() bool { return a.stream.busy() || a.player.Buffering() }

// enqueue adds a track to the chosen queue without changing the current
// track. Chosen tracks stay ahead of auto-play recommendations.
func (a *app) enqueue(item youtube.MusicItem, playNext bool) {
	a.enqueueItem(item, playNext, true)
}

// enqueueItem adds a track to the queue. announce says whether the player
// tells the listener; a drop of several files announces once for the batch.
func (a *app) enqueueItem(item youtube.MusicItem, playNext, announce bool) {
	if item.VideoID == "" {
		return
	}
	if a.current.VideoID == "" || a.queue.len() == 0 {
		a.playFrom(item, nil, 0, youtube.UpNextOptions{}, "Queue")
		if announce {
			a.notice = "Playing " + item.Title
		}
		return
	}
	a.queue.insert(item, playNext, a.settings.AutoPlay)
	a.clearQueueSelection()
	a.rememberQueued(item.VideoID)
	a.learnCredits(item)
	if announce {
		if playNext {
			a.notice = item.Title + " will play next"
		} else {
			a.notice = "Added " + item.Title + " to the queue"
		}
	}
	a.syncPreload()
	a.syncSystemMedia()
}

// moveQueue carries out a drag in the queue's list.
func (a *app) moveQueue(rows []int, to int) {
	if a.queue.moveRows(rows, to) {
		a.queueChanged()
	}
}

// removeFromQueue drops the track at a place in the queue. The track playing
// stays.
func (a *app) removeFromQueue(index int) {
	if index < 0 || index >= a.queue.len() {
		return
	}
	title := a.queue.at(index).Title
	if !a.queue.remove(index) {
		return
	}
	a.notice = "Removed " + title + " from the queue"
	a.queueChanged()
}

// selectedQueueIndices are the selected queue tracks, in descending order,
// leaving out the track playing and the recommendations divider.
func (a *app) selectedQueueIndices() []int {
	var indices []int
	for row := a.queue.rows() - 1; row >= 0; row-- {
		index, ok := a.queue.trackAt(row)
		if !ok || index == a.queue.index {
			continue
		}
		if a.nowPlaying.queueSelection.Has(queueRowKey(&a.queue, row)) {
			indices = append(indices, index)
		}
	}
	return indices
}

// removeSelectedFromQueue removes every selected track except the one playing.
func (a *app) removeSelectedFromQueue() {
	indices := a.selectedQueueIndices()
	if len(indices) == 0 {
		return
	}
	for _, index := range indices {
		a.queue.remove(index)
	}
	a.notice = fmt.Sprintf("Removed %d tracks from the queue", len(indices))
	a.queueChanged()
}

// shiftInQueue moves the track at a place in the queue one up or down.
func (a *app) shiftInQueue(index, delta int) {
	if a.queue.shift(index, delta) {
		a.queueChanged()
	}
}

// clearUpcoming empties the queue after the track playing.
func (a *app) clearUpcoming() {
	if a.queue.clearUpcoming() {
		a.notice = "Cleared the queue"
		a.queueChanged()
	}
}

// queueChanged follows an edit of the queue: what plays next may be another
// track now.
func (a *app) queueChanged() {
	a.clearQueueSelection()
	a.nowPlaying.queueFollow = "" // the list scrolls to the current track again
	a.sideQueueFollow = ""
	a.sideMenu.open = false
	a.warmNext()
	a.syncPreload()
	a.ensureUpNext()
	a.syncSystemMedia()
}

// clearQueueSelection forgets the choice before a queue change can reuse a
// row's key for a different track.
func (a *app) clearQueueSelection() {
	a.nowPlaying.queueSelection.Clear()
	a.nowPlaying.queueSelectionAnchor = -1
	a.nowPlaying.queueSelectionCursor = -1
}

// playVideoID starts a video, wherever it comes from: a link, a history
// entry or the queue. Tracks the queue or the page already holds play from
// there.
func (a *app) playVideoID(id string) {
	if id == "" {
		return
	}
	if i := a.queue.find(id); i >= 0 {
		a.start(a.queue.moveTo(i))
		return
	}
	for i, item := range a.page.playable {
		if item.VideoID == id {
			a.playFrom(item, a.page.playable, i, youtube.UpNextOptions{}, a.queue.source)
			return
		}
	}
	a.play(youtube.MusicItem{VideoID: id}, nil)
}

// pollInterval is how often the ticker looks at the player.
const pollInterval = 250 * time.Millisecond

// startTicker wakes the main thread while either player is playing, or has
// just ended or failed, so poll can move playback on. The view only
// describes the state the polls leave behind. The deck has its own player;
// watching only the main one left the deck's clock and its next track still.
func (a *app) startTicker() {
	mainFailure := ""
	deckFailure := ""
	a.every(pollInterval, func() {
		now := a.player.Failure()
		deckNow := ""
		if a.deckPlayer != nil {
			deckNow = a.deckPlayer.Failure()
		}
		if a.playbackDue(now != mainFailure, deckNow != deckFailure) {
			mainFailure = now
			deckFailure = deckNow
			a.update(a.poll)
		}
	})
}

// playbackDue reports whether poll should run. mainChanged and deckChanged
// are true when that player's failure text is new.
func (a *app) playbackDue(mainChanged, deckChanged bool) bool {
	if a.player != nil && (a.player.Playing() || a.player.Ended() || mainChanged) {
		return true
	}
	if a.deckPlayer == nil {
		return false
	}
	return a.deckPlayer.Playing() || a.deckPlayer.Ended() || deckChanged
}

// poll advances what playback depends on: the player's position, the next
// track when one ends, and the system's media controls. It runs on the main
// thread, from the ticker.
func (a *app) poll() {
	a.pollDeck()
	if !a.player.Active() {
		return
	}
	if tag, ok := a.player.Advanced(); ok {
		a.followed(tag)
		return
	}
	if failure := a.player.Failure(); failure != "" {
		if a.stream.busy() {
			return // a track, or this one again, is on its way
		}
		if a.player.StreamFailed() {
			if a.atTrackEnd() {
				// The stream broke off in the last moment of the track, so
				// the track is over rather than broken: finding the stream
				// again would play that moment a second time.
				log.Printf("playback: stream broke off at the end of the track video_id=%s at=%s: %s", a.current.VideoID, a.player.Position().Round(time.Second), failure)
				a.trackEnded()
				return
			}
			if a.recoverStream(failure) {
				return
			}
		}
		if a.rawPlayErr != failure {
			a.failPlayback(a.current, "player stopped", failure)
		}
		// ffmpeg gave up on the stream, and finding it again did not help.
		// The queue keeps its place: the track after this one plays, and the
		// failure stays on the player until it does. A stream that stops
		// because the sound did is not the queue's business, so it is left
		// where it is.
		if a.player.StreamFailed() {
			a.skipUnplayable(a.current)
		}
		return
	}
	if a.player.Ended() {
		// A new track is already on its way; the old one's end is not news.
		if !a.stream.busy() {
			a.trackEnded()
		}
		return
	}
	if a.player.Playing() {
		a.syncEpisodeProgress()
		if a.recoveries > 0 && a.player.Position() > a.recoveredFrom+recoveryHealthy {
			a.recoveries = 0 // it held, so the next break gets all its tries
		}
		a.observeListen()
		a.syncPreload()
		a.ensureUpNext()
		if !a.scrubbing {
			a.scrub = a.player.Position().Seconds()
		}
		a.syncSystemMedia()
	}
}

// trackEnded moves on when a track finishes: it repeats, or plays the next
// one, or stops at the end of the queue.
func (a *app) trackEnded() {
	if a.repeat == repeatTrack {
		a.startNext(a.current)
		return
	}
	a.advance()
}

// advance plays the next track of the queue, waiting for recommendations at
// its end when auto-play is on.
func (a *app) advance() {
	if next, ok := a.queue.nextEligible(a.settings.AutoPlay, a.repeat, a.settings.AutoSkipDisliked); ok {
		a.startNext(a.queue.moveTo(next))
		return
	}
	if a.settings.AutoSkipDisliked && a.queue.remaining() > 0 &&
		(!a.settings.AutoPlay || a.upNext.fetched && a.upNext.token == "" && !a.upNext.load.busy()) {
		a.upNext.waiting = false
		limit := a.queue.limit(a.settings.AutoPlay)
		if a.queue.index < limit && (a.queue.index+1 < limit || a.repeat == repeatQueue) {
			a.notice = "Playback stopped because every remaining track is disliked"
		}
		a.stopAtQueueEnd()
		return
	}
	if a.settings.AutoPlay {
		// The queue is over and the music should not be. Wait for what
		// YouTube has to follow it with, which ensureUpNext asks for when the
		// recommendations pulled so far have been played out.
		a.upNext.waiting = true
		a.finishEpisodeProgress(false)
		a.player.Stop()
		a.syncSystemMedia()
		a.ensureUpNext()
		return
	}
	a.stopAtQueueEnd()
}

// stopAtQueueEnd stops playback, and drops a track still being found.
func (a *app) stopAtQueueEnd() {
	a.stream.stop()
	a.finishEpisodeProgress(false)
	a.player.Stop()
	a.syncSystemMedia()
}

// previous restarts the track, or plays the one before it when the track
// has only just started.
func (a *app) previous() {
	if a.queue.index == 0 || a.player.Position() > 3*time.Second {
		a.seek(0)
		return
	}
	a.start(a.queue.moveTo(a.queue.index - 1))
}

// seek moves the track to a position. seekVersion tells the system's media
// controls an explicit change of position from playback moving on.
//
// A position inside audio already decoded is cut there on the main thread.
// Past that, the player restarts the decode: it kills ffmpeg and waits for
// the audio device, which is not for the main thread to do. One of those
// restarts is on its way at a time, and a position asked for while one is on
// its way is the one the next, and last, seek applies.
func (a *app) seek(position time.Duration) {
	a.scrobble.listen.Break() // the position jumps; what it jumps over was not heard
	a.seekTarget = position
	if a.seeking.busy() {
		return
	}
	if a.player != nil && a.player.Jump(position) {
		a.noteSeek(a.player.Position())
		return
	}
	a.applySeek()
}

// noteSeek records that playback was moved on purpose, for the system media
// controls and for an episode's saved progress.
func (a *app) noteSeek(applied time.Duration) {
	a.seekVersion++
	if state := a.episodeProgress; state != nil {
		state.lastReported, state.lastPosition, state.lastSample = applied, applied, time.Now()
		state.seekVersion = a.seekVersion
	}
	a.syncSystemMedia()
}

// applySeekFade sends the seek-fade switch to the player.
func (a *app) applySeekFade() {
	if a.player != nil {
		a.player.SetSeekFade(a.settings.SeekFade)
	}
}

// applySeek moves the player to the position asked for, then to a newer one
// that landed while this was on its way.
func (a *app) applySeek() {
	at := a.seekTarget
	startTask(a, &a.seeking, noTimeout, func(ctx context.Context) (time.Duration, error) {
		a.player.SeekContext(ctx, at)
		return at, nil
	}, func(applied time.Duration, _ error) {
		a.noteSeek(applied)
		if a.seekTarget != applied {
			a.applySeek()
		}
	})
}

// togglePlay pauses a playing track, resumes a paused one, and starts the
// current track again after it failed or ended.
func (a *app) togglePlay() {
	if a.stream.busy() {
		return // the track is already on its way
	}
	if a.playErr != "" || !a.player.Active() {
		if a.current.VideoID != "" {
			a.start(a.current)
		}
		return
	}
	if a.player.Playing() {
		a.pause()
	} else {
		a.resume()
	}
}

// resume plays a paused track, or starts the current one again when it has
// ended or failed. It does nothing while a track plays or is on its way.
func (a *app) resume() {
	if a.stream.busy() || a.player.Playing() {
		return
	}
	if a.playErr != "" || !a.player.Active() || a.player.Ended() {
		if a.current.VideoID != "" {
			a.start(a.current)
		}
	} else {
		a.player.Resume()
		if a.current.IsEpisode() {
			a.beginEpisodeProgress(a.current, a.player.Position(), a.total)
		}
	}
	a.syncSystemMedia()
}

// pause holds the track where it is.
func (a *app) pause() {
	a.player.Pause()
	a.finishEpisodeProgress(false)
	a.syncSystemMedia()
}

// setShuffle turns shuffle on or off. Turning it on arranges the whole queue
// behind the track playing, which moves to the top, and the queue then plays
// in that order to its end, where auto-play takes over. Turning it off puts
// the queue back in the order it held, with the track playing where it was.
func (a *app) setShuffle(on bool) {
	a.clearQueueSelection()
	a.shuffle = on
	if on {
		a.queue.shuffleQueue()
	} else {
		a.queue.restoreQueue()
	}
	a.syncPreload()
	a.syncSystemMedia()
}

// setVolume sets the volume, from 0 to 100, and keeps it for the next run.
func (a *app) setVolume(v float64) {
	a.volume = min(max(v, 0), 100)
	if a.volume > 0 {
		a.muted = a.volume
	}
	if a.player != nil {
		a.player.SetVolume(a.mainPlaybackVolume())
	}
	a.settings.Volume = a.volume
	a.syncSystemMedia()
}

// speedFor is how fast item plays: an episode at the speed chosen for
// podcasts, anything else at the one chosen for music. Zero, the value a
// settings file has before a speed is chosen, is the track's own pace.
func (a *app) speedFor(item youtube.MusicItem) float64 {
	speed := a.settings.MusicSpeed
	if item.IsEpisode() {
		speed = a.settings.PodcastSpeed
	}
	if speed == 0 || math.IsNaN(speed) {
		return 1
	}
	return snapSpeed(speed)
}

// pitchFor is how many semitones sharp item plays, the same split as
// speedFor.
func (a *app) pitchFor(item youtube.MusicItem) float64 {
	pitch := a.settings.MusicPitch
	if item.IsEpisode() {
		pitch = a.settings.PodcastPitch
	}
	if math.IsNaN(pitch) {
		return 0
	}
	return snapPitch(pitch)
}

// snapSpeed rounds speed to the nearest thousandth and keeps it inside the
// speeds the player accepts.
func snapSpeed(speed float64) float64 {
	speed = math.Round(speed*1000) / 1000
	return min(max(speed, player.MinDragSpeed), player.MaxDragSpeed)
}

// snapPitch rounds semitones to the nearest tenth and keeps them inside an
// octave either way.
func snapPitch(semitones float64) float64 {
	semitones = math.Round(semitones*10) / 10
	return min(max(semitones, player.MinPitch), player.MaxPitch)
}

// applyCrossfade sends the crossfade length to the player, zero when it is off.
func (a *app) applyCrossfade() {
	var fade time.Duration
	if a.settings.Crossfade {
		fade = time.Duration(settings.ClampCrossfade(a.settings.CrossfadeSeconds)) * time.Second
	}
	a.player.SetCrossfade(fade)
}

// speedFineDrag is a Ctrl-drag of the speed slider still held, so later
// movement can be measured from where it began.
type speedFineDrag struct {
	key            string
	origin, anchor float64
}

// scaleSpeedDrag moves a Ctrl-drag of the speed slider by the factor in
// settings, from the speed where the drag began. absolute follows the
// pointer past either end of the track. A drag without Ctrl follows the
// pointer at the track's rate.
func (a *app) scaleSpeedDrag(key string, before, absolute float64, pressed, ctrl bool) float64 {
	if !pressed {
		if a.speedFine.key == key {
			a.speedFine.key = ""
		}
		return absolute
	}
	if a.speedFine.key != key {
		if !ctrl {
			return snapSpeed(absolute)
		}
		a.speedFine = speedFineDrag{key: key, origin: before, anchor: absolute}
	}
	factor := settings.ClampSpeedFine(a.settings.SpeedFine)
	return snapSpeed(a.speedFine.origin + (absolute-a.speedFine.anchor)*factor)
}

// setSpeed chooses how fast tracks like the current one play, podcast
// episodes or music, keeps the choice, and plays the current track at it.
func (a *app) setSpeed(speed float64) {
	a.setRate(&a.settings.MusicSpeed, &a.settings.PodcastSpeed, snapSpeed(speed))
}

// setSpeedFromSlider is the speed slider, including a drag past its ends.
// That choice stays for this track: a target tempo does not move it again.
func (a *app) setSpeedFromSlider(speed float64) {
	before := a.speedFor(a.current)
	a.setSpeed(speed)
	if a.speedFor(a.current) != before {
		a.noteSpeedTouched()
	}
}

// noteSpeedTouched remembers that the listener chose this track's speed.
func (a *app) noteSpeedTouched() {
	if a.current.VideoID != "" && !a.current.IsEpisode() {
		a.speedTouched = a.current.VideoID
	}
}

// applyTargetBPM sets the speed so the current track's tempo matches the
// target. It waits until that tempo is known, and it leaves a speed the
// listener chose for this track where they put it. The next track is free
// to match the target again.
func (a *app) applyTargetBPM() {
	if !a.settings.TargetBPMOn || a.settings.TargetBPM <= 0 || a.current.IsEpisode() || a.current.VideoID == "" {
		return
	}
	if a.speedTouched == a.current.VideoID {
		return
	}
	grid, ok := a.currentGrid()
	if !ok || grid.BPM <= 0 {
		return
	}
	a.setSpeed(a.settings.TargetBPM / grid.BPM)
}

// formatTargetBPM is the text of a target tempo. No target is a blank field.
func formatTargetBPM(v float64) string {
	v = settings.ClampTargetBPM(v)
	if v == 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// commitTargetBPM keeps the tempo typed into the playback panel. A blank
// field clears it. A value that is not a tempo puts the field back.
func (a *app) commitTargetBPM() {
	text := strings.TrimSpace(a.targetBPMText)
	if text == "" {
		a.settings.TargetBPM = 0
		a.targetBPMText = ""
		a.saveSettings()
		return
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		a.targetBPMText = formatTargetBPM(a.settings.TargetBPM)
		return
	}
	a.settings.TargetBPM = settings.ClampTargetBPM(v)
	a.targetBPMText = formatTargetBPM(a.settings.TargetBPM)
	a.saveSettings()
	a.applyTargetBPM()
}

// setPitch chooses how many semitones sharp tracks like the current one
// play, and plays the current track there.
func (a *app) setPitch(semitones float64) {
	a.setRate(&a.settings.MusicPitch, &a.settings.PodcastPitch, snapPitch(semitones))
}

// setRate stores value on the music or podcast setting for the track
// playing, and plays it at the rates now chosen.
func (a *app) setRate(music, podcast *float64, value float64) {
	chosen := music
	if a.current.IsEpisode() {
		chosen = podcast
	}
	if *chosen == value {
		return
	}
	*chosen = value
	a.saveSettings()
	a.applySpeed()
}

// resetPlaybackRate puts tracks like the current one back at their own
// pace and key.
func (a *app) resetPlaybackRate() {
	if a.current.IsEpisode() {
		a.settings.PodcastSpeed = 1
		a.settings.PodcastPitch = 0
	} else {
		a.settings.MusicSpeed = 1
		a.settings.MusicPitch = 0
	}
	a.saveSettings()
	a.applySpeed()
	a.noteSpeedTouched()
}

// applySpeed plays the current track at its speed and pitch. The audio takes
// the new rate as it plays, so this does not restart the decode or leave a
// gap. While the track's audio is on its way this is left to the work that
// finds it, which applies them once it plays.
func (a *app) applySpeed() {
	if a.stream.busy() {
		return
	}
	speed, pitch := a.speedFor(a.current), a.pitchFor(a.current)
	_ = a.player.SetPlayback(context.Background(), speed, pitch)
}

// setTimeStretch remembers which algorithm the speed slider uses and applies
// it to the stream that is playing.
func (a *app) setTimeStretch(name string) {
	switch name {
	case settings.TimeStretchPhaseVocoder:
		a.settings.TimeStretch = settings.TimeStretchPhaseVocoder
	case settings.TimeStretchOverlapAdd:
		a.settings.TimeStretch = settings.TimeStretchOverlapAdd
	default:
		a.settings.TimeStretch = ""
	}
	a.applyStretch()
	a.saveSettings()
}

// applyStretch publishes the saved time-stretch to the player.
func (a *app) applyStretch() {
	stretch := player.StretchBungee
	switch a.settings.TimeStretch {
	case settings.TimeStretchPhaseVocoder:
		stretch = player.StretchPhaseVocoder
	case settings.TimeStretchOverlapAdd:
		stretch = player.StretchOverlapAdd
	}
	a.player.SetStretch(stretch)
}

// toggleMute silences the player, or brings back the last volume above 0. With
// no such volume in this run, it unmutes to 40.
func (a *app) toggleMute() {
	switch {
	case a.volume > 0:
		a.muted = a.volume // the volume from settings at startup skips setVolume
		a.setVolume(0)
	case a.muted > 0:
		a.setVolume(a.muted)
	default:
		a.setVolume(40)
	}
}

// cycleRepeat goes from not repeating to repeating the queue to repeating the
// track and back.
func (a *app) cycleRepeat() {
	a.repeat = a.repeat.next()
	a.syncPreload()
	a.syncSystemMedia()
}

// setAudioCacheLimit changes the number of recently played audio files kept
// locally, evicting old files at once when the limit goes down.
func (a *app) setAudioCacheLimit(limit int) {
	a.settings.CacheSongs = audio.ValidLimit(limit)
	a.cacheSongsText = strconv.Itoa(a.settings.CacheSongs)
	cache, count := a.currentAudioCache(), a.settings.CacheSongs
	a.run(func() { cache.SetLimit(count) })
	a.saveSettings()
}

// parseDuration reads a "3:42" or "1:02:03" track length.
func parseDuration(text string) time.Duration {
	parts := strings.Split(strings.TrimSpace(text), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	total := time.Duration(0)
	for _, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 {
			return 0
		}
		total = total*60 + time.Duration(value)*time.Second
	}
	return total
}

// clock formats a position as "3:42" or "1:02:03".
func clock(d time.Duration) string {
	total := int(max(d, 0).Seconds())
	hours, minutes, seconds := total/3600, (total%3600)/60, total%60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}
