// Package plan turns a cue stack into a timeline: when every cue is taken, when
// every hoist starts and stops moving, and where every hoist ends up.
//
// A cue with no trigger of its own is a standby, taken when the cue before it
// has finished, so the length of a cue is the length of its longest move: the
// operator cannot call the next cue while anything is still travelling.
package plan

import (
	"fmt"
	"math"

	"batten/internal/cue"
	"batten/internal/motion"
	"batten/internal/rig"
)

// Segment is one hoist moving once, placed on the show clock.
type Segment struct {
	Cue     string
	Hoist   string
	From    float64
	To      float64
	Start   float64
	End     float64
	Profile motion.Profile
	SrcLine int
}

// Down reports whether the hoist travels towards the stage.
func (s Segment) Down() bool { return s.To < s.From }

// Overlaps reports whether two segments are moving at the same time.
func (s Segment) Overlaps(other Segment) bool {
	return s.Start < other.End-1e-9 && other.Start < s.End-1e-9
}

// CueTime is one cue placed on the show clock.
type CueTime struct {
	Label   string
	Trigger cue.Trigger
	Ref     string
	Delay   float64
	Start   float64
	End     float64
	Moves   int
	SrcLine int
}

// Length is how long the cue runs for.
func (c CueTime) Length() float64 { return c.End - c.Start }

// Plan is a compiled show.
type Plan struct {
	Show     *cue.Show
	Cues     []CueTime
	Segments []Segment
	Duration float64
	Ends     map[string]float64
}

// Hang builds the rig the show declares.
func Hang(show *cue.Show) (*rig.Rig, error) {
	r := rig.New()
	for _, decl := range show.Hoists {
		err := r.Add(rig.Hoist{
			ID: decl.ID, Line: decl.Line, Low: decl.Low, High: decl.High,
			Speed: decl.Speed, Accel: decl.Accel, Capacity: decl.Capacity,
		})
		if err != nil {
			return nil, fmt.Errorf("line %d: %v", decl.SrcLine, err)
		}
	}
	for _, decl := range show.Parks {
		if err := r.SetPark(decl.ID, decl.Height); err != nil {
			return nil, fmt.Errorf("line %d: %v", decl.SrcLine, err)
		}
	}
	for _, decl := range show.Loads {
		if err := r.Hang(decl.ID, decl.Kilograms, decl.Payload); err != nil {
			return nil, fmt.Errorf("line %d: %v", decl.SrcLine, err)
		}
	}
	for _, decl := range show.Zones {
		if err := r.Interlock(decl.Name, decl.Members); err != nil {
			return nil, fmt.Errorf("line %d: %v", decl.SrcLine, err)
		}
	}
	return r, nil
}

// Compile places every cue and every move on the show clock.
func Compile(show *cue.Show, r *rig.Rig) (*Plan, error) {
	if show == nil {
		return nil, fmt.Errorf("there is no show to compile")
	}
	pl := &Plan{Show: show, Ends: make(map[string]float64)}
	height := make(map[string]float64)
	for _, h := range r.Hoists() {
		height[h.ID] = h.Park
	}
	taken := make(map[string]CueTime)
	previous := 0.0

	for _, entry := range show.Cues {
		start := previous
		switch entry.Trigger {
		case cue.OnCue:
			ref, ok := taken[entry.Ref]
			if !ok {
				return nil, fmt.Errorf("line %d: cue %s waits on cue %s, which is not taken before it",
					entry.SrcLine, entry.Label, entry.Ref)
			}
			start = ref.Start + entry.Delay
		case cue.OnEnd:
			ref, ok := taken[entry.Ref]
			if !ok {
				return nil, fmt.Errorf("line %d: cue %s waits on cue %s, which is not taken before it",
					entry.SrcLine, entry.Label, entry.Ref)
			}
			start = ref.End + entry.Delay
		}

		segments := make([]Segment, 0, len(entry.Moves))
		for _, move := range entry.Moves {
			hoist, ok := r.Hoist(move.Hoist)
			if !ok {
				return nil, fmt.Errorf("line %d: cue %s moves %s, which is not on the rig",
					move.SrcLine, entry.Label, move.Hoist)
			}
			from := height[move.Hoist]
			distance := math.Abs(move.To - from)
			var profile motion.Profile
			var err error
			if move.Timed() {
				profile, err = motion.FromDuration(distance, move.Seconds, hoist.Accel)
			} else {
				profile, err = motion.FromSpeed(distance, move.Speed, hoist.Accel)
			}
			if err != nil {
				return nil, fmt.Errorf("line %d: cue %s moving %s: %v",
					move.SrcLine, entry.Label, move.Hoist, err)
			}
			segments = append(segments, Segment{
				Cue: entry.Label, Hoist: move.Hoist, From: from, To: move.To,
				Start: start, End: start + profile.Duration,
				Profile: profile, SrcLine: move.SrcLine,
			})
			height[move.Hoist] = move.To
		}

		// The cue is over when its slowest move has stopped.
		longest := 0.0
		for _, seg := range segments {
			if seg.Profile.Duration > longest {
				longest = seg.Profile.Duration
			}
		}

		placed := CueTime{
			Label: entry.Label, Trigger: entry.Trigger, Ref: entry.Ref, Delay: entry.Delay,
			Start: start, End: start + longest, Moves: len(segments), SrcLine: entry.SrcLine,
		}
		taken[entry.Label] = placed
		pl.Cues = append(pl.Cues, placed)
		pl.Segments = append(pl.Segments, segments...)
		previous = placed.End
		if placed.End > pl.Duration {
			pl.Duration = placed.End
		}
	}

	for _, h := range r.Hoists() {
		pl.Ends[h.ID] = height[h.ID]
	}
	return pl, nil
}

// CueAt looks a placed cue up by label.
func (pl *Plan) CueAt(label string) (CueTime, bool) {
	for _, c := range pl.Cues {
		if c.Label == label {
			return c, true
		}
	}
	return CueTime{}, false
}

// SegmentsFor lists the moves of one hoist in show order.
func (pl *Plan) SegmentsFor(hoist string) []Segment {
	var out []Segment
	for _, seg := range pl.Segments {
		if seg.Hoist == hoist {
			out = append(out, seg)
		}
	}
	return out
}

// Travel is how far a hoist moves over the whole show.
func (pl *Plan) Travel(hoist string) float64 {
	total := 0.0
	for _, seg := range pl.SegmentsFor(hoist) {
		total += seg.Profile.Distance
	}
	return total
}

// Moving is how long a hoist spends travelling over the whole show.
func (pl *Plan) Moving(hoist string) float64 {
	total := 0.0
	for _, seg := range pl.SegmentsFor(hoist) {
		total += seg.Profile.Duration
	}
	return total
}

// Peak is the fastest a hoist goes over the whole show.
func (pl *Plan) Peak(hoist string) float64 {
	peak := 0.0
	for _, seg := range pl.SegmentsFor(hoist) {
		if seg.Profile.Peak > peak {
			peak = seg.Profile.Peak
		}
	}
	return peak
}

// Height is where a hoist is at a moment on the show clock.
func (pl *Plan) Height(hoist string, at float64) float64 {
	current, ok := pl.Ends[hoist]
	if !ok {
		return 0
	}
	segments := pl.SegmentsFor(hoist)
	if len(segments) == 0 {
		return current
	}
	current = segments[0].From
	for _, seg := range segments {
		if at <= seg.Start {
			return current
		}
		covered := seg.Profile.Covered(at - seg.Start)
		if seg.Down() {
			current = seg.From - covered
		} else {
			current = seg.From + covered
		}
		if at < seg.End {
			return current
		}
		current = seg.To
	}
	return current
}
