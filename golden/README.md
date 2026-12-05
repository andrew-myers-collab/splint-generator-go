# Golden files

These files come from the original Python project `splint-generator`. The original ran on the
build machine (Python 3.14, Windows, no OpenSCAD). No expected value was written by hand.

- `inputs/`: the input files. The sample sets and the six planted-defect sets are copies of the
  original `samples/`. `WRIST-S.json` and `THUMB-L.json` hold the values of two original presets.
  The `edge_*.json` sets and the two box STL files are new synthetic inputs.
- `cases.json`: one entry per case: name, category, arguments, and the exit code of the original.
- `<name>.out`: the standard output of the original for that case.
- `presets_file.json`: the OpenSCAD parameter set file that the original writes.

Categories: `clean` (valid sets), `defect` (planted defects), `edge` (types, repr text, bounds,
float lengths, a closed tip at trim ratio 0.5), `error` (missing file, bad option values),
`mass` (STL volume and mass), `run` (preset summary without OpenSCAD).

The `run` outputs end with two lines about OpenSCAD. The port has no OpenSCAD step, so the test
skips these two lines and checks the port's own last line.

To make the files again (the script reads and runs the original and writes only in `golden/`):

```
python golden/make_golden.py <folder of the original splint-generator>
```
