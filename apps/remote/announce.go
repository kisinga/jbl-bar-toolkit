package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Announcements (extension bar91.announce): a sound a client asks the bar to
// play once, such as a voice assistant's spoken answer from Home Assistant.
//
// Cast to the bar from elsewhere (Home Assistant's Cast entity), such a sound
// was cut twice when it woke the bar: the firmware always wakes in Smart Mode,
// so the wake automation selected Standard (its gesture holds Mute), then, in
// Standard, the kept Front EQ was applied again (about 2.2 s muted). The
// remote therefore plays announcements itself, through the bar's own Cast
// receiver, as it does the timer chime (timer_sound.go):
//   - from standby the wake is left alone (ANNOUNCE_WAKE): no gesture, no
//     mode remembered. The bar stays in Smart Mode, where the kept EQ waits;
//   - the kept EQ is not applied again while an announcement runs (the bar
//     was on in Standard: the switch to Chromecast drops the EQ);
//   - the volume is raised to a minimum, and the sound loaded once the bar
//     is on (plus a short settle after a wake or a source change);
//   - afterwards, after a free delay (restore_after_s, 0 for at once), the
//     volume, then standby or the previous source go back as they were. An
//     announcement queued meanwhile plays at once, in the same session, and
//     the bar goes back once, to its state before the first one.
//
// If the bar stays on afterwards (the owner picked a source meanwhile, or
// restore is false), the wake is then handled like any other (endQuiet).

const (
	announceQueueMax       = 4
	announceURLMax         = 1024
	announceTitleMax       = 64
	announceParametersMax  = 1536
	announceRestoreMaxS    = 3600
	announceRestoreDefault = 10 * time.Second
	// announceSettleDefault: after a wake or a switch to Chromecast, the wait
	// before the sound is loaded, so that its start is not lost while the
	// bar's audio comes up. To be measured on the bar; settle_ms overrides it.
	announceSettleDefault = time.Second
	announceSettleMaxMS   = 10000
	announceSetup         = 30 * time.Second // connect, launch, wake, volume, fetch
	announcePlayMax       = 10 * time.Minute // an announcement, not music
	announceGateWait      = 10 * time.Second // another control running
	announceBusyWait      = time.Minute      // a timer chime ringing
	announceRestoreBudget = 25 * time.Second // as for the timer sound
	announcePowerWait     = 6 * time.Second
)

var (
	errAnnounceQueueFull = errors.New("too many announcements waiting; try again shortly")
	errAnnounceOnTV      = errors.New("not played: the bar is on TV or HDMI (skip_on_tv)")
	contentTypePattern   = regexp.MustCompile(`^[a-z]+/[A-Za-z0-9.+-]+$`)
)

type announceRequest struct {
	URL, ContentType, Title string
	// Volume is the minimum volume while it plays (raised, never lowered;
	// the bar is unmuted); 0 leaves volume and mute alone.
	Volume       int
	Restore      bool
	RestoreAfter time.Duration
	SkipOnTV     bool
	Settle       time.Duration
}

// parseAnnounce reads {"url":"http://ha:8123/api/tts_proxy/x.mp3", ...}.
func parseAnnounce(data json.RawMessage) (announceRequest, error) {
	var p struct {
		URL           string `json:"url"`
		ContentType   string `json:"content_type"`
		Title         string `json:"title"`
		Volume        *int   `json:"volume"`
		Restore       *bool  `json:"restore"`
		RestoreAfterS *int   `json:"restore_after_s"`
		SkipOnTV      bool   `json:"skip_on_tv"`
		SettleMS      *int   `json:"settle_ms"`
	}
	if err := extensionParametersUpTo(data, &p, announceParametersMax); err != nil {
		return announceRequest{}, err
	}
	r := announceRequest{Restore: true, RestoreAfter: announceRestoreDefault, SkipOnTV: p.SkipOnTV, Settle: announceSettleDefault}
	var err error
	if r.URL, err = announceURL(p.URL); err != nil {
		return announceRequest{}, err
	}
	r.ContentType = strings.TrimSpace(p.ContentType)
	if r.ContentType == "" {
		r.ContentType = guessAudioType(r.URL)
	} else if len(r.ContentType) > 64 || !contentTypePattern.MatchString(r.ContentType) {
		return announceRequest{}, errors.New("content_type: a media type such as audio/mpeg")
	}
	r.Title = "Announcement"
	if title := strings.TrimSpace(p.Title); title != "" {
		if len([]rune(title)) > announceTitleMax || strings.IndexFunc(title, unicode.IsControl) >= 0 {
			return announceRequest{}, fmt.Errorf("title: %d characters at most, on one line", announceTitleMax)
		}
		r.Title = title
	}
	if p.Volume != nil {
		if *p.Volume < 1 || *p.Volume > timerSoundVolumeMax {
			return announceRequest{}, fmt.Errorf("volume: 1 to %d", timerSoundVolumeMax)
		}
		r.Volume = *p.Volume
	}
	if p.Restore != nil {
		r.Restore = *p.Restore
	}
	if p.RestoreAfterS != nil {
		if *p.RestoreAfterS < 0 || *p.RestoreAfterS > announceRestoreMaxS {
			return announceRequest{}, fmt.Errorf("restore_after_s: 0 to %d", announceRestoreMaxS)
		}
		r.RestoreAfter = time.Duration(*p.RestoreAfterS) * time.Second
	}
	if p.SettleMS != nil {
		if *p.SettleMS < 0 || *p.SettleMS > announceSettleMaxMS {
			return announceRequest{}, fmt.Errorf("settle_ms: 0 to %d", announceSettleMaxMS)
		}
		r.Settle = time.Duration(*p.SettleMS) * time.Millisecond
	}
	return r, nil
}

// announceURL accepts an http(s) address the bar can fetch: no credentials,
// no spaces or control characters.
func announceURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("provide the url of the sound")
	}
	if len(raw) > announceURLMax || strings.IndexFunc(raw, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return "", fmt.Errorf("url: %d characters at most, without spaces", announceURLMax)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", errors.New("url: an http or https address the bar can reach, without credentials")
	}
	return raw, nil
}

// guessAudioType names the media type from the address' extension; Home
// Assistant's spoken answers are MP3 by default.
func guessAudioType(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return "audio/mpeg"
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".wav":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	case ".ogg", ".oga", ".opus":
		return "audio/ogg"
	case ".m4a", ".mp4":
		return "audio/mp4"
	case ".aac":
		return "audio/aac"
	}
	return "audio/mpeg"
}

// announceStatus is what the page and Home Assistant see.
type announceStatus struct {
	// Status: idle, queued, starting, playing, waiting (to put the bar
	// back), restoring.
	Status string `json:"status"`
	URL    string `json:"url,omitempty"`
	Title  string `json:"title,omitempty"`
	Queued int    `json:"queued,omitempty"`
	// RestoreAtMS: when the bar is put back (Unix ms), while waiting.
	RestoreAtMS int64 `json:"restore_at_ms,omitempty"`
	// Error: the last announcement that failed, until the next one plays.
	Error string `json:"error,omitempty"`
}

// then merges two volume changes of one session: the first volume recorded
// is the one put back.
func (c volumeChange) then(next volumeChange) volumeChange {
	if c.volume == nil {
		c.volume = next.volume
	}
	c.unmuted = c.unmuted || next.unmuted
	return c
}

// announcePorts are the announcer's ends; tests replace them.
type announcePorts struct {
	snapshot func() state
	// hold takes the action gate for the launch and the volume.
	hold func(ctx context.Context, limit time.Duration) (release func(), report func(string), ok bool)
	// busy takes castSoundBusy (a timer chime may be ringing).
	busy func(ctx context.Context, limit time.Duration) (unlock func(), ok bool)
	// play plays media once through the bar's Cast receiver, calling
	// prepare after the launch and before the load.
	play        func(ctx context.Context, media castSound, prepare func()) error
	waitPowerOn func(ctx context.Context, limit time.Duration)
	raise       func(ctx context.Context, minimum int) volumeChange
	// restore puts the volume back, then standby (action "power") or the
	// source (barRestoreOps); it reports success.
	restore func(ctx context.Context, action, input string, volume volumeChange) bool
	// quiet marks the session: wake (the bar was woken from standby: the
	// wake automation leaves it alone) and eq (the kept EQ waits).
	quiet   func(wake, eq bool)
	sleep   func(ctx context.Context, d time.Duration)
	now     func() time.Time
	publish func()
	logf    func(string, ...any)
}

// announcer plays the queued announcements, one session at a time.
type announcer struct {
	ports   announcePorts
	mu      sync.Mutex
	queue   []announceRequest
	pending chan struct{} // a request was queued
	status  announceStatus
}

func newAnnouncer(p announcePorts) *announcer {
	if p.logf == nil {
		p.logf = func(string, ...any) {}
	}
	if p.publish == nil {
		p.publish = func() {}
	}
	if p.now == nil {
		p.now = time.Now
	}
	return &announcer{ports: p, pending: make(chan struct{}, 1), status: announceStatus{Status: "idle"}}
}

// Status is the announcer's state, for the page and Home Assistant.
func (a *announcer) Status() announceStatus {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.status
	s.Queued = len(a.queue)
	return s
}

func (a *announcer) set(change func(*announceStatus)) {
	a.mu.Lock()
	change(&a.status)
	a.mu.Unlock()
	a.ports.publish()
}

// Enqueue queues r. It refuses it when the queue is full, or with skip_on_tv
// while the bar is on TV or HDMI (the bar is not on Chromecast for an
// announcement then: the owner watches something).
func (a *announcer) Enqueue(r announceRequest) error {
	if r.SkipOnTV && watchingTV(a.ports.snapshot()) {
		return errAnnounceOnTV
	}
	a.mu.Lock()
	if len(a.queue) >= announceQueueMax {
		a.mu.Unlock()
		return errAnnounceQueueFull
	}
	a.queue = append(a.queue, r)
	if a.status.Status == "idle" {
		a.status.Status = "queued"
	}
	a.mu.Unlock()
	select {
	case a.pending <- struct{}{}:
	default:
	}
	return nil // the action's reply carries the queued state
}

func (a *announcer) take() (announceRequest, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.queue) == 0 {
		return announceRequest{}, false
	}
	r := a.queue[0]
	a.queue = a.queue[1:]
	return r, true
}

// next waits for a queued request, up to limit (forever when limit < 0).
func (a *announcer) next(ctx context.Context, limit time.Duration) (announceRequest, bool) {
	var timeout <-chan time.Time
	if limit >= 0 {
		t := time.NewTimer(limit)
		defer t.Stop()
		timeout = t.C
	}
	for {
		if r, ok := a.take(); ok {
			return r, true
		}
		select {
		case <-ctx.Done():
			return announceRequest{}, false
		case <-timeout:
			return a.take()
		case <-a.pending:
		}
	}
}

// Run plays the announcements until ctx ends.
func (a *announcer) Run(ctx context.Context) {
	for {
		r, ok := a.next(ctx, -1)
		if !ok {
			return
		}
		a.session(ctx, r)
	}
}

// session plays r and those queued while it plays or waits, then puts the
// bar back once, as it was before r.
func (a *announcer) session(ctx context.Context, r announceRequest) {
	before := a.ports.snapshot()
	if !before.Available {
		a.set(func(s *announceStatus) {
			*s = announceStatus{Status: "idle", Error: "the bar is not available"}
		})
		a.ports.logf("Announcement: not played, the bar is not available")
		return
	}
	woke := before.Power == "Standby"
	a.ports.quiet(woke, true)
	defer a.ports.quiet(false, false)
	var volume volumeChange
	for {
		volume = volume.then(a.play(ctx, r))
		if next, ok := a.take(); ok {
			r = next
			continue
		}
		// The service stopping: the bar is left as it is (a restore could
		// wait a minute for a timer chime).
		if !r.Restore || ctx.Err() != nil {
			break
		}
		at := a.ports.now().Add(r.RestoreAfter)
		a.set(func(s *announceStatus) { s.Status, s.RestoreAtMS = "waiting", at.UnixMilli() })
		if next, ok := a.next(ctx, r.RestoreAfter); ok {
			r = next
			continue
		}
		if ctx.Err() == nil {
			a.restore(before, volume)
		}
		break
	}
	a.set(func(s *announceStatus) { s.Status, s.URL, s.Title, s.RestoreAtMS = "idle", "", "", 0 })
}

// play plays one announcement; it returns the volume change to put back.
func (a *announcer) play(ctx context.Context, r announceRequest) volumeChange {
	var volume volumeChange
	fail := func(err error) volumeChange {
		if ctx.Err() != nil {
			return volume // the service stops
		}
		a.ports.logf("Announcement: %v", err)
		a.set(func(s *announceStatus) { s.Error = err.Error() })
		return volume
	}
	a.set(func(s *announceStatus) {
		s.Status, s.URL, s.Title, s.RestoreAtMS = "starting", r.URL, r.Title, 0
	})
	unlock, ok := a.ports.busy(ctx, announceBusyWait)
	if !ok {
		return fail(errors.New("not played: a timer sound kept the bar busy"))
	}
	defer unlock()
	// The launch (which switches the source and may wake the bar) and the
	// volume run under the action gate, like any control, so that they do
	// not interleave with an EQ change or the wake automation; the sound
	// then plays without it.
	release, report, ok := a.ports.hold(ctx, announceGateWait)
	if !ok {
		return fail(errors.New("not played: another control kept the bar busy"))
	}
	var free sync.Once
	unhold := func() { free.Do(release) }
	defer unhold()
	report("Playing an announcement")
	now := a.ports.snapshot()
	settle := now.Power != "On" || now.Input != "Chromecast"
	prepare := func() {
		defer unhold()
		a.ports.waitPowerOn(ctx, announcePowerWait)
		if r.Volume > 0 {
			volume = a.ports.raise(ctx, r.Volume)
		}
		if settle && r.Settle > 0 {
			a.ports.sleep(ctx, r.Settle)
		}
	}
	started := false
	media := castSound{URL: r.URL, ContentType: r.ContentType, Title: r.Title, Started: func() {
		started = true
		a.set(func(s *announceStatus) { s.Status, s.Error = "playing", "" })
	}}
	playCtx, cancel := context.WithTimeout(ctx, announceSetup+announcePlayMax)
	err := a.ports.play(playCtx, media, prepare)
	cancel()
	unhold()
	switch {
	case err == errCastSoundFailed:
		return fail(errors.New("the bar's Cast receiver could not play the sound; check that the bar can reach its address"))
	case err != nil && ctx.Err() == nil:
		return fail(err)
	case err == nil && !started:
		return fail(errors.New("the sound ended before it played"))
	}
	return volume
}

// restore puts the bar back as it was before the session: volume and mute,
// then standby or its previous source. The sound's own state only: a source
// the owner picked meanwhile is left as it is.
func (a *announcer) restore(before state, volume volumeChange) {
	action := restoreAction(before.Input)
	if before.Power == "Standby" {
		action = "power"
	} else if before.Power != "On" {
		action = ""
	}
	if volume == (volumeChange{}) && action == "" {
		return
	}
	a.set(func(s *announceStatus) { s.Status, s.RestoreAtMS = "restoring", 0 })
	ctx, cancel := context.WithTimeout(context.Background(), announceBusyWait+announceRestoreBudget)
	defer cancel()
	unlock, ok := a.ports.busy(ctx, announceBusyWait)
	if !ok {
		a.ports.logf("Announcement: the bar was not put back, a timer sound kept it busy")
		return
	}
	defer unlock()
	restoreCtx, done := context.WithTimeout(ctx, announceRestoreBudget)
	defer done()
	if !a.ports.restore(restoreCtx, action, before.Input, volume) {
		a.ports.logf("Announcement: the bar could not be put back (%s); it stays as it is", action)
	}
}

// lockWithin takes mu, waiting up to limit; it gives up when ctx ends.
func lockWithin(ctx context.Context, mu *sync.Mutex, limit time.Duration) (func(), bool) {
	end := time.Now().Add(limit)
	for ctx.Err() == nil {
		if mu.TryLock() {
			return mu.Unlock, true
		}
		if !time.Now().Before(end) {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(holdForPoll):
		}
	}
	return nil, false
}
