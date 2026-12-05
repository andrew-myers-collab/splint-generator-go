# splint-generator-go

[![ci](https://github.com/andrew-myers-collab/splint-generator-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/splint-generator-go/actions/workflows/ci.yml)

> **Demonstration only. This is not a medical device. Do not use it for patient care, fitting, or fabrication.**

A Go port of the Python project `splint-generator`. It keeps the same rules, rule IDs, formulas,
rounding, report text, and exit codes, so that a reader can compare the two implementations.

## Problem

Parametric orthosis demos usually show one body region, so the method is hard to compare across
shapes. The original project uses one structure (validate, write a preset file, render, check the
render) to make demonstration shells for a wrist, a finger, and a thumb from a few synthetic
measurements. This port gives the calculation part of that tool in Go: it validates a parameter
set against rules VAL001 to VAL017, computes the derived values and the expected bounding box of
the shell, writes the OpenSCAD parameter set file for the six presets, and estimates the mass of
an STL file. It is for engineering students, makers, and reviewers who study parametric CAD.

## Quick start

Go 1.24 or later. Standard library only. No packages to install.

```
go run . demo                                     # check the sample set, print the preset summary
go run . --check samples/FINGER-M.json            # validate one set, print derived values
go run .                                          # write presets/splint_presets.json, print the summary
go run . --only THUMB-L                           # summary of one preset
go run . --mass golden/inputs/box_binary.stl --material PETG
go test ./...                                     # 30 tests with 84 subtests, golden files included
```

Exit codes (same as the original): 0 = valid, or done; 1 = a validation check failed (or the STL
cannot be read); 2 = usage error or missing file.

## Sample output

`go run . demo`:

```
Demo splint generator. DEMONSTRATION ONLY - not a medical device, not for patient use.
samples/FINGER-M.json: valid finger set (left)
  proximal_width: 21.76
  distal_width: 18.42
  main_length: 70
  smallest_ring_width: 20.42
  trim_plane_proximal: 1.08
  slot_centers: [35.00]
  slot_z: [-5.00]
  vent_centers: []
  bbox_min: [-13.88, 0.00, -12.79]
  bbox_max: [13.88, 70.00, 1.08]
  envelope: [27.76, 70.00, 13.87]
Presets (6 synthetic, all valid):
  WRIST-S: wrist width 53.4 mm, forearm width 72.4 mm, expected envelope 80 x 202 x 42 mm
  WRIST-M: wrist width 61.0 mm, forearm width 83.2 mm, expected envelope 93 x 242 x 53 mm
  FINGER-M: proximal width 21.8 mm, distal width 18.4 mm, expected envelope 28 x 70 x 14 mm
  FINGER-TIP: proximal width 18.4 mm, distal width 16.1 mm, expected envelope 24 x 61 x 13 mm
  THUMB-M: wrist width 61.0 mm, thumb width 21.8 mm, expected envelope 117 x 146 x 27 mm
  THUMB-L: wrist width 68.7 mm, thumb width 25.1 mm, expected envelope 142 x 165 x 30 mm
```

`--check` on an invalid set (exit code 1):

```
samples/invalid/VAL015_vents_overlap.json: 1 error(s)
  VAL015: vents overlap: pitch 11.8 < vent_diameter + 5
```

## Rules

Range checks run first. Cross checks run only when all range checks pass. L is the main section
length: forearm_length (wrist), finger_length (finger), thumb_forearm_length (thumb).

| ID | Rule |
|---|---|
| VAL001 | Unknown key, or a key of another splint_type |
| VAL002 | Missing key |
| VAL003 | Not a number (bool and string included), or not a whole number for an integer key |
| VAL004 | Outside the range, or wall_thickness not on the 0.5 step |
| VAL005 | Choice not allowed (splint_type, side, tip_closed must be a JSON boolean) |
| VAL010 | Wrist: forearm_circumference < wrist_circumference + 10 |
| VAL011 | Finger: finger_circ_distal > finger_circ_proximal |
| VAL012 | 4 x wall_thickness > the smallest ring width (the shell would close on itself) |
| VAL013 | Strap slots do not fit: n x (w + 10) + 10 > L |
| VAL014 | Finger and thumb: strap_slot_width > 0.6 x L |
| VAL015 | Vents overlap: (L - 50) / (vent_count - 1) < vent_diameter + 5 |
| VAL016 | vent_diameter > 0.4 x the smallest ring width |
| VAL017 | Wrist: palm ring width < wrist ring width - 40 (unreal taper) |

The parameter table, the presets, and the geometry formulas are the same as in the original
README: ellipse width from circumference (Ramanujan, solved for width), inner ring semi-axes with
clearance, trim plane `z = -b + trim_ratio x 2b`, strap slot pitch, vent spacing, the expected
bounding box from four extreme points per ring, and mass = signed tetrahedron volume / 1000 x
density (PP 0.90, PA12 1.01, PLA 1.24, PETG 1.27 g/cm3, or `--density`).

## Design notes

- One `package main` in five files: `params.go` (parameter table, JSON values, validation),
  `geometry.go` (rings, sections, bounding box, derived values), `presets.go` (presets, preset
  file, summary), `stl.go` (STL reader, volume), `cli.go` (commands and exit codes).
- The report text must match the Python text. A `Number` type keeps the difference between `80`
  and `80.0` from the input file, and `pyFloat` / `pyRepr` print values as Python `str()` and
  `repr()` do (for example `1e-05`, `-0.0`, `'up'`, `None`).
- Floating-point steps follow the same order of operations as the original. Explicit `float64()`
  conversions stop the compiler from fusing a multiply and an add (FMA), so the numbers are the
  same on amd64 and arm64.
- `run(args, stdout, stderr)` returns the exit code, so tests call the command line in process.
- The tests are table-driven: golden cases (7 test groups over 26 cases from the original), one
  test per rule ID (fires and does not fire), input errors with their exit codes, and the demo.
- `golden/make_golden.py` made the golden files from the original. See `golden/README.md`.

## Differences from the original

- No OpenSCAD model (`splint_shell.scad`), no STL or PNG rendering, no render bounding-box check
  against an STL, no PNG check, no search for the OpenSCAD program, and no preview images. The
  default command prints `This Go port has no OpenSCAD model. No PNG or STL was rendered.` in
  place of the two OpenSCAD lines of the original. For this reason the default command cannot
  give exit code 1 from a failed render check.
- New command `demo` (a port requirement): it checks the embedded sample set and prints the
  preset summary. It writes no file.
- The default command writes `presets/splint_presets.json` in the working directory, not next to
  the program.
- Option parsing uses the Go `flag` package. Unique prefixes of option names (for example
  `--chec`) are not accepted; a single dash (`-check`) is. The usage and error text on stderr is
  different; the exit code is the same (2).
- The message text for a file that is not valid JSON comes from the Go JSON decoder. The exit
  code is the same (2).
- `NaN` and `Infinity` in an input file: Python reads them as numbers and gives VAL003. Go
  rejects them as invalid JSON (exit code 2).
- A JSON object as a value: VAL003 prints its keys in sorted order (Go maps have no key order).
- A whole-number float for an integer key (for example `"strap_slot_count": 2.0`): the original
  stops with a Python `TypeError` (exit code 1). The port uses the value as 2 and continues.
- An STL file with a bad vertex line: the original stops with a Python traceback (exit code 1).
  The port prints one line and gives exit code 1.
- No rule of the original was left out.

## Limits

- Demonstration values only. No fitting advice, padding, hinges, thermoforming, or scan input.
- An ellipse is a coarse model of a limb section. The palm ring is a flat ellipse.
- VAL017 cannot fire inside the published ranges (palm_width 60 or more, wrist width 84 mm or less).
  The rule is kept and a test reaches it with a wider palm range.
- Validation does not check that a very low strap slot stays above the floor. The presets keep it there.
- Go `math.Sin` and `math.Cos` can differ from the C library in the last bit. The reports round to
  0.01 mm or more, so the golden files match; a value exactly on a rounding edge can still differ.

## Data

All data is synthetic. The presets and sample sets are invented numbers, not taken from any person.

## License

MIT. Copyright (c) 2026 Andrew Myers. See `LICENSE`.
