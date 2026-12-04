# Announcements (experimental)

The remote can play a sound once through the bar, such as a voice assistant's
spoken answer from Home Assistant. It plays it through the bar's own Cast
receiver, as it does the [timer chime](TIMERS.md), and takes care of what a
Cast from elsewhere cannot:

- **No cuts when it wakes the bar.** The firmware always wakes in Smart Mode.
  Cast from elsewhere (Home Assistant's Cast entity, say), an answer that woke
  the bar was cut twice: the wake automation selected Standard (its gesture
  holds Mute), then, in Standard, the kept Front EQ was applied again (about
  2.2 s muted). For an announcement, the wake automation leaves the mode alone
  (status `ANNOUNCE_WAKE`, nothing remembered), and the kept EQ is not applied
  again while it runs. The bar plays it in Smart Mode.
- **A minimum volume, then the sound.** The bar is unmuted and turned up to
  `volume` if it is lower (never down) before the sound is loaded, once the bar
  is on, plus a short settle after a wake or a switch to Chromecast so that the
  start of the sound is not lost.
- **Back as it was, after a chosen delay.** After the sound and
  `restore_after_s` (0 for at once), the volume and mute, then standby or the
  previous source, go back as they were, as for the timer chime. An
  announcement within the delay plays at once, in the same session: the bar
  goes back once, to its state before the first one (useful when an assistant
  asks a question and the answer follows).

## Action

`POST /api/action` with `{"action":"announce","parameters":{…}}` (or
`bar91.announce.play`). The action queues the sound and returns at once; its
progress shows in the state.

| Parameter | Default | Meaning |
|---|---|---|
| `url` | required | `http` or `https` address the bar fetches, without credentials, 1024 characters at most |
| `content_type` | from the extension, else `audio/mpeg` | media type, such as `audio/mpeg` or `audio/wav` |
| `title` | `Announcement` | shown by Cast senders, 64 characters at most |
| `volume` | unchanged | minimum volume while it plays, 1 to 30: unmuted and raised, never lowered |
| `restore` | `true` | put the bar back afterwards; `false` leaves it on, on Chromecast |
| `restore_after_s` | `10` | delay before the bar is put back, 0 to 3600 s |
| `skip_on_tv` | `false` | refuse it while the bar is on TV, optical or HDMI (a film may be playing) |
| `settle_ms` | `1000` | wait after a wake or a switch to Chromecast, before the sound, 0 to 10000 ms |

Refused: an invalid parameter, a full queue (4 waiting), `skip_on_tv` on TV.

State: `extensions["bar91.announce"]`:

```json
{"status": "playing", "url": "http://…/answer.mp3", "title": "Announcement"}
```

`status` is `idle`, `queued`, `starting` (launch, wake, volume), `playing`,
`waiting` (with `restore_at_ms`, when the bar is put back) or `restoring`.
`error` keeps the last failure (the receiver could not fetch the address, a
timer chime or another control kept the bar busy) until an announcement plays.

## Order of things

1. The session starts: if the bar is in standby, the wake automation is told
   to leave this wake alone; the kept EQ waits in any case.
2. Under the action gate, like any control: the Cast launch (Default Media
   Receiver), which switches the bar to Chromecast and wakes it, then the wait
   for power-on, the volume and the settle. The gate is then released.
3. The sound is loaded once; `status` turns `playing` when the receiver says so.
4. When it finishes: the next queued announcement plays at once, or `waiting`
   for `restore_after_s`, then `restoring`.
5. The restore only acts from the announcement's own state: a source the owner
   picked meanwhile, another Cast app started since (music from a phone), or a
   bar turned off is left as it is. Power is never pressed twice within 6 s.
6. The session ends. If the bar is still on (the owner kept it, or `restore`
   is `false`), the wake is then handled like any other: Standard, or the
   remembered mode, unless the owner chose Standard or Smart meanwhile. The
   kept EQ follows once Standard audio plays.

Announcements and the timer chime share the Cast receiver, one sound at a
time: an announcement waits for a ringing chime (up to a minute), and a timer
that ends during an announcement shows its alarm without the chime.

## Home Assistant

The [Home Assistant integration](https://github.com/naonak/jbl-bar-toolkit-ha)
(0.15.0 and later) plays media on the bar's media player through this action:
`tts.speak` with the bar's media player, `media_player.play_media` (with or
without `announce`), and a `jbl_bar_91.announce` service with the parameters
above. A voice satellite that plays its answers on a speaker only needs that
entity as its target.

While an announcement runs, the state's [`ready`](READINESS.md) lists
`announcement` as pending.

## Limits

- Launching the receiver ends another Cast app (music cast from a phone); it
  does not resume afterwards, as with any Cast sender.
- The announcement plays in Smart Mode when it woke the bar.
- A sound plays 10 minutes at most: announcements, not music.
- The center level, when set, is applied again 4 s and 15 s after a wake, as
  after any wake; the voice may change level then.

## Tests

`announce_test.go`: from standby (order of the session, flags, volume, settle,
standby put back), from TV (source put back), `skip_on_tv`, an announcement
within the delay (played at once, one restore with the first volume), no
restore, a refused sound (error, bar still put back), a sound that never
started, the queue limit, parameters, the volume of a session, the wake left
alone then handled or kept, another Cast app left alone, and the load's
address, type and title with the start reported once. The server accepts a
control request up to 2 KiB.
