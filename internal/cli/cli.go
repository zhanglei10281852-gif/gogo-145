// Package cli is the command line front end of batten, the flying cue sheet
// compiler.
//
// Every command reads one cue script, either a built-in example chosen with
// -show or a file given with -file, hangs the rig, compiles the cue stack onto
// the show clock and then reports on one aspect of the result.
//
// Exit codes: 0 when the command ran and found nothing wrong, 1 when the script
// could not be read, hung or compiled, and 2 when the command ran but the safety
// rules found something.
package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"batten/internal/cue"
	"batten/internal/plan"
	"batten/internal/rig"
	"batten/internal/safety"
	"batten/internal/sheet"
)

// Exit codes.
const (
	// ExitOK means the command ran and found nothing wrong.
	ExitOK = 0
	// ExitFailed means the script could not be read or compiled.
	ExitFailed = 1
	// ExitFindings means the command ran but the safety rules found something.
	ExitFindings = 2
)

type command struct {
	name  string
	about string
	run   func(*session) int
}

var commands = []command{
	{"shows", "list the example cue scripts", runShows},
	{"source", "print the cue script", runSource},
	{"plot", "draw the hanging plot", runPlot},
	{"cues", "print the cue sheet the operator calls from", runCues},
	{"timeline", "draw every move against the show clock", runTimeline},
	{"report", "list what each hoist is asked to do", runReport},
	{"steps", "write the step table for the flying system", runSteps},
	{"trace", "print where every hoist is through the show", runTrace},
	{"profile", "print the speed profile of one hoist's moves", runProfile},
	{"check", "report everything that would stop the show", runCheck},
}

type session struct {
	out   io.Writer
	err   io.Writer
	name  string
	text  string
	hoist string
	width int

	show *cue.Show
	rig  *rig.Rig
	plan *plan.Plan
}

// Run executes one command and returns the process exit code.
func Run(args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		usage(errOut)
		return ExitFailed
	}
	name := args[0]
	if name == "-h" || name == "--help" || name == "help" {
		usage(out)
		return ExitOK
	}
	var chosen *command
	for i := range commands {
		if commands[i].name == name {
			chosen = &commands[i]
			break
		}
	}
	if chosen == nil {
		fmt.Fprintf(errOut, "batten: %q is not a command\n", name)
		usage(errOut)
		return ExitFailed
	}

	set := flag.NewFlagSet("batten "+name, flag.ContinueOnError)
	set.SetOutput(errOut)
	show := set.String("show", "flyout", "name of a built-in cue script")
	file := set.String("file", "", "path to a cue script")
	hoist := set.String("hoist", "", "name of one hoist")
	width := set.Int("width", 60, "columns for the timeline")
	if err := set.Parse(args[1:]); err != nil {
		return ExitFailed
	}

	s := &session{out: out, err: errOut, hoist: *hoist, width: *width}
	if chosen.name != "shows" {
		if err := s.read(*show, *file); err != nil {
			fmt.Fprintf(errOut, "batten: %v\n", err)
			return ExitFailed
		}
		// source prints the script as written, so it does not have to parse.
		if chosen.name != "source" {
			if err := s.parse(); err != nil {
				fmt.Fprintf(errOut, "batten: %v\n", err)
				return ExitFailed
			}
		}
	}
	return chosen.run(s)
}

func usage(w io.Writer) {
	fmt.Fprintf(w, "batten compiles flying cue scripts into timed step tables for a theatre flying system.\n\n")
	fmt.Fprintf(w, "usage: batten <command> [-show name | -file path] [-hoist name] [-width n]\n\n")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-9s %s\n", c.name, c.about)
	}
	fmt.Fprintf(w, "\nexit codes: 0 nothing wrong, 1 could not compile, 2 the safety rules found something\n")
}

func (s *session) read(show, file string) error {
	if file != "" {
		raw, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("cannot read %s: %v", file, err)
		}
		s.name = file
		s.text = string(raw)
		return nil
	}
	built, ok := Builtin(show)
	if !ok {
		return fmt.Errorf("%q is not a built-in show, try batten shows", show)
	}
	s.name = built.Name
	s.text = built.Text
	return nil
}

func (s *session) parse() error {
	parsed, err := cue.Parse(s.name, s.text)
	if err != nil {
		return err
	}
	s.show = parsed
	return nil
}

func (s *session) hang() error {
	if s.rig != nil {
		return nil
	}
	r, err := plan.Hang(s.show)
	if err != nil {
		return err
	}
	s.rig = r
	return nil
}

func (s *session) compile() error {
	if s.plan != nil {
		return nil
	}
	if err := s.hang(); err != nil {
		return err
	}
	pl, err := plan.Compile(s.show, s.rig)
	if err != nil {
		return err
	}
	s.plan = pl
	return nil
}

func (s *session) fail(err error) int {
	fmt.Fprintf(s.err, "batten: %v\n", err)
	return ExitFailed
}

func runShows(s *session) int {
	for _, show := range Builtins() {
		fmt.Fprintf(s.out, "%-10s %s\n", show.Name, show.About)
	}
	return ExitOK
}

func runSource(s *session) int {
	fmt.Fprint(s.out, s.text)
	return ExitOK
}

func runPlot(s *session) int {
	if err := s.hang(); err != nil {
		return s.fail(err)
	}
	fmt.Fprint(s.out, s.rig.Plot())
	for _, zone := range s.rig.Zones() {
		fmt.Fprintf(s.out, "zone %-10s %s\n", zone.Name, strings.Join(zone.Members, " "))
	}
	if loose := s.rig.Unzoned(); len(loose) > 0 {
		fmt.Fprintf(s.out, "not interlocked: %s\n", strings.Join(loose, " "))
	}
	return ExitOK
}

func runCues(s *session) int {
	if err := s.compile(); err != nil {
		return s.fail(err)
	}
	fmt.Fprint(s.out, sheet.CueSheet(s.plan))
	return ExitOK
}

func runTimeline(s *session) int {
	if err := s.compile(); err != nil {
		return s.fail(err)
	}
	fmt.Fprint(s.out, sheet.Timeline(s.plan, s.width))
	return ExitOK
}

func runReport(s *session) int {
	if err := s.compile(); err != nil {
		return s.fail(err)
	}
	fmt.Fprint(s.out, sheet.AxisReport(s.plan, s.rig))
	return ExitOK
}

func runSteps(s *session) int {
	if err := s.compile(); err != nil {
		return s.fail(err)
	}
	fmt.Fprint(s.out, sheet.StepTable(s.plan, s.rig))
	return ExitOK
}

func runTrace(s *session) int {
	if err := s.compile(); err != nil {
		return s.fail(err)
	}
	fmt.Fprint(s.out, sheet.Trace(s.plan, s.rig, 10))
	return ExitOK
}

func runProfile(s *session) int {
	if err := s.compile(); err != nil {
		return s.fail(err)
	}
	name := s.hoist
	if name == "" {
		hoists := s.rig.Hoists()
		if len(hoists) == 0 {
			return s.fail(fmt.Errorf("the show hangs no hoists"))
		}
		name = hoists[0].ID
	}
	if !s.rig.Has(name) {
		return s.fail(fmt.Errorf("%q is not a hoist in this show", name))
	}
	segments := s.plan.SegmentsFor(name)
	fmt.Fprintf(s.out, "%s: %d moves, %.2f m travelled, peak %.3f m/s\n",
		name, len(segments), s.plan.Travel(name), s.plan.Peak(name))
	for _, seg := range segments {
		fmt.Fprintf(s.out, "  cue %-8s %6.2f -> %6.2f m  %s\n",
			seg.Cue, seg.From, seg.To, seg.Profile.Describe())
	}
	if len(segments) == 0 {
		return ExitFindings
	}
	return ExitOK
}

func runCheck(s *session) int {
	if err := s.compile(); err != nil {
		return s.fail(err)
	}
	report := safety.Check(s.plan, s.rig)
	fmt.Fprint(s.out, sheet.Findings(report))
	if !report.Clean() {
		return ExitFindings
	}
	return ExitOK
}
