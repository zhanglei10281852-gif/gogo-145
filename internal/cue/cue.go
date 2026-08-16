// Package cue reads a flying cue script and turns it into the cue stack the
// compiler works from.
//
// A script is line oriented, # starts a comment and keywords are case
// insensitive. The rig is hung first, then the cues:
//
//	HOIST LX3 LINE 12 LOW 0.5 HIGH 14.0 SPEED 1.2 ACCEL 0.6 CAPACITY 500
//	LOAD  LX3 320 AS lx-bar-3
//	PARK  LX3 12.0
//	ZONE  downstage LX1 LX2 LX3
//	CUE 12
//	MOVE LX3 TO 2.5 IN 6.0
//	CUE 12.5 ONCUE 12 AFTER 2.0
//	MOVE LX2 TO 1.0 AT 0.8
//
// A cue with no trigger of its own is a standby: the operator takes it when the
// cue before it has finished. AFTER on its own hangs the cue off the start of
// the cue before it. ONCUE counts from another cue starting, ONEND from another
// cue finishing.
package cue

import (
	"fmt"
	"strconv"
	"strings"
)

// Trigger says what a cue waits for.
type Trigger string

const (
	// Standby is taken by the operator when the previous cue has finished.
	Standby Trigger = "standby"
	// OnCue counts from another cue starting.
	OnCue Trigger = "oncue"
	// OnEnd counts from another cue finishing.
	OnEnd Trigger = "onend"
)

// HoistDecl hangs a hoist on the rig.
type HoistDecl struct {
	ID       string
	Line     int
	Low      float64
	High     float64
	Speed    float64
	Accel    float64
	Capacity float64
	SrcLine  int
}

// LoadDecl records what is hung on a hoist.
type LoadDecl struct {
	ID        string
	Kilograms float64
	Payload   string
	SrcLine   int
}

// ParkDecl records where a hoist sits before and after the show.
type ParkDecl struct {
	ID      string
	Height  float64
	SrcLine int
}

// ZoneDecl interlocks a set of hoists.
type ZoneDecl struct {
	Name    string
	Members []string
	SrcLine int
}

// Move is one hoist going to one height inside a cue. Exactly one of Seconds
// and Speed is set.
type Move struct {
	Hoist   string
	To      float64
	Seconds float64
	Speed   float64
	SrcLine int
}

// Timed reports whether the move was asked for in a time rather than at a speed.
func (m Move) Timed() bool { return m.Seconds > 0 }

// Cue is one entry of the cue stack.
type Cue struct {
	Label   string
	Trigger Trigger
	Ref     string
	Delay   float64
	Moves   []Move
	SrcLine int
}

// Show is a parsed cue script.
type Show struct {
	Name   string
	Hoists []HoistDecl
	Loads  []LoadDecl
	Parks  []ParkDecl
	Zones  []ZoneDecl
	Cues   []Cue
}

// Cue looks a cue up by label.
func (s *Show) Cue(label string) (Cue, bool) {
	for _, c := range s.Cues {
		if c.Label == label {
			return c, true
		}
	}
	return Cue{}, false
}

// Moves counts every move in the show.
func (s *Show) Moves() int {
	total := 0
	for _, c := range s.Cues {
		total += len(c.Moves)
	}
	return total
}

// Error is a parse error that knows which line it came from.
type Error struct {
	Line int
	Text string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Text) }

type parser struct {
	show   *Show
	hoists map[string]HoistDecl
	labels map[string]int
	line   int
}

func (ps *parser) fail(format string, args ...any) error {
	return &Error{Line: ps.line, Text: fmt.Sprintf(format, args...)}
}

// Parse reads a cue script.
func Parse(name, text string) (*Show, error) {
	ps := &parser{
		show:   &Show{Name: name},
		hoists: make(map[string]HoistDecl),
		labels: make(map[string]int),
	}
	for number, raw := range strings.Split(text, "\n") {
		ps.line = number + 1
		body := raw
		if cut := strings.IndexByte(body, '#'); cut >= 0 {
			body = body[:cut]
		}
		fields := strings.Fields(body)
		if len(fields) == 0 {
			continue
		}
		if err := ps.statement(fields); err != nil {
			return nil, err
		}
	}
	if len(ps.show.Hoists) == 0 {
		return nil, &Error{Line: 0, Text: "the show hangs no hoists"}
	}
	if len(ps.show.Cues) == 0 {
		return nil, &Error{Line: 0, Text: "the show has no cues"}
	}
	for _, c := range ps.show.Cues {
		if len(c.Moves) == 0 {
			return nil, &Error{Line: c.SrcLine, Text: fmt.Sprintf("cue %s moves nothing", c.Label)}
		}
	}
	return ps.show, nil
}

func (ps *parser) statement(fields []string) error {
	switch strings.ToUpper(fields[0]) {
	case "HOIST":
		return ps.hoist(fields)
	case "LOAD":
		return ps.load(fields)
	case "PARK":
		return ps.park(fields)
	case "ZONE":
		return ps.zone(fields)
	case "CUE":
		return ps.cue(fields)
	case "MOVE":
		return ps.move(fields)
	}
	return ps.fail("%q is not a cue script command", fields[0])
}

func (ps *parser) hoist(fields []string) error {
	// HOIST <id> LINE <n> LOW <m> HIGH <m> SPEED <v> ACCEL <a> CAPACITY <kg>
	if len(fields) != 16 {
		return ps.fail("HOIST needs a name then LINE, LOW, HIGH, SPEED, ACCEL and CAPACITY with a value each")
	}
	for at, word := range map[int]string{2: "LINE", 4: "LOW", 6: "HIGH", 8: "SPEED", 10: "ACCEL", 12: "CAPACITY"} {
		if !strings.EqualFold(fields[at], word) {
			return ps.fail("HOIST expects %s where it found %q", word, fields[at])
		}
	}
	if !strings.EqualFold(fields[14], "PARK") {
		return ps.fail("HOIST expects PARK where it found %q", fields[14])
	}
	id := fields[1]
	if _, taken := ps.hoists[id]; taken {
		return ps.fail("hoist %s is hung twice", id)
	}
	line, err := ps.integer(fields[3], "line number")
	if err != nil {
		return err
	}
	numbers := make([]float64, 0, 6)
	for _, at := range []int{5, 7, 9, 11, 13, 15} {
		value, err := ps.number(fields[at])
		if err != nil {
			return err
		}
		numbers = append(numbers, value)
	}
	decl := HoistDecl{
		ID: id, Line: line,
		Low: numbers[0], High: numbers[1], Speed: numbers[2],
		Accel: numbers[3], Capacity: numbers[4],
		SrcLine: ps.line,
	}
	park := numbers[5]
	ps.hoists[id] = decl
	ps.show.Hoists = append(ps.show.Hoists, decl)
	ps.show.Parks = append(ps.show.Parks, ParkDecl{ID: id, Height: park, SrcLine: ps.line})
	return nil
}

func (ps *parser) load(fields []string) error {
	// LOAD <id> <kg> AS <payload>
	if len(fields) != 5 || !strings.EqualFold(fields[3], "AS") {
		return ps.fail("LOAD needs a hoist, a weight in kilograms, AS and what is hung on it")
	}
	if err := ps.known(fields[1]); err != nil {
		return err
	}
	kilograms, err := ps.number(fields[2])
	if err != nil {
		return err
	}
	if kilograms < 0 {
		return ps.fail("a load of %.1f kg is not a load", kilograms)
	}
	ps.show.Loads = append(ps.show.Loads, LoadDecl{
		ID: fields[1], Kilograms: kilograms, Payload: fields[4], SrcLine: ps.line,
	})
	return nil
}

func (ps *parser) park(fields []string) error {
	// PARK <id> <m>
	if len(fields) != 3 {
		return ps.fail("PARK needs a hoist and a height")
	}
	if err := ps.known(fields[1]); err != nil {
		return err
	}
	height, err := ps.number(fields[2])
	if err != nil {
		return err
	}
	ps.show.Parks = append(ps.show.Parks, ParkDecl{ID: fields[1], Height: height, SrcLine: ps.line})
	return nil
}

func (ps *parser) zone(fields []string) error {
	// ZONE <name> <id> <id> ...
	if len(fields) < 4 {
		return ps.fail("ZONE needs a name and at least two hoists")
	}
	seen := make(map[string]bool)
	members := make([]string, 0, len(fields)-2)
	for _, id := range fields[2:] {
		if err := ps.known(id); err != nil {
			return err
		}
		if seen[id] {
			return ps.fail("zone %s names %s twice", fields[1], id)
		}
		seen[id] = true
		members = append(members, id)
	}
	ps.show.Zones = append(ps.show.Zones, ZoneDecl{Name: fields[1], Members: members, SrcLine: ps.line})
	return nil
}

func (ps *parser) cue(fields []string) error {
	// CUE <label> [AFTER <s> | ONCUE <ref> AFTER <s> | ONEND <ref> AFTER <s>]
	if len(fields) != 2 && len(fields) != 4 && len(fields) != 6 {
		return ps.fail("CUE needs a label, and may add AFTER, ONCUE or ONEND")
	}
	label := fields[1]
	if at, taken := ps.labels[label]; taken {
		return ps.fail("cue %s is already in the stack, taken on line %d", label, at)
	}
	entry := Cue{Label: label, Trigger: Standby, SrcLine: ps.line}
	switch len(fields) {
	case 4:
		if !strings.EqualFold(fields[2], "AFTER") {
			return ps.fail("CUE %s expects AFTER where it found %q", label, fields[2])
		}
		delay, err := ps.number(fields[3])
		if err != nil {
			return err
		}
		if delay < 0 {
			return ps.fail("cue %s cannot follow %.2f s after anything", label, delay)
		}
		if len(ps.show.Cues) == 0 {
			return ps.fail("cue %s is the first cue, it has nothing to follow", label)
		}
		entry.Trigger = OnCue
		entry.Ref = ps.show.Cues[len(ps.show.Cues)-1].Label
		entry.Delay = delay
	case 6:
		switch {
		case strings.EqualFold(fields[2], "ONCUE"):
			entry.Trigger = OnCue
		case strings.EqualFold(fields[2], "ONEND"):
			entry.Trigger = OnEnd
		default:
			return ps.fail("CUE %s expects ONCUE or ONEND where it found %q", label, fields[2])
		}
		if !strings.EqualFold(fields[4], "AFTER") {
			return ps.fail("CUE %s expects AFTER where it found %q", label, fields[4])
		}
		if _, ok := ps.labels[fields[3]]; !ok {
			return ps.fail("cue %s waits on cue %s, which is not in the stack yet", label, fields[3])
		}
		delay, err := ps.number(fields[5])
		if err != nil {
			return err
		}
		if delay < 0 {
			return ps.fail("cue %s cannot follow %.2f s after cue %s", label, delay, fields[3])
		}
		entry.Ref = fields[3]
		entry.Delay = delay
	}
	ps.labels[label] = ps.line
	ps.show.Cues = append(ps.show.Cues, entry)
	return nil
}

func (ps *parser) move(fields []string) error {
	// MOVE <id> TO <m> IN <s> | MOVE <id> TO <m> AT <v>
	if len(fields) != 6 || !strings.EqualFold(fields[2], "TO") {
		return ps.fail("MOVE needs a hoist, TO a height, and either IN a time or AT a speed")
	}
	if len(ps.show.Cues) == 0 {
		return ps.fail("MOVE %s comes before any cue", fields[1])
	}
	if err := ps.known(fields[1]); err != nil {
		return err
	}
	to, err := ps.number(fields[3])
	if err != nil {
		return err
	}
	value, err := ps.number(fields[5])
	if err != nil {
		return err
	}
	move := Move{Hoist: fields[1], To: to, SrcLine: ps.line}
	switch {
	case strings.EqualFold(fields[4], "IN"):
		if value <= 0 {
			return ps.fail("a move in %.2f s has no time to happen", value)
		}
		move.Seconds = value
	case strings.EqualFold(fields[4], "AT"):
		if value <= 0 {
			return ps.fail("a move at %.2f m/s never arrives", value)
		}
		move.Speed = value
	default:
		return ps.fail("MOVE expects IN or AT where it found %q", fields[4])
	}
	last := len(ps.show.Cues) - 1
	for _, existing := range ps.show.Cues[last].Moves {
		if existing.Hoist == move.Hoist {
			return ps.fail("cue %s moves %s twice", ps.show.Cues[last].Label, move.Hoist)
		}
	}
	ps.show.Cues[last].Moves = append(ps.show.Cues[last].Moves, move)
	return nil
}

func (ps *parser) known(id string) error {
	if _, ok := ps.hoists[id]; !ok {
		return ps.fail("%s is not a hoist this show hangs", id)
	}
	return nil
}

func (ps *parser) number(word string) (float64, error) {
	value, err := strconv.ParseFloat(word, 64)
	if err != nil {
		return 0, ps.fail("%q is not a number", word)
	}
	return value, nil
}

func (ps *parser) integer(word, what string) (int, error) {
	value, err := strconv.Atoi(word)
	if err != nil {
		return 0, ps.fail("%q is not a %s", word, what)
	}
	return value, nil
}
