// Package sheet renders a compiled show for the people who work it: the cue
// sheet the operator calls from, the timeline the production manager reads, the
// axis report the head flyman signs, and the step table the flying system's
// controller is loaded with.
package sheet

import (
	"fmt"
	"sort"
	"strings"

	"batten/internal/plan"
	"batten/internal/rig"
	"batten/internal/safety"
)

// CueSheet renders the cue stack as the operator calls it.
func CueSheet(pl *plan.Plan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d cues, %d moves, %.2f s\n", pl.Show.Name, len(pl.Cues), len(pl.Segments), pl.Duration)
	fmt.Fprintf(&b, "%-8s %-9s %-10s %8s %8s %8s %s\n",
		"cue", "trigger", "waits on", "start(s)", "end(s)", "run(s)", "moves")
	for _, entry := range pl.Cues {
		ref := entry.Ref
		if ref == "" {
			ref = "-"
		} else if entry.Delay > 0 {
			ref = fmt.Sprintf("%s+%.1f", ref, entry.Delay)
		}
		moves := make([]string, 0, entry.Moves)
		for _, seg := range pl.Segments {
			if seg.Cue == entry.Label {
				moves = append(moves, fmt.Sprintf("%s %.2f->%.2f", seg.Hoist, seg.From, seg.To))
			}
		}
		fmt.Fprintf(&b, "%-8s %-9s %-10s %8.2f %8.2f %8.2f %s\n",
			entry.Label, entry.Trigger, ref, entry.Start, entry.End, entry.Length(),
			strings.Join(moves, ", "))
	}
	return b.String()
}

// Timeline draws every move against the show clock.
func Timeline(pl *plan.Plan, width int) string {
	if width < 20 {
		width = 60
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %.2f s across %d columns\n", pl.Show.Name, pl.Duration, width)
	span := pl.Duration
	if span <= 0 {
		span = 1
	}
	for _, seg := range pl.Segments {
		from := int(seg.Start / span * float64(width))
		to := int(seg.End / span * float64(width))
		if to <= from {
			to = from + 1
		}
		if to > width {
			to = width
		}
		bar := strings.Repeat(" ", from) + strings.Repeat("=", to-from)
		arrow := "up"
		if seg.Down() {
			arrow = "in"
		}
		fmt.Fprintf(&b, "%-8s %-6s %-*s %6.2f-%6.2f %s\n",
			seg.Cue, seg.Hoist, width, bar, seg.Start, seg.End, arrow)
	}
	return b.String()
}

// AxisReport lists what each hoist is asked to do, busiest first, and then the
// hanging plot it was worked out against.
func AxisReport(pl *plan.Plan, r *rig.Rig) string {
	hoists := r.Hoists()
	sort.SliceStable(hoists, func(i, j int) bool {
		return pl.Travel(hoists[i].ID) > pl.Travel(hoists[j].ID)
	})
	var b strings.Builder
	fmt.Fprintf(&b, "%-8s %5s %7s %8s %8s %8s %8s %8s\n",
		"hoist", "moves", "line", "travel(m)", "moving(s)", "peak(m/s)", "top(m/s)", "ends(m)")
	for _, hoist := range hoists {
		fmt.Fprintf(&b, "%-8s %5d %7d %8.2f %8.2f %8.3f %8.3f %8.2f\n",
			hoist.ID, len(pl.SegmentsFor(hoist.ID)), hoist.Line,
			pl.Travel(hoist.ID), pl.Moving(hoist.ID), pl.Peak(hoist.ID), hoist.Speed,
			pl.Ends[hoist.ID])
	}
	fmt.Fprintf(&b, "\nhanging plot as worked out\n")
	b.WriteString(r.Plot())
	return b.String()
}

// StepTable renders the step list the flying system's controller is loaded with.
func StepTable(pl *plan.Plan, r *rig.Rig) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s, %d steps\n", pl.Show.Name, len(pl.Segments))
	fmt.Fprintf(&b, "#%4s %-8s %-6s %8s %8s %8s %8s %8s %s\n",
		"step", "cue", "hoist", "start(s)", "run(s)", "from(m)", "to(m)", "peak(m/s)", "shape")
	for index, seg := range pl.Segments {
		shape := "trapezoid"
		if seg.Profile.Triangular {
			shape = "triangle"
		}
		if seg.Profile.Still() {
			shape = "hold"
		}
		fmt.Fprintf(&b, "%5d %-8s %-6s %8.2f %8.2f %8.2f %8.2f %8.3f %s\n",
			index+1, seg.Cue, seg.Hoist, seg.Start, seg.Profile.Duration,
			seg.From, seg.To, seg.Profile.Peak, shape)
	}
	_ = r
	return b.String()
}

// Findings renders a safety report.
func Findings(report safety.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d hoists, %d cues, %d moves, %.2f s, verdict %s\n",
		report.Hoists, report.Cues, report.Segments, report.Duration, report.Verdict())
	if report.Clean() {
		fmt.Fprintf(&b, "nothing found\n")
		return b.String()
	}
	fmt.Fprintf(&b, "%d faults, %d notes, rules %s\n",
		report.Faults(), report.Notes(), strings.Join(report.Fired(), ", "))
	for _, f := range report.Findings {
		where := ""
		if f.Cue != "" {
			where = fmt.Sprintf(" (cue %s", f.Cue)
			if f.SrcLine > 0 {
				where += fmt.Sprintf(", line %d", f.SrcLine)
			}
			where += ")"
		} else if f.SrcLine > 0 {
			where = fmt.Sprintf(" (line %d)", f.SrcLine)
		}
		fmt.Fprintf(&b, "  %-6s %-10s %s%s\n", f.Severity, f.Rule, f.Message, where)
	}
	return b.String()
}

// Trace prints where every hoist is at a series of moments on the show clock.
func Trace(pl *plan.Plan, r *rig.Rig, steps int) string {
	if steps < 2 {
		steps = 8
	}
	hoists := r.Hoists()
	var b strings.Builder
	fmt.Fprintf(&b, "%8s", "time(s)")
	for _, hoist := range hoists {
		fmt.Fprintf(&b, " %8s", hoist.ID)
	}
	b.WriteString("\n")
	for step := 0; step <= steps; step++ {
		at := pl.Duration * float64(step) / float64(steps)
		fmt.Fprintf(&b, "%8.2f", at)
		for _, hoist := range hoists {
			fmt.Fprintf(&b, " %8.2f", pl.Height(hoist.ID, at))
		}
		b.WriteString("\n")
	}
	return b.String()
}
