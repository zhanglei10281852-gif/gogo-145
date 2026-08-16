// Package motion works out how a hoist gets from one height to another.
//
// A powered hoist ramps up at a fixed rate, may run at its top speed, and ramps
// back down again, so a move is a trapezoid in speed against time. A move that
// is too short to reach the requested speed never cruises at all: it becomes a
// triangle, ramping up to a lower peak and straight back down. Both cases have
// to be worked out honestly, because the cue sheet is timed off the durations
// that come out of here.
package motion

import (
	"fmt"
	"math"
)

// Profile is a single move worked out against a hoist's ramp rate.
type Profile struct {
	// Distance is how far the hoist travels, in metres.
	Distance float64
	// Duration is how long the move takes, in seconds.
	Duration float64
	// Peak is the fastest the hoist actually goes, in metres per second.
	Peak float64
	// Accel is the ramp rate used, in metres per second squared.
	Accel float64
	// RampTime is how long each of the two ramps lasts, in seconds.
	RampTime float64
	// CruiseTime is how long the hoist holds its peak speed, in seconds.
	CruiseTime float64
	// Triangular is true when the move is too short to reach the requested
	// speed, so there is no cruise at all.
	Triangular bool
}

// Still reports whether the profile describes a hoist that does not move.
func (p Profile) Still() bool { return p.Distance <= 0 }

// RampDistance is how far the hoist travels while ramping up and down again.
func (p Profile) RampDistance() float64 { return p.Peak * p.RampTime }

// Describe renders the profile in one line.
func (p Profile) Describe() string {
	shape := "trapezoid"
	if p.Triangular {
		shape = "triangle"
	}
	if p.Still() {
		return "still"
	}
	return fmt.Sprintf("%.3f m in %.3f s, peak %.3f m/s, ramp %.3f s, cruise %.3f s, %s",
		p.Distance, p.Duration, p.Peak, p.RampTime, p.CruiseTime, shape)
}

// FromSpeed works out a move that is asked for at a given speed. When the move
// is too short to reach that speed the profile is a triangle: the hoist ramps up
// to whatever it can reach in half the distance and ramps straight back down.
func FromSpeed(distance, speed, accel float64) (Profile, error) {
	if distance < 0 {
		return Profile{}, fmt.Errorf("a move cannot cover %.3f m", distance)
	}
	if distance == 0 {
		return Profile{Accel: accel}, nil
	}
	if speed <= 0 {
		return Profile{}, fmt.Errorf("a move at %.3f m/s never arrives", speed)
	}
	if accel <= 0 {
		return Profile{}, fmt.Errorf("a hoist with a ramp rate of %.3f m/s2 never starts", accel)
	}
	// Ramping up to speed and back down again covers speed squared over accel:
	// each ramp covers half of that.
	ramp := speed * speed / accel
	if ramp >= distance {
		peak := math.Sqrt(distance * accel)
		rampTime := peak / accel
		return Profile{
			Distance: distance, Duration: 2 * rampTime, Peak: peak, Accel: accel,
			RampTime: rampTime, CruiseTime: 0, Triangular: true,
		}, nil
	}
	rampTime := speed / accel
	cruise := (distance - ramp) / speed
	return Profile{
		Distance: distance, Duration: 2*rampTime + cruise, Peak: speed, Accel: accel,
		RampTime: rampTime, CruiseTime: cruise, Triangular: false,
	}, nil
}

// FromDuration works out a move that is asked for in a given time. The hoist
// ramps at its own rate, so the peak speed it has to reach follows from the
// distance and the time. A time that is too short for the ramp rate cannot be
// flown at all.
func FromDuration(distance, duration, accel float64) (Profile, error) {
	if distance < 0 {
		return Profile{}, fmt.Errorf("a move cannot cover %.3f m", distance)
	}
	if duration <= 0 {
		return Profile{}, fmt.Errorf("a move in %.3f s has no time to happen", duration)
	}
	if accel <= 0 {
		return Profile{}, fmt.Errorf("a hoist with a ramp rate of %.3f m/s2 never starts", accel)
	}
	if distance == 0 {
		return Profile{Duration: duration, Accel: accel}, nil
	}
	// Covering d in T with ramps of rate a needs a peak speed v solving
	// v squared minus a T v plus a d = 0. The slower of the two roots is the
	// one that cruises.
	discriminant := accel*accel*duration*duration - 4*accel*distance
	if discriminant < 0 {
		fastest := accel * duration * duration / 4
		return Profile{}, fmt.Errorf("%.3f m in %.3f s needs more than the %.3f m/s2 ramp rate allows, which covers at most %.3f m",
			distance, duration, accel, fastest)
	}
	peak := (accel*duration - math.Sqrt(discriminant)) / 2
	rampTime := peak / accel
	cruise := duration - 2*rampTime
	if cruise < 0 {
		cruise = 0
	}
	return Profile{
		Distance: distance, Duration: duration, Peak: peak, Accel: accel,
		RampTime: rampTime, CruiseTime: cruise,
		Triangular: cruise <= 1e-9,
	}, nil
}

// Covered is how far the hoist has travelled by a given time into the move.
func (p Profile) Covered(elapsed float64) float64 {
	switch {
	case elapsed <= 0 || p.Still():
		return 0
	case elapsed >= p.Duration:
		return p.Distance
	case elapsed <= p.RampTime:
		return 0.5 * p.Accel * elapsed * elapsed
	case elapsed <= p.RampTime+p.CruiseTime:
		return 0.5*p.Peak*p.RampTime + p.Peak*(elapsed-p.RampTime)
	default:
		left := p.Duration - elapsed
		return p.Distance - 0.5*p.Accel*left*left
	}
}
