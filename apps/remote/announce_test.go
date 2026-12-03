package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAnnounceBar models the bar for the announcer: the Cast launch wakes it
// and switches it to Chromecast, as on the owner's bar (10 Nov 2026).
type fakeAnnounceBar struct {
	mu           sync.Mutex
	power, input string
	volume       int
	events       []string
	wake, eq     bool
	wakeSeen     bool // the wake flag was set while a sound played
	playErr      error
	noStart      bool
	held         int // the gate is held
	restored     chan struct{}
}

func (b *fakeAnnounceBar) log(format string, args ...any) {
	b.mu.Lock()
	b.events = append(b.events, fmt.Sprintf(format, args...))
	b.mu.Unlock()
}

func (b *fakeAnnounceBar) Events() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.events...)
}

func (b *fakeAnnounceBar) ports() announcePorts {
	return announcePorts{
		snapshot: func() state {
			b.mu.Lock()
			defer b.mu.Unlock()
			return state{Available: true, Power: b.power, Input: b.input}
		},
		hold: func(context.Context, time.Duration) (func(), func(string), bool) {
			b.mu.Lock()
			b.held++
			b.mu.Unlock()
			b.log("hold")
			return func() {
				b.mu.Lock()
				b.held--
				b.mu.Unlock()
				b.log("release")
			}, func(string) {}, true
		},
		busy: func(context.Context, time.Duration) (func(), bool) { return func() {}, true },
		play: func(ctx context.Context, media castSound, prepare func()) error {
			b.mu.Lock()
			b.power, b.input = "On", "Chromecast"
			b.mu.Unlock()
			b.log("launch")
			if prepare != nil {
				prepare()
			}
			if b.playErr != nil {
				return b.playErr
			}
			b.mu.Lock()
			if b.wake {
				b.wakeSeen = true
			}
			b.mu.Unlock()
			b.log("load %s %s", media.URL, media.ContentType)
			if !b.noStart {
				media.Started()
			}
			return nil
		},
		waitPowerOn: func(context.Context, time.Duration) { b.log("power on") },
		raise: func(_ context.Context, minimum int) volumeChange {
			b.mu.Lock()
			defer b.mu.Unlock()
			var c volumeChange
			if b.volume < minimum {
				was := b.volume
				c.volume = &was
				b.volume = minimum
			}
			b.events = append(b.events, fmt.Sprintf("volume %d", b.volume))
			return c
		},
		restore: func(_ context.Context, action, input string, volume volumeChange) bool {
			b.mu.Lock()
			if volume.volume != nil {
				b.volume = *volume.volume
			}
			switch action {
			case "power":
				b.power = "Standby"
			case "input_tv":
				b.input = "TV / ARC"
			}
			b.events = append(b.events, fmt.Sprintf("restore %s %s volume %d", action, input, b.volume))
			b.mu.Unlock()
			if b.restored != nil {
				b.restored <- struct{}{}
			}
			return true
		},
		quiet: func(wake, eq bool) {
			b.mu.Lock()
			b.wake, b.eq = wake, eq
			b.mu.Unlock()
			b.log("quiet wake=%v eq=%v", wake, eq)
		},
		sleep: func(_ context.Context, d time.Duration) { b.log("settle %v", d) },
	}
}

func announceRequestFor(t *testing.T, raw string) announceRequest {
	t.Helper()
	r, err := parseAnnounce(json.RawMessage(raw))
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return r
}

// runAnnouncer starts the announcer and waits until it is idle again with an
// empty queue after the requests.
func runAnnouncer(t *testing.T, b *fakeAnnounceBar, requests ...string) *announcer {
	t.Helper()
	a := newAnnouncer(b.ports())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	for _, raw := range requests {
		if err := a.Enqueue(announceRequestFor(t, raw)); err != nil {
			t.Fatal(err)
		}
	}
	waitAnnouncerIdle(t, a)
	return a
}

func waitAnnouncerIdle(t *testing.T, a *announcer) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if s := a.Status(); s.Status == "idle" && s.Queued == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("not idle: %+v", a.Status())
}

func indexOf(events []string, prefix string) int {
	for i, e := range events {
		if strings.HasPrefix(e, prefix) {
			return i
		}
	}
	return -1
}

// From standby: no Standard gesture and no EQ meanwhile (quiet), the volume
// raised and a settle before the load, then volume and standby put back.
func TestAnnounceFromStandby(t *testing.T) {
	b := &fakeAnnounceBar{power: "Standby", input: "HDMI", volume: 5}
	a := runAnnouncer(t, b, `{"url":"http://10.0.0.5:8123/api/tts_proxy/abc.mp3","volume":12,"restore_after_s":0}`)
	e := b.Events()
	order := []string{"quiet wake=true eq=true", "hold", "launch", "power on", "volume 12", "settle 1s", "release", "load http://10.0.0.5:8123/api/tts_proxy/abc.mp3 audio/mpeg", "restore power HDMI volume 5", "quiet wake=false eq=false"}
	last := -1
	for _, want := range order {
		i := indexOf(e, want)
		if i <= last {
			t.Fatalf("%q out of order in %v", want, e)
		}
		last = i
	}
	if !b.wakeSeen || b.wake || b.eq || b.power != "Standby" || b.held != 0 {
		t.Fatalf("wake seen %v, flags %v %v, power %s, held %d", b.wakeSeen, b.wake, b.eq, b.power, b.held)
	}
	if s := a.Status(); s.Error != "" || s.URL != "" {
		t.Fatalf("status %+v", s)
	}
}

// Already on (TV): the EQ waits but the wake automation has nothing to leave
// alone; the TV source comes back afterwards.
func TestAnnounceFromTVPutsTheSourceBack(t *testing.T) {
	b := &fakeAnnounceBar{power: "On", input: "TV / ARC", volume: 20}
	runAnnouncer(t, b, `{"url":"https://ha.local/x.wav","volume":12,"restore_after_s":0}`)
	e := b.Events()
	if indexOf(e, "quiet wake=false eq=true") < 0 || indexOf(e, "restore input_tv TV / ARC volume 20") < 0 || indexOf(e, "load https://ha.local/x.wav audio/wav") < 0 {
		t.Fatalf("events %v", e)
	}
	if b.input != "TV / ARC" || b.volume != 20 {
		t.Fatalf("input %s volume %d", b.input, b.volume)
	}
}

func TestAnnounceSkipOnTV(t *testing.T) {
	b := &fakeAnnounceBar{power: "On", input: "HDMI"}
	a := newAnnouncer(b.ports())
	if err := a.Enqueue(announceRequestFor(t, `{"url":"http://x/y.mp3","skip_on_tv":true}`)); !errors.Is(err, errAnnounceOnTV) {
		t.Fatalf("%v", err)
	}
	b.input = "Bluetooth"
	if err := a.Enqueue(announceRequestFor(t, `{"url":"http://x/y.mp3","skip_on_tv":true}`)); err != nil {
		t.Fatal(err)
	}
}

// A second answer within the delay plays at once; the bar goes back once, to
// its state before the first, with the first volume.
func TestAnnounceWithinTheDelayPlaysAtOnce(t *testing.T) {
	b := &fakeAnnounceBar{power: "Standby", input: "Chromecast", volume: 4, restored: make(chan struct{}, 4)}
	a := newAnnouncer(b.ports())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.Run(ctx)
	if err := a.Enqueue(announceRequestFor(t, `{"url":"http://x/1.mp3","volume":10,"restore_after_s":3600}`)); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(5 * time.Second)
	for a.Status().Status != "waiting" && time.Now().Before(end) {
		time.Sleep(5 * time.Millisecond)
	}
	if s := a.Status(); s.Status != "waiting" || s.RestoreAtMS == 0 || s.URL != "http://x/1.mp3" {
		t.Fatalf("status %+v", s)
	}
	if err := a.Enqueue(announceRequestFor(t, `{"url":"http://x/2.mp3","volume":15,"restore_after_s":0}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.restored:
	case <-time.After(5 * time.Second):
		t.Fatalf("not put back: %v", b.Events())
	}
	waitAnnouncerIdle(t, a)
	e := b.Events()
	restores := 0
	for _, ev := range e {
		if strings.HasPrefix(ev, "restore") {
			restores++
		}
	}
	if restores != 1 || indexOf(e, "restore power Chromecast volume 4") < 0 || indexOf(e, "load http://x/2.mp3") < indexOf(e, "load http://x/1.mp3") {
		t.Fatalf("events %v", e)
	}
	// One session: the wake flag set once, cleared once.
	if strings.Count(strings.Join(e, "|"), "quiet wake=true") != 1 {
		t.Fatalf("events %v", e)
	}
}

func TestAnnounceWithoutRestore(t *testing.T) {
	b := &fakeAnnounceBar{power: "Standby", input: "HDMI", volume: 3}
	runAnnouncer(t, b, `{"url":"http://x/y.mp3","volume":8,"restore":false}`)
	e := b.Events()
	if indexOf(e, "restore") >= 0 || b.power != "On" || b.wake || b.eq {
		t.Fatalf("events %v, power %s", e, b.power)
	}
}

// A sound the receiver refuses: the error shows, and the bar still goes back.
func TestAnnounceFailureStillPutsTheBarBack(t *testing.T) {
	b := &fakeAnnounceBar{power: "Standby", input: "HDMI", volume: 3, playErr: errCastSoundFailed}
	a := runAnnouncer(t, b, `{"url":"http://unreachable/y.mp3","volume":8,"restore_after_s":0}`)
	if s := a.Status(); !strings.Contains(s.Error, "could not play") {
		t.Fatalf("status %+v", s)
	}
	if indexOf(b.Events(), "restore power HDMI volume 3") < 0 {
		t.Fatalf("events %v", b.Events())
	}
	// The next one that plays clears the error.
	b.playErr = nil
	if err := a.Enqueue(announceRequestFor(t, `{"url":"http://x/y.mp3","restore_after_s":0}`)); err != nil {
		t.Fatal(err)
	}
	waitAnnouncerIdle(t, a)
	if s := a.Status(); s.Error != "" {
		t.Fatalf("status %+v", s)
	}
}

func TestAnnounceNeverStarted(t *testing.T) {
	b := &fakeAnnounceBar{power: "On", input: "Chromecast", noStart: true}
	a := runAnnouncer(t, b, `{"url":"http://x/y.mp3","restore_after_s":0}`)
	if s := a.Status(); !strings.Contains(s.Error, "before it played") {
		t.Fatalf("status %+v", s)
	}
}

func TestAnnounceQueueIsBounded(t *testing.T) {
	a := newAnnouncer((&fakeAnnounceBar{power: "On", input: "Chromecast"}).ports())
	r := announceRequestFor(t, `{"url":"http://x/y.mp3"}`)
	for i := 0; i < announceQueueMax; i++ {
		if err := a.Enqueue(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Enqueue(r); !errors.Is(err, errAnnounceQueueFull) {
		t.Fatalf("%v", err)
	}
	if s := a.Status(); s.Status != "queued" || s.Queued != announceQueueMax {
		t.Fatalf("status %+v", s)
	}
}

func TestAnnounceParameters(t *testing.T) {
	r := announceRequestFor(t, `{"url":"http://10.0.0.5:8123/api/tts_proxy/abc.mp3"}`)
	if r.ContentType != "audio/mpeg" || r.Title != "Announcement" || r.Volume != 0 || !r.Restore || r.RestoreAfter != 10*time.Second || r.SkipOnTV || r.Settle != time.Second {
		t.Fatalf("defaults %+v", r)
	}
	r = announceRequestFor(t, `{"url":"https://ha/x?token=1","content_type":"audio/flac","title":"Réponse","volume":30,"restore":false,"restore_after_s":0,"skip_on_tv":true,"settle_ms":0}`)
	if r.ContentType != "audio/flac" || r.Title != "Réponse" || r.Volume != 30 || r.Restore || r.RestoreAfter != 0 || !r.SkipOnTV || r.Settle != 0 {
		t.Fatalf("chosen %+v", r)
	}
	for in, want := range map[string]string{"http://h/a.WAV": "audio/wav", "http://h/a.ogg": "audio/ogg", "http://h/a.m4a": "audio/mp4", "http://h/a.flac?x=1": "audio/flac", "http://h/a": "audio/mpeg"} {
		if got := guessAudioType(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
	long := `{"url":"http://h/` + strings.Repeat("a", announceURLMax) + `.mp3"}`
	for _, in := range []string{`{}`, `{"url":""}`, `{"url":"ftp://h/a.mp3"}`, `{"url":"file:///etc/passwd"}`, `{"url":"http:///a.mp3"}`,
		`{"url":"http://user:pw@h/a.mp3"}`, `{"url":"http://h/a b.mp3"}`, long, `{"url":"http://h/a.mp3","volume":0}`, `{"url":"http://h/a.mp3","volume":31}`,
		`{"url":"http://h/a.mp3","restore_after_s":-1}`, `{"url":"http://h/a.mp3","restore_after_s":3601}`, `{"url":"http://h/a.mp3","settle_ms":10001}`,
		`{"url":"http://h/a.mp3","content_type":"music"}`, `{"url":"http://h/a.mp3","title":"a\nb"}`, `{"url":"http://h/a.mp3","loud":true}`} {
		if _, err := parseAnnounce(json.RawMessage(in)); err == nil {
			t.Errorf("%.80s accepted", in)
		}
	}
	// A Home Assistant address of a typical length fits.
	ha := `{"url":"http://10.0.0.5:8123/api/tts_proxy/` + strings.Repeat("f", 300) + `_fr-fr_0123456789_tts.cloud.mp3","volume":12,"restore_after_s":10}`
	if _, err := parseAnnounce(json.RawMessage(ha)); err != nil {
		t.Fatal(err)
	}
}

func TestVolumeChangesOfASessionKeepTheFirstVolume(t *testing.T) {
	four, ten := 4, 10
	c := volumeChange{}.then(volumeChange{volume: &four}).then(volumeChange{volume: &ten, unmuted: true})
	if c.volume == nil || *c.volume != 4 || !c.unmuted {
		t.Fatalf("%+v", c)
	}
	c = volumeChange{}.then(volumeChange{}).then(volumeChange{volume: &ten})
	if c.volume == nil || *c.volume != 10 {
		t.Fatalf("%+v", c)
	}
}

// A wake by an announcement: nothing applied or remembered while it plays.
// If the bar then stays on, the wake is handled like any other; a mode the
// owner chose meanwhile is kept.
func TestAnnounceWakeLeftAloneThenHandled(t *testing.T) {
	s := wakeSample{identity: "native:1", power: 1, system: 0, mode: 3, source: 2, idle: true}
	var w wakeTracker
	w.observeFor(s, false)
	w.handled, w.quiet = true, "ANNOUNCE_WAKE"
	for i := 0; i < 70; i++ {
		if status, apply := w.observeFor(s, false); status != "ANNOUNCE_WAKE" || apply {
			t.Fatalf("%s %v", status, apply)
		}
		if _, kept := w.settle(s); kept {
			t.Fatal("a mode remembered during an announcement")
		}
	}
	w.endQuiet()
	applied := false
	for i := 0; i < 4 && !applied; i++ {
		_, applied = w.observeFor(s, false)
	}
	if !applied {
		t.Fatal("Standard not applied once the announcement left the bar on")
	}
	// A choice made during the announcement wins.
	var m wakeTracker
	m.observeFor(s, false)
	m.handled, m.quiet = true, "ANNOUNCE_WAKE"
	m.chosen(3)
	m.endQuiet()
	for i := 0; i < 5; i++ {
		if status, apply := m.observeFor(s, false); status != "MANUAL_MODE_THIS_WAKE" || apply {
			t.Fatalf("%s %v", status, apply)
		}
	}
	// Ending the quiet of an ordinary wake changes nothing.
	var n wakeTracker
	n.handled = true
	n.endQuiet()
	if !n.handled || n.manual {
		t.Fatalf("%+v", n)
	}
}

// After a sound, another Cast app started since (music from a phone) is the
// owner's: the bar is neither turned off nor switched.
func TestRestoreLeavesAnotherCastApp(t *testing.T) {
	bar := &fakeRestoreBar{power: "On", input: "Chromecast"}
	ops := bar.ops()
	ops.snapshot = func() state {
		return state{Power: bar.power, Input: bar.input, Streaming: &streamState{Cast: &CastSnapshot{AppID: "CC32E753", PlayerState: "PLAYING"}}}
	}
	if !ops.restore(context.Background(), "power", "HDMI") || len(bar.keys) != 0 || bar.power != "On" {
		t.Fatalf("keys %v, power %s", bar.keys, bar.power)
	}
	// The remote's own receiver, idle after the sound: put back.
	ops.snapshot = func() state {
		return state{Power: bar.power, Input: bar.input, Streaming: &streamState{Cast: &CastSnapshot{AppID: castDefaultReceiver, PlayerState: "IDLE"}}}
	}
	if !ops.restore(context.Background(), "power", "HDMI") || bar.power != "Standby" {
		t.Fatalf("keys %v, power %s", bar.keys, bar.power)
	}
}

// A short sound that finishes without a PLAYING report still counts as
// played.
func TestCastPlayMediaShortSoundCountsAsStarted(t *testing.T) {
	client, receiver := net.Pipe()
	go func() {
		out := make(chan []byte, 16)
		go func() {
			for frame := range out {
				if _, e := receiver.Write(frame); e != nil {
					return
				}
			}
		}()
		defer close(out)
		send := func(namespace, payload string) {
			b := encodeCastMessage(castMessage{source: "receiver-0", destination: castSoundSender, namespace: namespace, payload: payload})
			frame := make([]byte, 4, 4+len(b))
			binary.BigEndian.PutUint32(frame, uint32(len(b)))
			out <- append(frame, b...)
		}
		for {
			m, e := readCastMessage(receiver)
			if e != nil {
				return
			}
			var body map[string]any
			_ = json.Unmarshal([]byte(m.payload), &body)
			switch body["type"] {
			case "LAUNCH":
				send(castReceiver, `{"type":"RECEIVER_STATUS","requestId":1,"status":{"applications":[{"appId":"CC1AD845","transportId":"web-7"}]}}`)
			case "LOAD":
				send(castMedia, `{"type":"MEDIA_STATUS","status":[{"mediaSessionId":1,"playerState":"BUFFERING"}]}`)
				send(castMedia, `{"type":"MEDIA_STATUS","status":[{"mediaSessionId":1,"playerState":"IDLE","idleReason":"FINISHED"}]}`)
			}
		}
	}()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	starts := 0
	err := castPlayMedia(client, castSound{URL: "http://ha/a.mp3", ContentType: "audio/mpeg", Title: "x", Started: func() { starts++ }}, 0, nil)
	client.Close()
	receiver.Close()
	if err != nil || starts != 1 {
		t.Fatalf("%v, %d starts", err, starts)
	}
}

// The announcement's load carries its address, type and title, and the start
// is reported once.
func TestCastPlayMediaReportsTheStart(t *testing.T) {
	client, receiver := net.Pipe()
	got := make(chan map[string]any, 16)
	go fakeReceiver(t, receiver, "ok", got)
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	starts := 0
	err := castPlayMedia(client, castSound{URL: "http://ha/a.mp3", ContentType: "audio/mpeg", Title: "Réponse", Started: func() { starts++ }}, 0, nil)
	client.Close()
	receiver.Close()
	if err != nil || starts != 1 {
		t.Fatalf("%v, %d starts", err, starts)
	}
	for len(got) > 0 {
		m := <-got
		if m["type"] != "LOAD" {
			continue
		}
		media, _ := m["media"].(map[string]any)
		meta, _ := media["metadata"].(map[string]any)
		if media["contentId"] != "http://ha/a.mp3" || media["contentType"] != "audio/mpeg" || meta["title"] != "Réponse" {
			t.Fatalf("load %v", m)
		}
		return
	}
	t.Fatal("no load")
}
