// Package rig models the flying system of a theatre: the powered hoists that
// carry scenery, the line they hang on, how far and how fast each one may
// travel, how much it may carry, and which hoists are interlocked because they
// share air above the stage.
//
// Heights are metres above the stage floor. Line numbers run upstage from the
// proscenium, which is the order the fly floor reads them in.
package rig

import (
	"fmt"
	"sort"
	"strings"
)

// Hoist is one powered line set.
type Hoist struct {
	ID       string
	Line     int
	Low      float64 // lowest height the hoist may travel to, in metres
	High     float64 // highest height the hoist may travel to, in metres
	Speed    float64 // top speed in metres per second
	Accel    float64 // ramp rate in metres per second squared
	Capacity float64 // safe working load in kilograms
	Park     float64 // the height the hoist is parked at before and after a show
	Load     float64 // kilograms actually hung on it
	Payload  string  // what is hung on it
}

// Travel is how far the hoist may move between its limits.
func (h Hoist) Travel() float64 { return h.High - h.Low }

// Within reports whether a height is inside the hoist's limits.
func (h Hoist) Within(height float64) bool {
	return height >= h.Low-tolerance && height <= h.High+tolerance
}

// Spare is the load the hoist could still take.
func (h Hoist) Spare() float64 { return h.Capacity - h.Load }

const tolerance = 1e-6

// Zone is a set of hoists that share air above the stage and are therefore
// interlocked: only one of them may move at a time.
type Zone struct {
	Name    string
	Members []string
}

// Rig is a populated flying system.
type Rig struct {
	hoists    []Hoist
	byID      map[string]int
	byLine    map[int]string
	zones     map[string]*Zone
	zoneOf    map[string]string
	zoneOrder []string
}

// New returns an empty rig.
func New() *Rig {
	return &Rig{
		byID:   make(map[string]int),
		byLine: make(map[int]string),
		zones:  make(map[string]*Zone),
		zoneOf: make(map[string]string),
	}
}

// Add hangs a hoist on the rig.
func (r *Rig) Add(h Hoist) error {
	if h.ID == "" {
		return fmt.Errorf("a hoist needs a name")
	}
	if _, taken := r.byID[h.ID]; taken {
		return fmt.Errorf("hoist %s is already on the rig", h.ID)
	}
	if h.Line < 1 {
		return fmt.Errorf("hoist %s has line %d, lines are numbered from 1", h.ID, h.Line)
	}
	if other, taken := r.byLine[h.Line]; taken {
		return fmt.Errorf("line %d already carries %s, not %s", h.Line, other, h.ID)
	}
	if h.Low < 0 {
		return fmt.Errorf("hoist %s cannot travel below the stage floor", h.ID)
	}
	if h.High <= h.Low {
		return fmt.Errorf("hoist %s has an out height of %.2f m at or below its in height of %.2f m",
			h.ID, h.High, h.Low)
	}
	if h.Speed <= 0 {
		return fmt.Errorf("hoist %s has a top speed of %.2f m/s", h.ID, h.Speed)
	}
	if h.Accel <= 0 {
		return fmt.Errorf("hoist %s has a ramp rate of %.2f m/s2", h.ID, h.Accel)
	}
	if h.Capacity <= 0 {
		return fmt.Errorf("hoist %s has a safe working load of %.0f kg", h.ID, h.Capacity)
	}
	if h.Park == 0 {
		h.Park = h.High
	}
	if !h.Within(h.Park) {
		return fmt.Errorf("hoist %s parks at %.2f m, outside its %.2f to %.2f m travel",
			h.ID, h.Park, h.Low, h.High)
	}
	r.hoists = append(r.hoists, h)
	r.byID[h.ID] = len(r.hoists) - 1
	r.byLine[h.Line] = h.ID
	return nil
}

// Hoist looks a hoist up by name.
func (r *Rig) Hoist(id string) (Hoist, bool) {
	index, ok := r.byID[id]
	if !ok {
		return Hoist{}, false
	}
	return r.hoists[index], true
}

// Has reports whether the rig carries a hoist of that name.
func (r *Rig) Has(id string) bool {
	_, ok := r.byID[id]
	return ok
}

// Count is how many hoists the rig carries.
func (r *Rig) Count() int { return len(r.hoists) }

// Hoists lists the hoists in line order, which is how the fly floor reads them.
// The list belongs to the caller: the rig keeps its own order and its own name
// and line lookups, so a caller may sort or trim what it is given.
func (r *Rig) Hoists() []Hoist {
	out := make([]Hoist, len(r.hoists))
	copy(out, r.hoists)
	sort.Slice(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

// OnLine looks a hoist up by line number.
func (r *Rig) OnLine(line int) (Hoist, bool) {
	id, ok := r.byLine[line]
	if !ok {
		return Hoist{}, false
	}
	return r.Hoist(id)
}

// Hang records what is hung on a hoist.
func (r *Rig) Hang(id string, kilograms float64, payload string) error {
	index, ok := r.byID[id]
	if !ok {
		return fmt.Errorf("no hoist called %s is on the rig", id)
	}
	if kilograms < 0 {
		return fmt.Errorf("hoist %s cannot carry %.0f kg", id, kilograms)
	}
	r.hoists[index].Load = kilograms
	r.hoists[index].Payload = payload
	return nil
}

// SetPark records the height a hoist is parked at.
func (r *Rig) SetPark(id string, height float64) error {
	index, ok := r.byID[id]
	if !ok {
		return fmt.Errorf("no hoist called %s is on the rig", id)
	}
	if !r.hoists[index].Within(height) {
		return fmt.Errorf("hoist %s cannot park at %.2f m, its travel is %.2f to %.2f m",
			id, height, r.hoists[index].Low, r.hoists[index].High)
	}
	r.hoists[index].Park = height
	return nil
}

// Interlock puts a set of hoists into a named zone. Hoists in one zone share air
// above the stage, so only one of them may move at a time.
func (r *Rig) Interlock(name string, ids []string) error {
	if name == "" {
		return fmt.Errorf("an interlock zone needs a name")
	}
	if len(ids) < 2 {
		return fmt.Errorf("zone %s interlocks %d hoists, a zone needs at least 2", name, len(ids))
	}
	for _, id := range ids {
		if !r.Has(id) {
			return fmt.Errorf("zone %s names %s, which is not on the rig", name, id)
		}
		if other, taken := r.zoneOf[id]; taken && other != name {
			return fmt.Errorf("hoist %s is already interlocked in zone %s", id, other)
		}
	}
	zone, ok := r.zones[name]
	if !ok {
		zone = &Zone{Name: name}
		r.zones[name] = zone
		r.zoneOrder = append(r.zoneOrder, name)
	}
	for _, id := range ids {
		if r.zoneOf[id] == name {
			continue
		}
		zone.Members = append(zone.Members, id)
		r.zoneOf[id] = name
	}
	sort.Strings(zone.Members)
	return nil
}

// ZoneOf returns the interlock zone a hoist belongs to, or nil when the hoist is
// not interlocked with anything.
func (r *Rig) ZoneOf(id string) *Zone {
	name, ok := r.zoneOf[id]
	if !ok {
		return nil
	}
	return r.zones[name]
}

// Zones lists the interlock zones in the order they were declared.
func (r *Rig) Zones() []Zone {
	out := make([]Zone, 0, len(r.zoneOrder))
	for _, name := range r.zoneOrder {
		zone := r.zones[name]
		members := make([]string, len(zone.Members))
		copy(members, zone.Members)
		out = append(out, Zone{Name: zone.Name, Members: members})
	}
	return out
}

// Unzoned lists the hoists that are not interlocked with anything, in line
// order.
func (r *Rig) Unzoned() []string {
	var out []string
	for _, h := range r.Hoists() {
		if _, ok := r.zoneOf[h.ID]; !ok {
			out = append(out, h.ID)
		}
	}
	return out
}

// Load is the total weight hanging on the rig.
func (r *Rig) Load() float64 {
	total := 0.0
	for _, h := range r.hoists {
		total += h.Load
	}
	return total
}

// Lines lists the line numbers that carry a hoist, in order.
func (r *Rig) Lines() []int {
	out := make([]int, 0, len(r.byLine))
	for line := range r.byLine {
		out = append(out, line)
	}
	sort.Ints(out)
	return out
}

// Plot draws the hanging plot the way it is posted on the fly floor: line by
// line, reading off whatever hangs on each one.
func (r *Rig) Plot() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-4s %-8s %-16s %8s %8s %8s %8s %8s %s\n",
		"line", "hoist", "payload", "in(m)", "out(m)", "park(m)", "load(kg)", "swl(kg)", "zone")
	for _, line := range r.Lines() {
		h, ok := r.OnLine(line)
		if !ok {
			continue
		}
		zone := "-"
		if z := r.ZoneOf(h.ID); z != nil {
			zone = z.Name
		}
		payload := h.Payload
		if payload == "" {
			payload = "-"
		}
		fmt.Fprintf(&b, "%-4d %-8s %-16s %8.2f %8.2f %8.2f %8.0f %8.0f %s\n",
			line, h.ID, payload, h.Low, h.High, h.Park, h.Load, h.Capacity, zone)
	}
	fmt.Fprintf(&b, "%d hoists, %.0f kg hanging, %d interlock zones\n",
		len(r.hoists), r.Load(), len(r.zoneOrder))
	return b.String()
}
