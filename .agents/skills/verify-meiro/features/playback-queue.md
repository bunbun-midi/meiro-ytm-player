# Playback and queue

A user plays a track, controls the player bar, edits the queue, and finds the same queue after a restart. A failing track says why and the queue moves on.

## Sub-features

- `play-click` plays the clicked track and fills the player bar.
- `play-queue` adds, removes, reorders and clears queue items from the panel and menus.
- `play-modes` covers repeat (off, queue, track) and shuffle.
- `play-seek` seeks, and hands over at the end of a track.
- `play-fail` shows a readable reason, skips up to `maxSkips`, and retries on Play.
- `play-autoplay` queues recommendations when the queue runs out.
- `play-skip-disliked` optionally skips tracks known to be disliked when advancing; explicit selections still play and unknown ratings are not skipped.
- `play-resume` restores the queue paused after a restart.
- `play-volume` keeps the mute button visible in narrow windows and reveals
  the vertical volume slider on hover.
- `play-speed` sets playback speed from 0.05× to 1.8× in steps of 0.001, and
  pitch from −12 to +12 semitones in steps of 0.1. Dragging either slider
  changes the sound immediately and does not interrupt playback. Holding
  Ctrl while dragging the speed slider moves it by the Ctrl-drag factor in
  Settings → Sound, a quarter of a normal drag until that factor is changed.
  Dragging the speed slider past either end keeps that same rate, down to
  0.01× or up to 4×. The pitch slider still stops at its ends.
  Buttons `0`, `+1` through `+12` and `−1` through `−12` set the pitch to that
  semitone; the one that matches stays highlighted. The numbers on `+10`,
  `+11`, `+12` and `−10`, `−11`, `−12` are shown in full. Under them,
  `Jump forward 1 measure`, `1/2`, `1/4`, `1/8`, `2`, `4` and `8`, and the
  matching `Jump back` buttons, move by that many measures of the detected
  tempo. `Snap to measures`, beside those rows, lands on the measure grid
  instead of adding the time to the current position. The buttons wait until
  BPM detection has a tempo for the track. That tempo is one grid for the
  whole track, taken from its steadiest stretch so an intro does not set it.
  The seek bar shows that BPM and the BPM at the current speed, to the right
  of the measure marks. `Target BPM` in the playback control, off until
  `Target BPM on` is switched on, sets the speed when a new track's tempo is
  found so the tempo at that speed matches the number. Moving `Playback speed`
  leaves that track at the speed it was moved to. `Download`, to the right of `Repeat`, saves the song
  that is playing, as `Artist - Song` in the format chosen under Settings → Sound.
  Songs and podcasts each remember
  both speed and pitch. A pitch change does not change the pace, and it does
  not play a second, delayed copy of the sound. The speed uses Bungee.
  At 1× and 0 st the recording is copied through. The stretch runs when the
  speed or the pitch leaves that, and the second voice is held at 0 st while
  its fader is closed.
  Settings → Sound → Time stretch can switch it to the phase vocoder or to
  overlap-add, and the change applies while a track is playing.
- `play-mini` shows and controls the mini player.
- `play-mini-navigation` opens an artist page from the mini player's track menu and returns to the main window.
- `play-metadata-links` opens individually linked artists and albums from the main player bar and Now Playing. Hover underlines names; Tab/Enter activates them. Now Playing closes with its usual animation before navigating. Audio, queue and position continue unchanged. Unknown destinations remain plain text; the notch and tray mini player retain their existing metadata presentation.
- `play-real-audio` decodes real audio through ffmpeg on the null device.
- `play-deck` is a second player. `Deck` on the player bar opens a dark cluster with a green readout and its own playlist. Right-click a track and choose `Add to deck`. The cluster is dragged by `Move deck`. The playlist is dragged by `Move deck playlist`. It starts underneath the cluster, and it also snaps above the cluster or to its right. While it is snapped it travels with the cluster. Pulling it away leaves it free, and dropping it near one of those edges snaps it back. The cluster has `Deck previous`, `Deck play`, `Deck pause`, `Deck stop`, `Deck next`, `Deck time`, `Deck volume`, `Deck speed` and `Deck pitch`, drawn as icons. `Deck time` and `Deck position` follow the deck while it plays, including when the main player is idle, and the next deck track starts when one ends. The deck uses the same player as the main one. `Deck values`, the triangle to the left of `Deck list`, shows the speed and pitch numbers under those sliders. The pitch reads `+12` or `-5`. Holding Alt and dragging `Deck pitch` moves it by whole semitones. `Deck crossfade` mixes the two players: the middle plays both at their own volumes, Main turns the deck down, and Deck turns the main player down. `Deck bass` is a small switch for the deck's own dynamic bass boost, with `Deck bass amount` beside it. Holding Ctrl while dragging a deck slider moves it by the Ctrl-drag factor in Settings → Sound. The sliders do not show a tip for that. A playlist row reads `Artist - Title`. `Deck EQ` is the parametric curve. Drag a point to change its frequency and gain. Hold Ctrl and drag it to change its Q. Click an empty part of the curve to add a point, and right-click a point to remove it, leaving at least one. `EQ after bass` puts that curve after the bass boost; off, it comes first. Both players use it, and a curve whose gains are all zero does no work. The first track added while the deck is idle starts, so it can be heard with the main player. Later tracks wait in the playlist. Closing the deck hides it and leaves its audio playing. A double-click on `Deck speed` sets it to `1.00×`, on `Deck pitch` sets it to `0`, and on `Deck crossfade` sets it to the middle. `Deck size`, to the left of `Deck values`, draws the cluster and playlist at 1.6× and a second click draws them at the usual size. `Resize deck playlist` changes the playlist's width, `Resize deck playlist height` its height, and `Resize deck playlist corner` both. A width that lands near the cluster's width takes that width. Deck play or pause is Ctrl+Shift+1, Deck previous is Ctrl+Shift+2, and Deck next is Ctrl+Shift+3.
- `play-local` drops audio files on the queue beside the rail. An mp3, m4a, aac, flac, wav, ogg, opus, wma, aiff or mp4 joins that queue and Up Next, titled from the file name, and plays from the file. Anything else in the drop is left out. The first file starts when the queue was empty.

## How to get to it (user POV)

- Click a track row. Click `Play` or `Shuffle` on an album, playlist or artist page.
- Use the player bar buttons `Playback history`, `Shuffle`, `Previous`, `Next`, `Repeat`, `Download`, `Waveform`, `Mute`, and the `Position` and `Volume` sliders. `Waveform`, to the left of `Mute`, opens a wide panel. Drag `Move waveform` to place it. The mouse wheel zooms the wave under the pointer, and a click seeks there. Hovering shows the bar and beat a click would land on, as the first two numbers of a bars.beats display, and the step from the current position, such as `+2.2 · 8.3`. With no tempo, the same line is two clock times. Settings → Sound → `Fade seeks on` fades that cut over a few milliseconds. Off, the cut is the zero crossings nearest the current time and the landing. A seek inside audio already decoded lands at once. A seek past what has been decoded restarts the decoder. `Playback history` lists recent plays. Right-click one and choose `Add Next` or `Add to Queue` to put that play back in the queue. Listening history does the same from a row's menu. With BPM detection on, `Measure starts` on the seek bar jumps to the nearest measure, and the tempo is written to the right of those marks.
- Click the speed button (it reads `1×` until you change it) and drag `Playback speed` or `Pitch in semitones`. The speed slider moves in steps of `0.001×`. The sound follows the slider while it moves, without a gap. Hold Ctrl while dragging `Playback speed` to move it by the Ctrl-drag factor. Dragging `Playback speed` past either end keeps that rate, down to `0.01×` or up to `4×`. `0`, `+1` through `+12` and `−1` through `−12` set the pitch to that semitone. `Normal` puts both back. `End` and `Home` on a focused slider reach its ends, `0.05×` and `1.8×`. `Target BPM` and `Target BPM on` sit in that panel. With the switch on, a new track's speed is set so its tempo matches the number, unless `Playback speed` was moved for that track. Music and podcasts keep separate values. `Detach` lifts the panel off the button so it can be dragged. `Second pitch` is an octave above the pitch slider until it is moved. `Second voice level` brings that copy in from the right. `Crossfade` trades the main voice for it; off, the main voice stays at full volume. `Dynamic bass boost on` and `Bass boost amount` sit under the fader. `Level` sits to the left of `Spectrum`, under that, and follows the peak. Under them, drag `Root note` up or down through the note names. The detected key, such as `A minor`, sits under the root once a song has been read. `Bass`, `Mid` and `High` show the note letter, the interval from that root, such as `+7 / -5` and `5th`, the frequency, and the cents from A440. `Pitch classes` marks the three notes on one octave. `Compressor on` sits under that, with `Threshold`, `Ratio`, `Attack`, `Release`, `Knee` and `Makeup`. The label of each slider sits close above it. The rail's `Playback` button, above `Settings`, opens the same panel.
- In a narrow window, hover `Mute` to reveal the vertical `Volume` slider;
  move onto the slider and drag it to adjust playback without losing the panel.
- Click `Up next` in the player bar, or `Open the player`, to open the player panel with `Up next`, `Lyrics` and `Related`.
- Open the tray mini player from the tray icon on macOS and Windows. On Linux, choose `Open Meiro` from the tray menu to restore the main window; Linux does not offer the tray mini player.
- In the mini player's queue, right-click a track and choose `Go to artist`. The flyout closes and the main window shows that artist's page.
- Right click a track for `Play next` and `Add to queue`.
- On `Playlists`, right-click a saved playlist and choose `Add Next`, `Add to Queue` or `Replace List` to put that whole list into the queue that is playing. The queue beside the rail is that same list. `All To Playlist` on a row there saves it; `Song to Playlist` adds the song, and typing narrows the playlist names. `Queue Next` and `Queue Last` on a row there leave the list where it is and mark the track `[1]`, `[2]` and so on, in blue. Those tracks play in that order before the rest of the list. The menu's rows are short and sit close to their labels.
- In the main player, click an artist or album name below the track title to open its page. Back returns to the page you came from. Metadata can use two lines; clipped links show their full name in a tooltip.
- In `Up next`, Cmd-click on macOS or Ctrl-click on Windows/Linux to select
  several tracks; Shift-click extends the selection. Drag a selected row to
  reorder the group, or right-click a row and choose `Remove N tracks`.
  The selection highlight follows the active theme, and the track playing is
  not removed.
- Press `Space`, `Cmd+Shift+L`, `Cmd+Shift+J`, `Cmd+Shift+R`, `Cmd+Shift+S`, and `Cmd+Shift+D` to download the song that is playing.
- Click `Deck`, beside `Download`, to open the second player. Right-click a track anywhere and choose `Add to deck`. Drag `Move deck` to move the buttons, and `Move deck playlist` to move the list. A list left against the buttons travels with them.
- With the queue beside the rail open, drop audio files onto it. They show in that list and in Up Next.

## Driving it with the headless tester

Preconditions:

- Use `a, r := playbackApp(t)`. It sets `AutoPlay` off and resolves streams through `r`, so a click needs no yt-dlp. Set `r.file` to a tone for real audio, as `TestPlayingATrackThroughToTheEnd` does with `ffmpeg -f lavfi -i sine=duration=1`.
- `a.router.Push("/album/MPREb_test")`, `tt := ui.NewTester(a.view, 1000, 700)`.

- **Notes.** Note detection starts off, so set `a.settings.NoteDetection = true` before expecting the readout. On a 1280×1600 window, `p.click("Playback", "panel")`. The route stays `/home`. `Level` is left of `Spectrum`. With detection on, the panel shows `Root note` reading `C`, a key line under it, plus `Bass`, `Mid` and `High` each with a note letter, and `Pitch classes`. `Dynamic bass boost on` is in the panel. Wheel up on `Root note` changes it to `C#` and sets `a.settings.RootNote` to 1. Wheel down from `C` wraps to `B`. Turning `Note detection on` off hides `Root note` and `Pitch classes`. Turning `Meters on` off hides `Level` and `Spectrum`. Settings → Sound, under Fade seeks, shows `Playback buffer` with `50 ms`, `100 ms`, `150 ms` and `200 ms` (starting at `100 ms`), then `Note detection on`, `Meters on`, `15 fps`, `30 fps` and `60 fps` (starting at `30 fps`), then `Level meter` with `Meter low`, `Meter mid` and `Meter high`. Advance about 400ms after opening Settings before reading that card.
- **Play.** `p.click("Album Track One", "playing")`. `r.asked("vid-3")` is true and the player bar shows the title.
- **Narrow volume.** Set `a.current` to a seeded track, make a 920x700
  `ui.NewTester(a.view, ...)`, and record the idle player bar. Move over
  `Mute` and record again: `Volume` appears with a taller-than-wide bound.
  Move onto and drag the slider, assert `a.volume` changes, then move away and
  check the slider closes. At 1280 pixels wide, `Volume` is horizontal and
  visible without hovering.
- **Next.** `p.click("Next", "next")`. The seeded album has one track, so Next stays on `vid-3`. Use a longer queue to see it move, and assert `a.current.VideoID`.
- **Manual queue.** With `RailExpanded` and three tracks in `a.queue`, right-click the second row and choose `Queue Next`, then right-click the third and choose `Queue Last`. The list order is unchanged, the rows show `[1]` and `[2]`, and `a.queue.next` is the second track. The menu entry `Play track` is shorter than 32px and narrower than 210px. Queue Next on the third track makes it `[1]` and the second `[2]`.
- **Queue panel.** `p.click("Up next", "bar")`, then check `a.nowPlaying.open`. The panel draws in its own view. Make a second window with `panel := newProof(t, ui.NewTester(a.nowPlayingView, 1000, 700))` and call `panel.step`. It shows `Lyrics`, `Related` and `Clear queue`. The header reads `Playing from` and the playlist on one line, and the source, `Auto-play` and the count sit the same distance apart. To edit, right-click a row (`tt.RightClickAt` its middle) and choose `Remove from queue`, or click `Clear queue`, as `TestEditingTheQueueFromItsPanel` does.
- **Failure.** Set `r.err["bad"] = errors.New("Video unavailable")` before the click. The bar shows `This track is no longer available.` or the skip notice.
- **Real audio.** Make a tone with `ffmpeg -f lavfi -i sine=duration=3`, set `r.file`, click the track, then loop `a.poll()` and `time.Sleep(10ms)` until `a.player.Position()` passes 500ms and `a.player.Playing()` is true. Then `p.step("heard")`. Verified: position reaches 700ms in under half a second.
- **Resume.** Mirror `TestPlaybackResumesWhereItWasLeft`. A second app on the same data comes back paused.
- **Lyrics.** In the player panel, `Lyrics` loads YouTube Music's timed lines, then LRCLIB's (`a.lyricsSource`, stubbed to nothing in `newTestApp`; set it to return `lrclib.Lyrics`). A track with timed lines shows `Synced` and `Static` chips; `Static` saves `StaticLyrics`. The lit line follows `a.playbackPosition()`, so set `a.total` as well as `a.scrub`, or the position slider clamps it back to 0. Use a window wider than 1180 to see the panel beside the player.
- **The same song twice.** Right-click a track and `Add to queue`, then play it and open `Up next`: the queue holds the song twice, and only one row is drawn as playing, with the tonal row and the dancing bars. The copy that does not play carries its `Remove … from the queue` button. `a.playingRow(item, songOptions{list: "queue", position: i})` is the rule: a queue row is picked out by its place, every other list by the song's ID.
- **Mini player.** `ui.NewTester(a.miniPlayer, miniWidth, miniHeight)`. `Nothing playing` shows when idle. The artwork, track details, scrubber and transport sit above a compact queue with its source; with a long queue, verify at least `Track e` is visible. Call `a.setMiniShown(true)` to load the panel, as opening the tray player does on macOS and Windows. Check the `Track a` and `Lyrics` bounds to confirm the vertical layout.
- **Open an artist from the mini player.** Call `a.setMiniShown(true)`, build both `a.view` and `a.miniPlayer` testers, then right-click a track in the mini player's queue and click `Go to artist`. The main tester shows the artist page and `a.nowPlaying.miniOpen` is false. The headless tester cannot confirm OS-level window focus.
- **Linux tray.** The minimal AppIndicator menu offers `Open Meiro` and `Quit`. `Open Meiro` restores the main window rather than creating a separate mini-player flyout. The tray also needs the AppIndicator runtime and a StatusNotifier-capable panel; see [Linux troubleshooting](../../../../README.md#troubleshooting).
- **Deck and a local file.** On a 1200×760 window, set `RailExpanded`, push `/search`, and advance about 400ms. Click the search placeholder, type `yor`, right-click `Suggested Song`, and click `Add to deck`. The route stays `/search`. The window shows `Move deck`, `Deck play`, `Deck pause`, `Deck stop`, `Deck speed`, `Deck pitch`, `Move deck playlist` and `Someone - Suggested Song`, and `a.deck` holds that one track. The playlist starts under the cluster (`a.deck.snapUnder`). Drag `Move deck playlist` down by 220px. Dropping it within 20px of the cluster's top, bottom or right edge snaps it there. After 220px down on this window, `a.deck.snapped` is false. Drag it up by the cluster height plus the playlist height (200px) and it snaps above. `Deck crossfade` at its middle leaves both players at their own volume; dragging it to the Deck end turns the main player down. `Deck values` shows `1.00×` under the speed slider. `Deck bass` turns on the deck's bass boost. On `Deck EQ`, drag the 1 kHz point and its frequency and gain change; hold Ctrl and drag it and its Q changes. `EQ after bass` starts on. With a current track and `openDownloads` pointed at a temp dir, `tt.Key(ui.Cmd|ui.Shift, ui.KeyD)` shows `Could not download` and the title when the resolver fails. Then drop an `.mp3` and a `.txt` on `The queue is empty`. The queue holds the mp3, titled from the file name, and the text file is absent. The fake resolver cannot play the deck's song, so the deck says it could not play. Hearing both players together needs the real device: on Windows they share one WASAPI mix.
- **Deck size, reset and shortcuts.** On a 1400×900 window, open the deck the same way. `Deck size` sits to the left of `Deck values`. One click makes `Move deck` about 1.6× as wide, and the next click returns that width. A double-click at 20% along `Deck speed`, 80% along `Deck pitch` and 85% along `Deck crossfade` leaves speed at 1, pitch at 0 and the crossfader at the middle. `Resize deck playlist`, dragged about 60px toward the cluster's width, leaves the playlist as wide as the cluster. Ctrl+Shift+1, Ctrl+Shift+2 and Ctrl+Shift+3 are Deck play or pause, Deck previous and Deck next, and they leave the search page where it was.

## Gotchas

- **Metadata links.** Use `/playlist/VLPL_metadata` in the fake for a song with two artist endpoints and an album in a separate column. Play `Linked Track` with `tonesApp(t, 30)`, then follow `Go to artist: Aurora Vale`, `Go to artist: Guest Artist` and `Go to album: Deep Focus` from both the bar and Now Playing (Tab/Enter too). Assert the route and destination contents, an advancing real player position, unchanged queue/seek version and no new stream resolution. Back must return to the playlist. Next to `Unlinked Track` removes links; Previous restores them, and playback errors still replace metadata. Render the notch and tray player to check neither acquired these links. Persist and reload the queue to verify destinations survive restart. The proof uses the preceding commit and the same canned renderer on both sides, so before fails because the links are absent.
- Player metadata preserves original runs and their IDs. Do not infer destinations from names, put an album ID in a track's `BrowseID` (which changes its primary target), or mutate shared byline parts. Non-credit runs, such as kind and play count, stay plain text.
- The null output consumes audio faster than real time. Keyboard traversal with the race detector can finish a 30 second tone before navigation completes; the metadata regression uses a 600 second tone so natural completion is not mistaken for a navigation interruption.

- Sound is not audible in a proof. "Playing" means `a.player.Position()` advanced and ffmpeg exited cleanly on the null device. Two players sharing the device is the Windows mix of every player on that device. A proof does not hear them.
- `tt.Key` presses and releases. The release frame turns `a.notice` into a toast and clears it, so a download shortcut is read with `HasText`, not `a.notice`.
- The deck's playlist starts under the cluster and re-snaps when it is dropped within 20px of the cluster's top, bottom or right edge. Drag it well clear of all three. The cluster is taller than 150px once the crossfader, bass and equaliser are on it, so measure `a.deck.clusterH` after a frame before choosing a drag. A headless drag's pointer events do not carry Ctrl or Alt, so they move a deck slider at the normal rate. The Ctrl-drag factor is the same one as the speed slider, checked on `scaleFineDrag`. Holding Ctrl on a real pointer moves the slider by that factor, and Ctrl-dragging an EQ point changes its Q. Holding Alt on a real pointer moves `Deck pitch` by whole semitones, checked on `pitchSemitone`. The deck clock copies `a.deckPlayer.Position()` into `a.deck.scrub` when the view builds, and `playbackDue` is what wakes that view while the main player is idle. A double-click is two clicks at the same point without advancing the clock. The click also moves the slider, and the release after it is what has to leave the resting value: speed `1`, pitch `0`, crossfader `0.5`. Click inside the track, not on its last few pixels, because the pitch readout changes width between the two clicks.
- The app readies the next track ahead of time, so `r.asked` for a later track can be true before it plays. Assert on `a.current.VideoID` and the screen.
- Without `r.file` the stream is a fake path, so the bar shows `Loading` and the position stays `0:00`. That proves what the app decided. A proof of sound needs `r.file`.
- Time based behavior (seek, handover) needs real sleeps. `a.sleep` is inline only for the app's own delays.
