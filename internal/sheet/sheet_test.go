package sheet

import (
	"strings"
	"testing"

	"batten/internal/cue"
	"batten/internal/plan"
	"batten/internal/rig"
	"batten/internal/safety"
)

const script = `HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST CL1 LINE 10 LOW 0.5 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
LOAD  LX1 280 AS lx-bar-1
LOAD  CL1 180 AS blue-cloth
ZONE  house LX1 CL1
CUE 10
MOVE CL1 TO 2.0 IN 16.0
CUE 20
MOVE LX1 TO 6.0 IN 10.0
CUE 30 ONEND 20 AFTER 1.0
MOVE CL1 TO 12.0 IN 16.0
CUE 40
MOVE LX1 TO 12.0 IN 10.0
`

func build(t *testing.T) (*plan.Plan, *rig.Rig) {
	t.Helper()
	show, err := cue.Parse("test", script)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	r, err := plan.Hang(show)
	if err != nil {
		t.Fatalf("hang: %v", err)
	}
	pl, err := plan.Compile(show, r)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return pl, r
}

func TestCueSheet(t *testing.T) {
	pl, _ := build(t)
	out := CueSheet(pl)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	// a header, a column row and one line per cue
	if len(lines) != 2+len(pl.Cues) {
		t.Fatalf("the cue sheet has %d lines for %d cues:\n%s", len(lines), len(pl.Cues), out)
	}
	if !strings.HasPrefix(lines[0], "test: 4 cues, 4 moves") {
		t.Fatalf("the first line is %q", lines[0])
	}
	for _, want := range []string{"standby", "onend", "20+1.0", "CL1 12.00->2.00", "LX1 12.00->6.00"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the cue sheet has no %q:\n%s", want, out)
		}
	}
}

func TestTimeline(t *testing.T) {
	pl, _ := build(t)
	out := Timeline(pl, 40)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 1+len(pl.Segments) {
		t.Fatalf("the timeline has %d lines for %d moves:\n%s", len(lines), len(pl.Segments), out)
	}
	if !strings.Contains(lines[0], "40 columns") {
		t.Fatalf("the header is %q", lines[0])
	}
	if !strings.Contains(out, "=") {
		t.Fatalf("the timeline draws no bars:\n%s", out)
	}
	if !strings.Contains(out, " in\n") || !strings.Contains(out, " up\n") {
		t.Fatalf("the timeline does not say which way each move goes:\n%s", out)
	}
	// The first move starts at the left edge of its bar field, later ones are
	// indented into the show clock.
	if !strings.Contains(lines[1], "CL1    =") {
		t.Fatalf("the first bar should start at the left:\n%s", lines[1])
	}
	if !strings.Contains(lines[2], "LX1     ") {
		t.Fatalf("the second bar should be indented:\n%s", lines[2])
	}
	// A silly width falls back to something readable.
	if narrow := Timeline(pl, 3); !strings.Contains(narrow, "60 columns") {
		t.Fatalf("a narrow timeline reads:\n%s", narrow)
	}
}

func TestAxisReport(t *testing.T) {
	pl, r := build(t)
	out := AxisReport(pl, r)
	if !strings.Contains(out, "hanging plot as worked out") {
		t.Fatalf("the report has no plot:\n%s", out)
	}
	body := strings.SplitN(out, "hanging plot as worked out", 2)
	rows := strings.Split(strings.TrimRight(body[0], "\n"), "\n")
	if len(rows) != 1+r.Count() {
		t.Fatalf("the report has %d rows for %d hoists:\n%s", len(rows), r.Count(), out)
	}
	// CL1 travels twenty metres and LX1 twelve, so CL1 is listed first.
	if !strings.HasPrefix(rows[1], "CL1") {
		t.Fatalf("the busiest hoist should be first:\n%s", rows[1])
	}
	if !strings.HasPrefix(rows[2], "LX1") {
		t.Fatalf("the second row is %q", rows[2])
	}
	// The plot underneath is still in line order.
	plot := body[1]
	if strings.Index(plot, "LX1") > strings.Index(plot, "CL1") {
		t.Fatalf("the plot is not in line order:\n%s", plot)
	}
	for _, want := range []string{"lx-bar-1", "blue-cloth", "house"} {
		if !strings.Contains(plot, want) {
			t.Fatalf("the plot has no %q:\n%s", want, plot)
		}
	}
}

func TestStepTable(t *testing.T) {
	pl, r := build(t)
	out := StepTable(pl, r)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 2+len(pl.Segments) {
		t.Fatalf("the step table has %d lines for %d moves:\n%s", len(lines), len(pl.Segments), out)
	}
	if !strings.HasPrefix(lines[0], "# test, 4 steps") {
		t.Fatalf("the header is %q", lines[0])
	}
	if !strings.Contains(out, "trapezoid") {
		t.Fatalf("the step table does not name the shape of the moves:\n%s", out)
	}
	if !strings.Contains(lines[2], "    1 10") {
		t.Fatalf("the first step is %q", lines[2])
	}
}

func TestFindings(t *testing.T) {
	pl, r := build(t)
	clear := safety.Check(pl, r)
	out := Findings(clear)
	if !strings.Contains(out, "verdict clear") || !strings.Contains(out, "nothing found") {
		t.Fatalf("a clear report reads:\n%s", out)
	}

	show, err := cue.Parse("bad", `HOIST TR1 LINE 6 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
HOIST TR2 LINE 8 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
LOAD  TR1 900 AS truss
ZONE  upstage TR1 TR2
CUE 10
MOVE TR1 TO 6.0 IN 12.0
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	badRig, err := plan.Hang(show)
	if err != nil {
		t.Fatalf("hang: %v", err)
	}
	badPlan, err := plan.Compile(show, badRig)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	report := safety.Check(badPlan, badRig)
	out = Findings(report)
	if !strings.Contains(out, "verdict fault") {
		t.Fatalf("an overloaded report reads:\n%s", out)
	}
	if !strings.Contains(out, "rules load, park") {
		t.Fatalf("the report does not name the rules:\n%s", out)
	}
	if !strings.Contains(out, "fault  load") || !strings.Contains(out, "note   park") {
		t.Fatalf("the finding lines are missing:\n%s", out)
	}
}

func TestTrace(t *testing.T) {
	pl, r := build(t)
	out := Trace(pl, r, 4)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("a four step trace has %d lines:\n%s", len(lines), out)
	}
	if !strings.Contains(lines[0], "LX1") || !strings.Contains(lines[0], "CL1") {
		t.Fatalf("the header is %q", lines[0])
	}
	if !strings.Contains(lines[1], "    0.00") {
		t.Fatalf("the trace should start at zero: %q", lines[1])
	}
	// Everything is back at park by the end.
	if !strings.Contains(lines[5], "   12.00    12.00") {
		t.Fatalf("the last row is %q", lines[5])
	}
	if short := Trace(pl, r, 1); len(strings.Split(strings.TrimRight(short, "\n"), "\n")) != 10 {
		t.Fatalf("a silly step count should fall back to something readable:\n%s", short)
	}
}
