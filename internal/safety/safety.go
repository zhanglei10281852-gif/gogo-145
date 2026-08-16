// Package safety reads a compiled show and reports everything that would stop
// the flying system, or hurt somebody, before the cue sheet is handed to an
// operator.
//
// Nothing here changes the plan. The rules only look.
package safety

import (
	"fmt"
	"sort"

	"batten/internal/plan"
	"batten/internal/rig"
)

// Severities.
const (
	// Fault marks something the flying system would refuse or that is unsafe.
	Fault = "fault"
	// Note marks something worth a second look before the show.
	Note = "note"
)

// Finding is one thing the rules noticed.
type Finding struct {
	Rule     string
	Severity string
	Message  string
	Cue      string
	SrcLine  int
}

// Report is everything the rules found.
type Report struct {
	Findings []Finding
	Cues     int
	Segments int
	Duration float64
	Hoists   int
}

// Rules lists the rule names in the order they are applied.
func Rules() []string {
	return []string{"travel", "speed", "load", "interlock", "overlap", "park"}
}

// Clean reports whether nothing at all was found.
func (r Report) Clean() bool { return len(r.Findings) == 0 }

// Faults counts the findings that would stop the show.
func (r Report) Faults() int { return r.count(Fault) }

// Notes counts the findings worth a second look.
func (r Report) Notes() int { return r.count(Note) }

func (r Report) count(severity string) int {
	n := 0
	for _, f := range r.Findings {
		if f.Severity == severity {
			n++
		}
	}
	return n
}

// Verdict is the highest severity present, or "clear".
func (r Report) Verdict() string {
	if r.Faults() > 0 {
		return Fault
	}
	if r.Notes() > 0 {
		return Note
	}
	return "clear"
}

// Fired lists the rules that produced at least one finding.
func (r Report) Fired() []string {
	var out []string
	for _, rule := range Rules() {
		for _, f := range r.Findings {
			if f.Rule == rule {
				out = append(out, rule)
				break
			}
		}
	}
	return out
}

// Check applies every rule to a compiled show.
func Check(pl *plan.Plan, r *rig.Rig) Report {
	report := Report{
		Cues:     len(pl.Cues),
		Segments: len(pl.Segments),
		Duration: pl.Duration,
		Hoists:   r.Count(),
	}
	report.Findings = append(report.Findings, travelRule(pl, r)...)
	report.Findings = append(report.Findings, speedRule(pl, r)...)
	report.Findings = append(report.Findings, loadRule(r)...)
	report.Findings = append(report.Findings, interlockRule(pl, r)...)
	report.Findings = append(report.Findings, overlapRule(pl)...)
	report.Findings = append(report.Findings, parkRule(pl, r)...)
	sortFindings(report.Findings)
	return report
}

func travelRule(pl *plan.Plan, r *rig.Rig) []Finding {
	var out []Finding
	for _, seg := range pl.Segments {
		hoist, ok := r.Hoist(seg.Hoist)
		if !ok {
			continue
		}
		if !hoist.Within(seg.To) {
			out = append(out, Finding{
				Rule: "travel", Severity: Fault, Cue: seg.Cue, SrcLine: seg.SrcLine,
				Message: fmt.Sprintf("%s is sent to %.2f m, outside its %.2f to %.2f m travel",
					seg.Hoist, seg.To, hoist.Low, hoist.High),
			})
		}
	}
	return out
}

func speedRule(pl *plan.Plan, r *rig.Rig) []Finding {
	var out []Finding
	for _, seg := range pl.Segments {
		hoist, ok := r.Hoist(seg.Hoist)
		if !ok {
			continue
		}
		if seg.Profile.Peak > hoist.Speed+1e-6 {
			out = append(out, Finding{
				Rule: "speed", Severity: Fault, Cue: seg.Cue, SrcLine: seg.SrcLine,
				Message: fmt.Sprintf("%s would have to reach %.3f m/s, above its %.3f m/s top speed",
					seg.Hoist, seg.Profile.Peak, hoist.Speed),
			})
		}
	}
	return out
}

func loadRule(r *rig.Rig) []Finding {
	var out []Finding
	for _, hoist := range r.Hoists() {
		if hoist.Load > hoist.Capacity+1e-6 {
			out = append(out, Finding{
				Rule: "load", Severity: Fault,
				Message: fmt.Sprintf("%s carries %.0f kg on a %.0f kg safe working load",
					hoist.ID, hoist.Load, hoist.Capacity),
			})
		}
	}
	return out
}

// sameZone reports whether two hoists share air above the stage. A hoist that is
// not interlocked with anything shares air with nobody.
func sameZone(r *rig.Rig, first, second string) bool {
	one := r.ZoneOf(first)
	two := r.ZoneOf(second)
	if one == nil || two == nil {
		return false
	}
	return one.Name == two.Name
}

func interlockRule(pl *plan.Plan, r *rig.Rig) []Finding {
	var out []Finding
	seen := make(map[string]bool)
	for i, first := range pl.Segments {
		for _, second := range pl.Segments[i+1:] {
			if first.Hoist == second.Hoist {
				continue
			}
			if !first.Overlaps(second) {
				continue
			}
			if !sameZone(r, first.Hoist, second.Hoist) {
				continue
			}
			zone := r.ZoneOf(first.Hoist)
			pair := first.Hoist + "|" + second.Hoist + "|" + first.Cue + "|" + second.Cue
			if seen[pair] {
				continue
			}
			seen[pair] = true
			out = append(out, Finding{
				Rule: "interlock", Severity: Fault, Cue: second.Cue, SrcLine: second.SrcLine,
				Message: fmt.Sprintf("%s and %s are interlocked in zone %s but both move between %.2f s and %.2f s",
					first.Hoist, second.Hoist, zone.Name,
					maxOf(first.Start, second.Start), minOf(first.End, second.End)),
			})
		}
	}
	return out
}

func overlapRule(pl *plan.Plan) []Finding {
	var out []Finding
	for i, first := range pl.Segments {
		for _, second := range pl.Segments[i+1:] {
			if first.Hoist != second.Hoist {
				continue
			}
			if !first.Overlaps(second) {
				continue
			}
			out = append(out, Finding{
				Rule: "overlap", Severity: Fault, Cue: second.Cue, SrcLine: second.SrcLine,
				Message: fmt.Sprintf("%s is sent from cue %s while it is still travelling on cue %s",
					second.Hoist, second.Cue, first.Cue),
			})
		}
	}
	return out
}

func parkRule(pl *plan.Plan, r *rig.Rig) []Finding {
	var out []Finding
	for _, hoist := range r.Hoists() {
		if len(pl.SegmentsFor(hoist.ID)) == 0 {
			continue
		}
		end, ok := pl.Ends[hoist.ID]
		if !ok {
			continue
		}
		if diff := end - hoist.Park; diff > 0.01 || diff < -0.01 {
			out = append(out, Finding{
				Rule: "park", Severity: Note,
				Message: fmt.Sprintf("%s ends the show at %.2f m, not at its %.2f m park height",
					hoist.ID, end, hoist.Park),
			})
		}
	}
	return out
}

func sortFindings(findings []Finding) {
	order := make(map[string]int, len(Rules()))
	for i, rule := range Rules() {
		order[rule] = i
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if order[findings[i].Rule] != order[findings[j].Rule] {
			return order[findings[i].Rule] < order[findings[j].Rule]
		}
		if findings[i].SrcLine != findings[j].SrcLine {
			return findings[i].SrcLine < findings[j].SrcLine
		}
		return findings[i].Message < findings[j].Message
	})
}

func maxOf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minOf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
