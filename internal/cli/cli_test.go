package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestUsage(t *testing.T) {
	code, _, errOut := run()
	if code != ExitFailed || !strings.Contains(errOut, "usage: batten") {
		t.Fatalf("no command exits %d with %q", code, errOut)
	}
	code, out, _ := run("help")
	if code != ExitOK || !strings.Contains(out, "exit codes") {
		t.Fatalf("help exits %d and prints %q", code, out)
	}
	for _, flag := range []string{"-h", "--help"} {
		if code, _, _ := run(flag); code != ExitOK {
			t.Fatalf("%s exits %d", flag, code)
		}
	}
	code, _, errOut = run("fly")
	if code != ExitFailed || !strings.Contains(errOut, "is not a command") {
		t.Fatalf("an unknown command exits %d with %q", code, errOut)
	}
	if code, _, _ := run("check", "-nonsense"); code != ExitFailed {
		t.Fatalf("an unknown flag exits %d", code)
	}
}

func TestShowsCommand(t *testing.T) {
	code, out, _ := run("shows")
	if code != ExitOK {
		t.Fatalf("shows exits %d", code)
	}
	for _, show := range Builtins() {
		if !strings.Contains(out, show.Name) || !strings.Contains(out, show.About) {
			t.Fatalf("the list is missing %s:\n%s", show.Name, out)
		}
	}
	if len(Builtins()) < 5 {
		t.Fatalf("only %d example shows ship with the tool", len(Builtins()))
	}
	if _, ok := Builtin("nope"); ok {
		t.Fatal("nope is not a built-in show")
	}
}

func TestEveryExampleParsesOrIsRefused(t *testing.T) {
	// Every example either compiles or is refused with a reason: the examples
	// double as the fixtures the safety rules are exercised against.
	for _, show := range Builtins() {
		show := show
		t.Run(show.Name, func(t *testing.T) {
			code, out, errOut := run("cues", "-show", show.Name)
			switch code {
			case ExitOK:
				if !strings.Contains(out, "cues,") {
					t.Fatalf("%s compiled but printed %q", show.Name, out)
				}
			case ExitFailed:
				if !strings.HasPrefix(errOut, "batten: ") {
					t.Fatalf("%s was refused with %q", show.Name, errOut)
				}
			default:
				t.Fatalf("%s exits %d", show.Name, code)
			}
			if code, source, _ := run("source", "-show", show.Name); code != ExitOK || source != show.Text {
				t.Fatalf("source of %s exits %d", show.Name, code)
			}
		})
	}
}

func TestPlot(t *testing.T) {
	code, out, _ := run("plot", "-show", "flyout")
	if code != ExitOK {
		t.Fatalf("plot exits %d", code)
	}
	for _, want := range []string{"line", "LX1", "blue-cloth", "3 hoists", "zone midstage"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the plot has no %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "not interlocked") {
		t.Fatalf("every hoist in flyout is interlocked:\n%s", out)
	}
}

func TestCuesAndCheckOnAClearShow(t *testing.T) {
	code, out, _ := run("cues", "-show", "flyout")
	if code != ExitOK {
		t.Fatalf("cues exits %d", code)
	}
	if !strings.Contains(out, "flyout: 4 cues, 4 moves") {
		t.Fatalf("the cue sheet header is %q", strings.SplitN(out, "\n", 2)[0])
	}
	code, out, _ = run("check", "-show", "flyout")
	if code != ExitOK || !strings.Contains(out, "verdict clear") {
		t.Fatalf("flyout should be clear, exits %d:\n%s", code, out)
	}
}

func TestCheckReportsFaults(t *testing.T) {
	for _, tc := range []struct {
		show string
		rule string
	}{
		{"heavy", "load"},
		{"deadhang", "travel"},
		{"sprint", "speed"},
	} {
		code, out, _ := run("check", "-show", tc.show)
		if code != ExitFindings {
			t.Fatalf("%s should report something, exits %d:\n%s", tc.show, code, out)
		}
		if !strings.Contains(out, tc.rule) {
			t.Fatalf("%s should trip the %s rule:\n%s", tc.show, tc.rule, out)
		}
		if !strings.Contains(out, "verdict fault") {
			t.Fatalf("%s reads:\n%s", tc.show, out)
		}
	}
}

func TestTimelineReportStepsTrace(t *testing.T) {
	code, out, _ := run("timeline", "-show", "flyout", "-width", "30")
	if code != ExitOK || !strings.Contains(out, "30 columns") {
		t.Fatalf("timeline exits %d and prints:\n%s", code, out)
	}

	code, out, _ = run("report", "-show", "flyout")
	if code != ExitOK {
		t.Fatalf("report exits %d", code)
	}
	if !strings.Contains(out, "hanging plot as worked out") {
		t.Fatalf("the report has no plot:\n%s", out)
	}

	code, out, _ = run("steps", "-show", "flyout")
	if code != ExitOK || !strings.Contains(out, "# flyout, 4 steps") {
		t.Fatalf("steps exits %d and prints:\n%s", code, out)
	}

	code, out, _ = run("trace", "-show", "flyout")
	if code != ExitOK || !strings.Contains(out, "time(s)") {
		t.Fatalf("trace exits %d and prints:\n%s", code, out)
	}
}

func TestProfile(t *testing.T) {
	code, out, _ := run("profile", "-show", "flyout", "-hoist", "CL1")
	if code != ExitOK {
		t.Fatalf("profile exits %d", code)
	}
	if !strings.Contains(out, "CL1: 2 moves") {
		t.Fatalf("the profile header is %q", strings.SplitN(out, "\n", 2)[0])
	}
	if !strings.Contains(out, "trapezoid") {
		t.Fatalf("the profile does not describe the moves:\n%s", out)
	}

	// Without -hoist the first hoist on the rig is described.
	code, out, _ = run("profile", "-show", "flyout")
	if code != ExitOK || !strings.Contains(out, "LX1:") {
		t.Fatalf("profile with no hoist exits %d and prints:\n%s", code, out)
	}

	// A hoist that never moves is reported as such.
	code, out, _ = run("profile", "-show", "flyout", "-hoist", "LX2")
	if code != ExitFindings || !strings.Contains(out, "LX2: 0 moves") {
		t.Fatalf("an idle hoist exits %d and prints:\n%s", code, out)
	}

	code, _, errOut := run("profile", "-show", "flyout", "-hoist", "ZZ")
	if code != ExitFailed || !strings.Contains(errOut, "not a hoist in this show") {
		t.Fatalf("an unknown hoist exits %d with %q", code, errOut)
	}
}

func TestFileHandling(t *testing.T) {
	code, _, errOut := run("check", "-file", filepath.Join(t.TempDir(), "missing.cues"))
	if code != ExitFailed || !strings.Contains(errOut, "cannot read") {
		t.Fatalf("a missing file exits %d with %q", code, errOut)
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "broken.cues")
	if err := os.WriteFile(path, []byte("FLY LX1\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	code, _, errOut = run("check", "-file", path)
	if code != ExitFailed || !strings.Contains(errOut, "line 1") {
		t.Fatalf("a broken file exits %d with %q", code, errOut)
	}

	good := filepath.Join(dir, "good.cues")
	body := `HOIST LX1 LINE 4 LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST LX2 LINE 6 LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
ZONE house LX1 LX2
CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20
MOVE LX1 TO 12.0 IN 10.0
`
	if err := os.WriteFile(good, []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	code, out, _ := run("check", "-file", good)
	if code != ExitOK || !strings.Contains(out, "verdict clear") {
		t.Fatalf("a good file exits %d and prints:\n%s", code, out)
	}

	code, _, errOut = run("check", "-show", "nope")
	if code != ExitFailed || !strings.Contains(errOut, "not a built-in show") {
		t.Fatalf("an unknown show exits %d with %q", code, errOut)
	}
}
