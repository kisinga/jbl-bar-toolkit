package main

import (
	"sync"
	"time"
)

// Readiness (state "ready"): whether the bar is on and settled, so that a
// sound played now is not cut or changed by the remote's own work. After a
// wake that takes a while: the firmware's sound mode settles, the wake
// automation checks the mode and may select Standard (its gesture holds
// Mute), the kept Front EQ is applied again (about 2.2 s muted), the center
// level is written 4 s and 15 s after the wake, and the bass offset after
// three stable samples. Each part is listed in pending until it is done.
//
// The firmware gives no such signal itself: its power flag reads On early,
// and nothing known says when the wireless rears and subwoofer have joined.
// Ready means the remote has nothing left to do, not more.
//
// after_play lists what still happens once audio plays: the kept Front EQ
// waits for Standard audio on its route (Bluetooth that is not playing does
// not qualify), then is applied about 6 s later, about 2 s muted; the bass
// offset waits for an audio route too. They do not hold ready back: nothing
// would end them before audio plays.

// readySettle: how long the bar must have nothing pending before it is
// ready. The monitors sample every one or two seconds; a part that is about
// to start (the EQ monitor's next pass after Standard is restored, say) is
// seen within that time.
const readySettle = 3 * time.Second

// Parts of the bar's settling, as listed in pending and after_play.
const (
	partPower        = "power"        // in standby, starting or unavailable
	partMode         = "mode"         // the firmware's sound mode is not settled (neither Standard nor Smart)
	partWake         = "wake"         // the wake automation checks the mode or applies it
	partControl      = "control"      // a control or a background gesture runs
	partAnnouncement = "announcement" // an announcement plays or waits to put the bar back
	partTimerSound   = "timer_sound"  // a timer chime rings
	partEQ           = "eq"           // the Front EQ is applied, removed or updated
	partCenter       = "center"       // the center level's wake passes are not done
	partBass         = "bass"         // the bass offset is about to be written
	partSettling     = "settling"     // nothing pending, for less than readySettle
)

type readyState struct {
	Ready bool `json:"ready"`
	// Pending: what still runs or is due, in the order above.
	Pending []string `json:"pending,omitempty"`
	// AfterPlay: what still happens once audio plays (eq, bass).
	AfterPlay []string `json:"after_play,omitempty"`
	// SinceMS: since when nothing has been pending (Unix ms), while ready.
	SinceMS int64 `json:"since_ms,omitempty"`
}

// wakeSettled: the wake automation has nothing left to do for this wake.
// TIMER_WAKE and ANNOUNCE_WAKE leave the wake alone while their sound
// plays, which is pending on its own; the wake is handled afterwards.
func wakeSettled(a *automationState) bool {
	if a == nil || !a.Enabled {
		return true
	}
	switch a.Status {
	case "STANDARD_THIS_WAKE", "ALREADY_STANDARD_THIS_WAKE", "SMART_KEPT_THIS_WAKE", "MANUAL_MODE_THIS_WAKE",
		"AUTOMATION_FAILED", "TIMER_WAKE", "ANNOUNCE_WAKE":
		return true
	}
	return false
}

// readyParts collects the bar's own parts of the readiness, under d.mu,
// from the state snapshotCurrent has just read.
func (d *device) readyParts(s state) (pending, afterPlay []string) {
	if !s.Available || s.Power != "On" {
		return []string{partPower}, nil
	}
	if s.Mode != "Standard" && s.Mode != "Smart" {
		pending = append(pending, partMode)
	}
	if !wakeSettled(s.Automation) {
		pending = append(pending, partWake)
	}
	if d.automationRunning {
		pending = append(pending, partControl)
	}
	if due, onPlay := d.eqReadiness(s.EQ, s.Mode == "Smart"); due {
		pending = append(pending, partEQ)
	} else if onPlay {
		afterPlay = append(afterPlay, partEQ)
	}
	if d.centerDuePending() {
		pending = append(pending, partCenter)
	}
	if due, onPlay := d.bassReadiness(s.Mode == "Standard"); due {
		pending = append(pending, partBass)
	} else if onPlay {
		afterPlay = append(afterPlay, partBass)
	}
	return pending, afterPlay
}

// eqReadiness: due, the EQ monitor applies, removes or updates the Front EQ
// within seconds; onPlay, it does once Standard audio plays on the EQ's
// route. In Smart Mode the EQ waits for Standard: neither.
func (d *device) eqReadiness(status *frontEQState, smart bool) (due, onPlay bool) {
	m := &d.eq
	if eqParserPayload == "" || status == nil {
		return false, false
	}
	if status.Status == "updating" || m.keepDue {
		return true, false
	}
	waiting := (m.keep && !m.active) || m.offPending || m.needsReset
	return false, waiting && !smart
}

// centerDuePending: a saved center level still has wake passes to write.
// A level whose write keeps failing is reported by its own error instead.
func (d *device) centerDuePending() bool {
	c := &d.center
	if !c.loaded || c.level == centerDefault || c.problem != "" {
		return false
	}
	return !c.wasOn || c.appliedStart != d.start || c.passes < 2
}

// bassReadiness: due, the bass offset counts its stable samples before a
// write; onPlay, it waits for an audio route in Standard Mode.
func (d *device) bassReadiness(standard bool) (due, onPlay bool) {
	c := &d.bass
	if !c.enabled || c.status != "waiting" {
		return false, false
	}
	switch c.problem {
	case "", "WAITING_FOR_NATIVE_CONTROLS":
		return true, false
	case "WAITING_FOR_AUDIO_ROUTE":
		return false, standard
	}
	return false, false
}

// readinessTracker holds when the bar last had nothing pending, so that
// ready is only reported once that has lasted readySettle.
type readinessTracker struct {
	mu    sync.Mutex
	since time.Time
}

// observe returns the readiness from the pending parts at now.
func (t *readinessTracker) observe(pending, afterPlay []string, now time.Time) *readyState {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := &readyState{Pending: pending, AfterPlay: afterPlay}
	if len(pending) != 0 {
		t.since = time.Time{}
		return out
	}
	if t.since.IsZero() || now.Before(t.since) {
		t.since = now
	}
	if now.Sub(t.since) < readySettle {
		out.Pending = []string{partSettling}
		return out
	}
	out.Ready, out.SinceMS = true, t.since.UnixMilli()
	return out
}

// readiness adds the remote's own parts (a control, an announcement, a timer
// chime) to the bar's, and reports the readiness of s.
func (r *remote) readiness(s state, now time.Time) *readyState {
	pending := append([]string(nil), s.readyPending...)
	if s.readyPending == nil && (!s.Available || s.Power != "On") {
		pending = []string{partPower}
	}
	if r.feed.Control().Busy && !contains(pending, partControl) {
		pending = append(pending, partControl)
	}
	if r.announcer != nil && r.announcer.Status().Status != "idle" {
		pending = append(pending, partAnnouncement)
	}
	if r.timerSounding.Load() {
		pending = append(pending, partTimerSound)
	}
	return r.ready.observe(pending, s.readyAfterPlay, now)
}

func contains(list []string, item string) bool {
	for _, x := range list {
		if x == item {
			return true
		}
	}
	return false
}
