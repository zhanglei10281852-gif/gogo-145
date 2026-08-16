package motion

import (
	"math"
	"strings"
	"testing"
)

func near(got, want, tolerance float64) bool { return math.Abs(got-want) <= tolerance }

func TestFromSpeedTrapezoid(t *testing.T) {
	// Ten metres at 1.2 m/s with a 0.6 m/s2 ramp: two seconds of ramp each way
	// covering 2.4 m between them, and the rest at speed.
	p, err := FromSpeed(10, 1.2, 0.6)
	if err != nil {
		t.Fatalf("FromSpeed: %v", err)
	}
	if p.Triangular {
		t.Fatalf("a ten metre move reaches speed: %+v", p)
	}
	if !near(p.Peak, 1.2, 1e-9) {
		t.Fatalf("peak %.6f", p.Peak)
	}
	if !near(p.RampTime, 2.0, 1e-9) {
		t.Fatalf("ramp time %.6f", p.RampTime)
	}
	if !near(p.CruiseTime, 6.333333, 1e-5) {
		t.Fatalf("cruise time %.6f", p.CruiseTime)
	}
	if !near(p.Duration, 10.333333, 1e-5) {
		t.Fatalf("duration %.6f", p.Duration)
	}
	if !near(p.RampDistance(), 2.4, 1e-9) {
		t.Fatalf("ramp distance %.6f", p.RampDistance())
	}
	// The ramps and the cruise add up to the distance asked for.
	total := p.RampDistance() + p.Peak*p.CruiseTime
	if !near(total, p.Distance, 1e-6) {
		t.Fatalf("the profile covers %.6f m of %.6f", total, p.Distance)
	}
	if !strings.Contains(p.Describe(), "trapezoid") {
		t.Fatalf("Describe reads %q", p.Describe())
	}
}

func TestFromSpeedStillAndRefused(t *testing.T) {
	p, err := FromSpeed(0, 1.2, 0.6)
	if err != nil {
		t.Fatalf("a hoist that does not move: %v", err)
	}
	if !p.Still() || p.Duration != 0 || p.Peak != 0 {
		t.Fatalf("a still hoist is %+v", p)
	}
	if p.Describe() != "still" {
		t.Fatalf("Describe reads %q", p.Describe())
	}
	for _, tc := range []struct {
		name                   string
		distance, speed, accel float64
		want                   string
	}{
		{"backwards", -1, 1.2, 0.6, "cannot cover"},
		{"no speed", 5, 0, 0.6, "never arrives"},
		{"no ramp", 5, 1.2, 0, "never starts"},
	} {
		if _, err := FromSpeed(tc.distance, tc.speed, tc.accel); err == nil ||
			!strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s gave %v", tc.name, err)
		}
	}
}

func TestFromDuration(t *testing.T) {
	// Six metres in ten seconds with a 0.6 m/s2 ramp.
	p, err := FromDuration(6, 10, 0.6)
	if err != nil {
		t.Fatalf("FromDuration: %v", err)
	}
	if !near(p.Duration, 10, 1e-9) {
		t.Fatalf("duration %.6f", p.Duration)
	}
	if !near(p.Peak, 0.676209, 1e-5) {
		t.Fatalf("peak %.6f", p.Peak)
	}
	if !near(p.RampTime, 1.127016, 1e-5) {
		t.Fatalf("ramp time %.6f", p.RampTime)
	}
	if !near(p.RampTime*2+p.CruiseTime, p.Duration, 1e-9) {
		t.Fatalf("the phases add up to %.6f of %.6f", p.RampTime*2+p.CruiseTime, p.Duration)
	}
	total := p.RampDistance() + p.Peak*p.CruiseTime
	if !near(total, 6, 1e-6) {
		t.Fatalf("the profile covers %.6f m of 6", total)
	}

	// The slower of the two roots is the one that cruises, so a longer time
	// always means a lower peak speed.
	previous := math.Inf(1)
	for _, seconds := range []float64{7, 8, 10, 14, 20} {
		q, err := FromDuration(6, seconds, 0.6)
		if err != nil {
			t.Fatalf("%g s: %v", seconds, err)
		}
		if q.Peak >= previous {
			t.Fatalf("%g s peaks at %.4f, no lower than %.4f", seconds, q.Peak, previous)
		}
		previous = q.Peak
	}

	// A hold is a move of no distance that still takes time.
	hold, err := FromDuration(0, 5, 0.6)
	if err != nil {
		t.Fatalf("hold: %v", err)
	}
	if !hold.Still() || hold.Duration != 5 {
		t.Fatalf("a hold is %+v", hold)
	}
}

func TestFromDurationRefusesTheImpossible(t *testing.T) {
	// Ramping at 0.6 m/s2 for eight seconds covers at most 9.6 m, so ten metres
	// in eight seconds cannot be flown at all.
	_, err := FromDuration(10, 8, 0.6)
	if err == nil {
		t.Fatal("ten metres in eight seconds at 0.6 m/s2 is impossible")
	}
	for _, want := range []string{"10.000 m", "8.000 s", "0.600", "9.600 m"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal %q says nothing about %q", err, want)
		}
	}
	// One second longer and it just fits.
	if _, err := FromDuration(10, 8.2, 0.6); err != nil {
		t.Fatalf("ten metres in 8.2 s should fit: %v", err)
	}
	for _, tc := range []struct {
		name                      string
		distance, duration, accel float64
		want                      string
	}{
		{"backwards", -1, 5, 0.6, "cannot cover"},
		{"no time", 5, 0, 0.6, "no time to happen"},
		{"no ramp", 5, 5, 0, "never starts"},
	} {
		if _, err := FromDuration(tc.distance, tc.duration, tc.accel); err == nil ||
			!strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s gave %v", tc.name, err)
		}
	}
}

func TestCovered(t *testing.T) {
	p, err := FromDuration(6, 10, 0.6)
	if err != nil {
		t.Fatalf("FromDuration: %v", err)
	}
	if p.Covered(-1) != 0 || p.Covered(0) != 0 {
		t.Fatal("nothing is covered before the move starts")
	}
	if !near(p.Covered(p.Duration), p.Distance, 1e-9) {
		t.Fatalf("the move covers %.6f of %.6f", p.Covered(p.Duration), p.Distance)
	}
	if !near(p.Covered(p.Duration+5), p.Distance, 1e-9) {
		t.Fatal("nothing more is covered after the move ends")
	}
	// Halfway through a symmetric move is halfway along it.
	if !near(p.Covered(p.Duration/2), p.Distance/2, 1e-6) {
		t.Fatalf("halfway is %.6f of %.6f", p.Covered(p.Duration/2), p.Distance)
	}
	// The hoist never goes backwards.
	previous := 0.0
	for step := 0; step <= 40; step++ {
		at := p.Duration * float64(step) / 40
		got := p.Covered(at)
		if got < previous-1e-9 {
			t.Fatalf("at %.3f s the move has covered %.6f, less than %.6f", at, got, previous)
		}
		if got > p.Distance+1e-9 {
			t.Fatalf("at %.3f s the move has covered %.6f, more than %.6f", at, got, p.Distance)
		}
		previous = got
	}
	still, _ := FromSpeed(0, 1, 1)
	if still.Covered(3) != 0 {
		t.Fatal("a still hoist covers nothing")
	}
}
