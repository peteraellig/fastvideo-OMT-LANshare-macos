package main

import (
	"testing"
	"time"
)

func TestSelection(t *testing.T) {
	for code, want := range map[string]selection{"p1": {0, 1}, "p7": {6, 7}, "m1": {0, 0}, "m8": {7, 7}} {
		if got, err := parseSelection(code); err != nil || got != want {
			t.Errorf("%s: %v %v", code, got, err)
		}
	}
	for _, code := range []string{"", "p2", "p9", "m0", "x1", "m12"} {
		if _, err := parseSelection(code); err == nil {
			t.Errorf("%q accepted", code)
		}
	}
}

func TestStereo(t *testing.T) {
	block := []float32{1, 2, 3, 4, 11, 12, 13, 14} // two frames, four channels
	check := func(s selection, channels int, want ...float32) {
		got := stereo(block, channels, s)
		for i, v := range want {
			if got[i] != v {
				t.Fatalf("%v: got %v want %v", s, got, want)
			}
		}
	}
	check(selection{2, 3}, 4, 3, 4, 13, 14)
	check(selection{1, 1}, 4, 2, 2, 12, 12)
	check(selection{6, 7}, 4, 0, 0, 0, 0) // channels the source does not have are silent
	check(selection{0, 1}, 1, 1, 1, 2, 2) // mono source on both sides
}

func TestAligner(t *testing.T) {
	var a aligner
	if got := a.add(0, 2, make([]float32, 1000*2)); len(got) != 1 || got[0].pts != 0 || !got[0].resync {
		t.Fatalf("first block: %d", len(got))
	}
	// 600 samples missing: filled with silence, the clock stays gapless
	got := a.add(1600, 2, make([]float32, 400*2))
	if len(got) != 1 || got[0].pts != 960 || got[0].resync {
		t.Fatalf("after gap: %d %+v", len(got), got)
	}
	// a jump of one second re-aims the timeline
	got = a.add(50000, 2, make([]float32, 960*2))
	if len(got) != 1 || got[0].pts != 50000 || !got[0].resync {
		t.Fatalf("after jump: %d", len(got))
	}
}

// After a stop the waiting blocks are dropped and the next ones keep their old schedule; a source that stays late is followed.
func TestAudioClockAfterStop(t *testing.T) {
	var c audioClock
	start := time.Now()
	block := func(n int, at time.Time) (time.Time, bool) {
		return c.schedule(at, audioBlock{pts: int64(n) * audioBlockSize, queued: at})
	}
	due := func(n int) time.Time { return start.Add(time.Duration(n) * 20 * time.Millisecond) }
	block(0, start)
	for n := 1; n <= 22; n++ { // 460 ms without anything, then all at once
		if at, drop := block(n, due(23)); drop != (due(23).Sub(due(n)) > audioMaxLate) || !at.Equal(due(n)) {
			t.Fatalf("block %d: %v %v", n, at.Sub(start), drop)
		}
	}
	if at, drop := block(23, due(23)); drop || !at.Equal(due(23)) {
		t.Fatal("the schedule moved")
	}
	sent := 0
	for n := 24; n < 100; n++ { // from now on always 200 ms late
		if _, drop := block(n, due(n+10)); !drop {
			sent++
		}
	}
	if sent < 45 {
		t.Fatalf("a source that stays late is not followed: %d", sent)
	}
}
