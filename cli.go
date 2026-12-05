package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const banner = "Demo splint generator. DEMONSTRATION ONLY - not a medical device, not for patient use."

// presetPath is the parameter set file, relative to the working directory.
const presetPath = "presets/splint_presets.json"

//go:embed samples/FINGER-M.json
var demoSample []byte

// run is the command line. It returns the exit code:
// 0 = valid / done, 1 = validation failed, 2 = usage error or missing file.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "demo" {
		if len(args) > 1 {
			fmt.Fprintln(stderr, "usage: splint-generator-go demo (no more arguments)")
			return 2
		}
		return runDemo(stdout)
	}

	fs := flag.NewFlagSet("splint-generator-go", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.String("check", "", "validate one parameter set (FILE.json) and print derived values")
	mass := fs.String("mass", "", "print volume and mass of one STL file")
	material := fs.String("material", "PP", "material for the mass estimate: PA12, PETG, PLA, PP")
	densityText := fs.String("density", "", "density in g/cm3; overrides --material")
	only := fs.String("only", "", "summarize one preset only")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: splint-generator-go [demo] [--check FILE.json] [--mass STL] "+
			"[--material NAME] [--density G_CM3] [--only NAME]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "error: unrecognized arguments: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}
	if _, ok := materials[*material]; !ok {
		names := make([]string, 0, len(materials))
		for k := range materials {
			names = append(names, k)
		}
		sort.Strings(names)
		fmt.Fprintf(stderr, "error: argument --material: invalid choice: %s (choose from %s)\n",
			pyStrRepr(*material), strings.Join(names, ", "))
		return 2
	}

	matName, density := *material, materials[*material]
	if set["density"] {
		v, err := strconv.ParseFloat(*densityText, 64)
		if errors.Is(err, strconv.ErrSyntax) {
			fmt.Fprintf(stderr, "error: argument --density: invalid float value: %s\n", pyStrRepr(*densityText))
			return 2
		}
		if math.IsInf(v, 0) || math.IsNaN(v) || v <= 0 {
			fmt.Fprintln(stdout, "--density must be a positive number")
			return 2
		}
		matName, density = "custom", v
	}
	if set["only"] {
		if _, ok := findPreset(*only); !ok {
			fmt.Fprintf(stdout, "Unknown preset %s. Choose from: %s\n", *only, strings.Join(presetNames(), ", "))
			return 2
		}
	}

	fmt.Fprintln(stdout, banner)
	switch {
	case *check != "":
		return cmdCheck(stdout, *check)
	case *mass != "":
		return cmdMass(stdout, *mass, matName, density)
	}
	return cmdPresets(stdout, *only)
}

// isFile reports whether path names a regular file.
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func cmdCheck(w io.Writer, path string) int {
	shown := filepath.Clean(path)
	if !isFile(path) {
		fmt.Fprintf(w, "No such file: %s\n", shown)
		return 2
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(w, "No such file: %s\n", shown)
		return 2
	}
	return checkData(w, shown, data)
}

// checkData validates one JSON parameter set and prints the result.
func checkData(w io.Writer, shown string, data []byte) int {
	raw, err := decodeJSON(data)
	if err != nil {
		fmt.Fprintf(w, "%s: not valid JSON (%v)\n", shown, err)
		return 2
	}
	if errs := validate(raw); len(errs) > 0 {
		fmt.Fprintf(w, "%s: %d error(s)\n", shown, len(errs))
		for _, e := range errs {
			fmt.Fprintf(w, "  %s\n", e)
		}
		return 1
	}
	s := toSet(raw.(map[string]any))
	fmt.Fprintf(w, "%s: valid %s set (%s)\n", shown, s.Type, s.Side)
	for _, line := range derive(s).Lines() {
		fmt.Fprintf(w, "  %s\n", line)
	}
	return 0
}

func cmdMass(w io.Writer, path, material string, density float64) int {
	if !isFile(path) {
		fmt.Fprintf(w, "No such file: %s\n", path)
		return 2
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(w, "No such file: %s\n", path)
		return 2
	}
	tris, err := readTriangles(data)
	if err != nil {
		fmt.Fprintf(w, "%s: %v\n", path, err)
		return 1
	}
	cm3 := stlVolume(tris) / 1000.0
	fmt.Fprintf(w, "%s: %d triangles, volume %.1f cm3, mass %.0f g (%s, %.2f g/cm3)\n",
		path, len(tris), cm3, cm3*density, material, density)
	return 0
}

// cmdPresets writes the parameter set file and prints one summary line per preset.
func cmdPresets(w io.Writer, only string) int {
	if err := writePresets(presetPath); err != nil {
		fmt.Fprintf(w, "Could not write %s: %v\n", presetPath, err)
		return 1
	}
	fmt.Fprintf(w, "Wrote %s (%d synthetic presets, all valid)\n", presetPath, len(presets))
	for _, p := range presets {
		if only == "" || p.Name == only {
			fmt.Fprintln(w, summary(p.Name, toSet(p.Params)))
		}
	}
	fmt.Fprintln(w, "This Go port has no OpenSCAD model. No PNG or STL was rendered.")
	return 0
}

// runDemo checks the sample set and prints the preset summary. It writes no file.
func runDemo(w io.Writer) int {
	fmt.Fprintln(w, banner)
	code := checkData(w, filepath.Clean("samples/FINGER-M.json"), demoSample)
	fmt.Fprintf(w, "Presets (%d synthetic, all valid):\n", len(presets))
	for _, p := range presets {
		fmt.Fprintln(w, summary(p.Name, toSet(p.Params)))
	}
	return code
}
