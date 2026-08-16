package cli

import "sort"

// Show is one of the example cue scripts shipped with the tool. They double as
// the fixtures the safety rules are exercised against.
type Show struct {
	Name  string
	About string
	Text  string
}

var builtins = map[string]Show{
	"flyout": {
		Name:  "flyout",
		About: "three hoists taking a cloth out and back in again",
		Text: `# a simple fly out and fly in
HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST LX2 LINE 8  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST CL1 LINE 12 LOW 0.5 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
LOAD  LX1 280 AS lx-bar-1
LOAD  LX2 260 AS lx-bar-2
LOAD  CL1 180 AS blue-cloth
ZONE  midstage LX1 LX2 CL1
CUE 10
MOVE CL1 TO 2.0 IN 16.0
CUE 20
MOVE LX1 TO 6.0 IN 10.0
CUE 30 ONEND 20 AFTER 1.0
MOVE CL1 TO 12.0 IN 16.0
CUE 40
MOVE LX1 TO 12.0 IN 10.0
`,
	},
	"transform": {
		Name:  "transform",
		About: "a scene change where one cue moves two hoists at once",
		Text: `# the transform: the bar comes in while the cloth flies out behind it
HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST CL1 LINE 10 LOW 0.5 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
HOIST TR1 LINE 18 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
HOIST TR2 LINE 20 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
LOAD  LX1 300 AS lx-bar-1
LOAD  CL1 200 AS town-cloth
LOAD  TR1 420 AS truss-sr
LOAD  TR2 380 AS truss-sl
ZONE  downstage LX1 TR1
ZONE  upstage   CL1 TR2
CUE 100
MOVE LX1 TO 3.0 IN 12.0
MOVE CL1 TO 2.0 IN 24.0
CUE 110
MOVE TR2 TO 5.0 IN 16.0
CUE 120 ONEND 110 AFTER 2.0
MOVE LX1 TO 12.0 IN 12.0
CUE 130
MOVE CL1 TO 12.0 IN 24.0
MOVE TR1 TO 5.0 IN 16.0
CUE 140
MOVE TR1 TO 12.0 IN 16.0
MOVE TR2 TO 12.0 IN 16.0
`,
	},
	"creep": {
		Name:  "creep",
		About: "short moves that never get up to speed",
		Text: `# a slow creep: every move is too short to reach the hoist's speed
HOIST LX1 LINE 4 LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 8.00
HOIST LX2 LINE 6 LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 8.00
LOAD  LX1 240 AS lx-bar-1
LOAD  LX2 240 AS lx-bar-2
ZONE  midstage LX1 LX2
CUE 200
MOVE LX1 TO 6.50 AT 1.20
CUE 210 ONEND 200 AFTER 0.5
MOVE LX2 TO 6.50 AT 1.20
CUE 220 ONEND 210 AFTER 0.5
MOVE LX1 TO 8.00 AT 1.20
CUE 230 ONEND 220 AFTER 0.5
MOVE LX2 TO 8.00 AT 1.20
`,
	},
	"heavy": {
		Name:  "heavy",
		About: "a truss loaded past its safe working load",
		Text: `# the truss is overloaded
HOIST TR1 LINE 6 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
HOIST TR2 LINE 8 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
LOAD  TR1 780 AS truss-and-speakers
LOAD  TR2 520 AS truss
ZONE  upstage TR1 TR2
CUE 300
MOVE TR1 TO 6.0 IN 12.0
CUE 310 ONEND 300 AFTER 1.0
MOVE TR1 TO 12.0 IN 12.0
`,
	},
	"deadhang": {
		Name:  "deadhang",
		About: "a cloth sent below its in height and left away from park",
		Text: `# the gauze is sent into the stage floor
HOIST CL1 LINE 10 LOW 1.0 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
HOIST CL2 LINE 12 LOW 1.0 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
LOAD  CL1 160 AS gauze
LOAD  CL2 160 AS backcloth
ZONE  upstage CL1 CL2
CUE 400
MOVE CL1 TO 0.20 IN 20.0
CUE 410 ONEND 400 AFTER 1.0
MOVE CL2 TO 4.00 IN 16.0
`,
	},
	"sprint": {
		Name:  "sprint",
		About: "a move asked for faster than the hoist can run",
		Text: `# ten metres in nine seconds is beyond this hoist's top speed
HOIST CL1 LINE 10 LOW 0.5 HIGH 14.0 SPEED 0.90 ACCEL 0.60 CAPACITY 400 PARK 12.0
HOIST CL2 LINE 14 LOW 0.5 HIGH 14.0 SPEED 0.90 ACCEL 0.60 CAPACITY 400 PARK 12.0
LOAD  CL1 150 AS gauze
LOAD  CL2 150 AS backcloth
ZONE  upstage CL1 CL2
CUE 500
MOVE CL1 TO 2.0 IN 9.0
CUE 510 ONEND 500 AFTER 1.0
MOVE CL1 TO 12.0 IN 16.0
`,
	},
	"twincue": {
		Name:  "twincue",
		About: "a cue sheet with the same cue number used twice",
		Text: `# cue 20 is in the stack twice
HOIST LX1 LINE 4 LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST LX2 LINE 8 LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
LOAD  LX1 240 AS lx-bar-1
LOAD  LX2 240 AS lx-bar-2
ZONE  midstage LX1 LX2
CUE 20
MOVE LX1 TO 6.0 IN 10.0
CUE 20
MOVE LX2 TO 6.0 IN 10.0
CUE 30 ONEND 20 AFTER 1.0
MOVE LX1 TO 12.0 IN 10.0
`,
	},
	"loner": {
		Name:  "loner",
		About: "an orchestra pit lift that is interlocked with nothing",
		Text: `# the pit lift shares air with nothing, so it may move alongside a bar
HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST LX2 LINE 8  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST PIT LINE 20 LOW 0.5 HIGH 4.00 SPEED 0.40 ACCEL 0.20 CAPACITY 900 PARK 2.0
LOAD  LX1 240 AS lx-bar-1
LOAD  LX2 240 AS lx-bar-2
LOAD  PIT 600 AS pit-lift
ZONE  midstage LX1 LX2
CUE 600
MOVE PIT TO 0.60 IN 10.0
CUE 610 ONCUE 600 AFTER 2.0
MOVE LX1 TO 6.00 IN 10.0
CUE 620 ONEND 610 AFTER 1.0
MOVE PIT TO 2.00 IN 10.0
CUE 630 ONCUE 620 AFTER 2.0
MOVE LX1 TO 12.00 IN 10.0
`,
	},
}

// Builtin looks an example show up by name.
func Builtin(name string) (Show, bool) {
	s, ok := builtins[name]
	return s, ok
}

// Builtins lists the example shows by name.
func Builtins() []Show {
	names := make([]string, 0, len(builtins))
	for name := range builtins {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]Show, 0, len(names))
	for _, name := range names {
		out = append(out, builtins[name])
	}
	return out
}
