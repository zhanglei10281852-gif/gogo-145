# batten

`batten` compiles the automation scripts that fly scenery in a theatre.

A flying cue script says what should happen in the language a stage manager
uses: hang a lighting bar on line 4, a cloth on line 12, then on cue 20 take the
bar in to six metres over ten seconds. The flying system does not understand any
of that. It runs a step table: hoist LX1, start at 16.00 s, ramp for 1.13 s,
cruise at 0.676 m/s, ramp down, stop at 6.00 m. `batten` is the compiler between
the two, and the checker that catches the cues nobody should be standing under.

Everything is the Go standard library. There is no network access, no database
and no external tooling.

## Why a compiler and not a spreadsheet

The interesting part is not the translation, it is the machinery:

- A hoist ramps up at a fixed rate, may run at its top speed and ramps down
  again, so a move is a trapezoid. A move too short to reach that speed is a
  triangle instead, and it finishes sooner than the trapezoid would suggest.
- A distance and a time together fix the peak speed the hoist must reach. Ten
  metres in eight seconds at 0.6 m/s² is not slow, it is impossible.
- A cue with no trigger of its own is a standby, taken when the cue before it has
  finished. A cue is therefore as long as its longest move, not its first one.
- Hoists that share air above the stage are interlocked: only one of them may
  move at a time, whatever the cue sheet says.
- Bars have a safe working load, hoists have travel limits, and everything is
  supposed to end the show back at its park height.

## The script language

Line oriented, `#` starts a comment, keywords are case insensitive.

| Statement                                                                              | Meaning                                              |
| -------------------------------------------------------------------------------------- | ---------------------------------------------------- |
| `HOIST <id> LINE <n> LOW <m> HIGH <m> SPEED <m/s> ACCEL <m/s2> CAPACITY <kg> PARK <m>` | hang a powered line set                              |
| `LOAD <id> <kg> AS <what>`                                                             | record what is hung on it                            |
| `PARK <id> <m>`                                                                        | change where it sits before and after the show       |
| `ZONE <name> <id> <id> ...`                                                            | interlock hoists that share air                      |
| `CUE <label>`                                                                          | a standby, taken when the cue before it has finished |
| `CUE <label> AFTER <s>`                                                                | autofollow the cue before it                         |
| `CUE <label> ONCUE <ref> AFTER <s>`                                                    | count from another cue being taken                   |
| `CUE <label> ONEND <ref> AFTER <s>`                                                    | count from another cue finishing                     |
| `MOVE <id> TO <m> IN <s>`                                                              | move in a time                                       |
| `MOVE <id> TO <m> AT <m/s>`                                                            | move at a speed                                      |

Heights are metres above the stage floor. Line numbers run upstage, which is the
order the fly floor reads them in.

## Commands

```
batten shows                       list the example cue scripts
batten source   -show flyout       print the cue script
batten plot     -show flyout       draw the hanging plot
batten cues     -show flyout       the cue sheet the operator calls from
batten timeline -show flyout       every move against the show clock
batten report   -show flyout       what each hoist is asked to do
batten steps    -show flyout       the step table for the flying system
batten trace    -show flyout       where every hoist is through the show
batten profile  -show creep -hoist LX1
batten check    -show heavy        everything that would stop the show
```

Any command takes `-file <path>` instead of `-show <name>`.

Exit codes: `0` the command ran and found nothing wrong, `1` the script could not
be read, hung or compiled, `2` the command ran but the safety rules found
something.

## Example

```
$ batten cues -show flyout
flyout: 4 cues, 4 moves, 53.00 s
cue      trigger   waits on   start(s)   end(s)   run(s) moves
10       standby   -              0.00    16.00    16.00 CL1 12.00->2.00
20       standby   -             16.00    26.00    10.00 LX1 12.00->6.00
30       onend     20+1.0        27.00    43.00    16.00 CL1 2.00->12.00
40       standby   -             43.00    53.00    10.00 LX1 6.00->12.00
```

```
$ batten check -show heavy
2 hoists, 2 cues, 2 moves, 25.00 s, verdict fault
1 faults, 0 notes, rules load
  fault  load       TR1 carries 780 kg on a 600 kg safe working load
```

## Layout

```
cmd/batten/        process entry point
internal/rig/      hoists, travel limits, loads and interlock zones
internal/motion/   trapezoid and triangle speed profiles
internal/cue/      the cue script parser
internal/plan/     the compiler: triggers, the show clock, where everything ends
internal/safety/   the rules a show is judged against
internal/sheet/    cue sheet, timeline, step table and reports
internal/cli/      command dispatch and the example shows
```

## Building and testing

```
go build ./...
go test -timeout=120s -count=1 ./...
docker build -t batten .
docker run --rm batten check -show deadhang
```
