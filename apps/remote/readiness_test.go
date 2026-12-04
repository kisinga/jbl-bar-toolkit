package main

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestReadinessSettlesBeforeReady(t *testing.T) {
	var tr readinessTracker
	start := time.Unix(1000, 0)
	if r := tr.observe([]string{partWake}, nil, start); r.Ready || !reflect.DeepEqual(r.Pending, []string{partWake}) {
		t.Fatalf("%+v", r)
	}
	// Nothing pending: settling for readySettle, then ready since then.
	if r := tr.observe(nil, []string{partEQ}, start.Add(time.Second)); r.Ready || !reflect.DeepEqual(r.Pending, []string{partSettling}) || !reflect.DeepEqual(r.AfterPlay, []string{partEQ}) {
		t.Fatalf("%+v", r)
	}
	if r := tr.observe(nil, nil, start.Add(time.Second+readySettle-time.Millisecond)); r.Ready {
		t.Fatalf("ready too early: %+v", r)
	}
	r := tr.observe(nil, nil, start.Add(time.Second+readySettle))
	if !r.Ready || len(r.Pending) != 0 || r.SinceMS != start.Add(time.Second).UnixMilli() {
		t.Fatalf("%+v", r)
	}
	// Anything pending again starts over.
	if r := tr.observe([]string{partEQ}, nil, start.Add(10*time.Second)); r.Ready || r.SinceMS != 0 {
		t.Fatalf("%+v", r)
	}
	if r := tr.observe(nil, nil, start.Add(11*time.Second)); r.Ready {
		t.Fatalf("not settled again: %+v", r)
	}
}

func TestWakeSettled(t *testing.T) {
	for status, settled := range map[string]bool{
		"STANDARD_THIS_WAKE": true, "ALREADY_STANDARD_THIS_WAKE": true, "SMART_KEPT_THIS_WAKE": true, "MANUAL_MODE_THIS_WAKE": true,
		"AUTOMATION_FAILED": true, "TIMER_WAKE": true, "ANNOUNCE_WAKE": true,
		"WAITING_FOR_READY": false, "AWAKE_STABILIZING_3": false, "APPLYING_STANDARD": false, "WAITING_FOR_POWER_ON": false,
		"WAITING_FOR_PROCESS": false, "PAUSING_LEGACY": false,
	} {
		if got := wakeSettled(&automationState{Enabled: true, Status: status}); got != settled {
			t.Errorf("%s: %v", status, got)
		}
	}
	if !wakeSettled(nil) || !wakeSettled(&automationState{Status: "WAITING_FOR_READY"}) {
		t.Error("no automation: nothing to wait for")
	}
}

func TestReadyParts(t *testing.T) {
	saved := eqParserPayload
	eqParserPayload = "test"
	defer func() { eqParserPayload = saved }()
	on := func(mode string) state {
		return state{Available: true, Power: "On", Mode: mode, EQ: &frontEQState{Status: "ready"}}
	}
	parts := func(d *device, s state) ([]string, []string) { return d.readyParts(s) }
	check := func(name string, d *device, s state, pending, afterPlay []string) {
		t.Helper()
		p, a := parts(d, s)
		if !reflect.DeepEqual(p, pending) || !reflect.DeepEqual(a, afterPlay) {
			t.Errorf("%s: pending %v after_play %v, want %v %v", name, p, a, pending, afterPlay)
		}
	}
	check("standby", &device{}, state{Available: true, Power: "Standby"}, []string{partPower}, nil)
	check("unavailable", &device{}, state{Power: "On"}, []string{partPower}, nil)
	check("settled", &device{}, on("Standard"), nil, nil)
	check("mode still starting", &device{}, on("Unknown"), []string{partMode}, nil)

	waking := on("Smart")
	waking.Automation = &automationState{Enabled: true, Status: "AWAKE_STABILIZING_3"}
	check("wake automation", &device{}, waking, []string{partWake}, nil)
	gesture := &device{automationRunning: true}
	check("gesture", gesture, on("Smart"), []string{partControl}, nil)

	// Front EQ: about to be applied again, updating, or waiting for audio.
	due := &device{}
	due.eq.keep, due.eq.keepDue = true, true
	check("eq due", due, on("Standard"), []string{partEQ}, nil)
	updating := on("Standard")
	updating.EQ = &frontEQState{Status: "updating"}
	check("eq updating", &device{}, updating, []string{partEQ}, nil)
	kept := &device{}
	kept.eq.keep = true
	check("eq waits for audio", kept, on("Standard"), nil, []string{partEQ})
	check("eq waits for Standard", kept, on("Smart"), nil, nil)
	off := &device{}
	off.eq.active, off.eq.offPending = true, true
	check("eq removed once audio plays", off, on("Standard"), nil, []string{partEQ})
	eqParserPayload = ""
	check("no EQ helper", kept, on("Standard"), nil, nil)
	eqParserPayload = "test"

	// Center level: the two wake passes.
	center := &device{start: "s1"}
	center.center = centerController{loaded: true, level: 2, wasOn: true, appliedStart: "s1", passes: 1}
	check("center pass due", center, on("Standard"), []string{partCenter}, nil)
	center.center.passes = 2
	check("center done", center, on("Standard"), nil, nil)
	center.center.appliedStart = "s0" // a firmware restart: passes start again
	check("center after a restart", center, on("Standard"), []string{partCenter}, nil)
	center.center = centerController{loaded: true, level: 2, problem: "center level not re-applied: busy"}
	check("center failing", center, on("Standard"), nil, nil)
	check("center original", &device{center: centerController{loaded: true}}, on("Standard"), nil, nil)

	// Bass offset: counting samples, waiting for a route, or paused.
	bass := &device{}
	bass.bass = bassController{loaded: true, enabled: true, status: "waiting"}
	check("bass due", bass, on("Standard"), []string{partBass}, nil)
	bass.bass.problem = "WAITING_FOR_AUDIO_ROUTE"
	check("bass waits for audio", bass, on("Standard"), nil, []string{partBass})
	bass.bass.problem = "WAITING_FOR_FRONT_EQ"
	check("bass paused by the EQ", bass, on("Standard"), nil, nil)
	bass.bass = bassController{loaded: true, enabled: true, status: "applied"}
	check("bass applied", bass, on("Standard"), nil, nil)

	all := &device{automationRunning: true}
	all.eq.keep, all.eq.keepDue = true, true
	s := on("Unknown")
	s.Automation = &automationState{Enabled: true, Status: "APPLYING_STANDARD"}
	check("in order", all, s, []string{partMode, partWake, partControl, partEQ}, nil)
}

// The remote adds its own parts: an announcement and a timer chime.
func TestRemoteReadiness(t *testing.T) {
	r := &remote{}
	now := time.Unix(2000, 0)
	on := state{Available: true, Power: "On", Mode: "Standard"}
	if got := r.readiness(on, now); got.Ready || !reflect.DeepEqual(got.Pending, []string{partSettling}) {
		t.Fatalf("%+v", got)
	}
	if got := r.readiness(on, now.Add(readySettle)); !got.Ready {
		t.Fatalf("%+v", got)
	}
	r.timerSounding.Store(true)
	if got := r.readiness(on, now.Add(readySettle+time.Second)); got.Ready || !reflect.DeepEqual(got.Pending, []string{partTimerSound}) {
		t.Fatalf("%+v", got)
	}
	r.timerSounding.Store(false)
	r.announcer = newAnnouncer(announcePorts{})
	r.announcer.status.Status = "waiting"
	if got := r.readiness(on, now.Add(readySettle+2*time.Second)); got.Ready || !reflect.DeepEqual(got.Pending, []string{partAnnouncement}) {
		t.Fatalf("%+v", got)
	}
	// A state without the bar's parts (read error) is not ready.
	if got := r.readiness(state{Power: "Starting"}, now.Add(time.Minute)); got.Ready || got.Pending[0] != partPower {
		t.Fatalf("%+v", got)
	}
}

// The kept EQ is no longer due once an EQ is applied or it is forgotten.
func TestKeptEQNoLongerDue(t *testing.T) {
	saved := eqKeepPath
	eqKeepPath = filepath.Join(t.TempDir(), "front-eq.json")
	defer func() { eqKeepPath = saved }()
	d := &device{}
	d.eq.keep, d.eq.keepDue = true, true
	d.eq.active = true // the keeper does nothing while an EQ is applied
	d.keepFrontEQ(nil, func(string) {})
	if d.eq.keepDue {
		t.Fatal("still due while an EQ is applied")
	}
	d.forgetKeptFrontEQ()
	if d.eq.keepDue || d.eq.keep {
		t.Fatal("forgotten EQ still due")
	}
}
