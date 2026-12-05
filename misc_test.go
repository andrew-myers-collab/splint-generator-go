package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func presetSet(t *testing.T, name string, change map[string]any) Set {
	t.Helper()
	p := with(presetParams(t, name), change)
	if errs := validate(p); len(errs) > 0 {
		t.Fatalf("set is invalid: %v", errs)
	}
	return toSet(p)
}

func TestAllPresetsValid(t *testing.T) {
	if len(presets) != 6 {
		t.Fatalf("%d presets, want 6", len(presets))
	}
	for _, p := range presets {
		if errs := validate(p.Params); len(errs) > 0 {
			t.Errorf("%s: %v", p.Name, errs)
		}
	}
}

// TestEllipseWidthRoundTrip measures the perimeter of the ellipse as a polygon.
func TestEllipseWidthRoundTrip(t *testing.T) {
	for _, c := range []struct{ perim, k float64 }{{230, 0.75}, {160, 0.65}, {55, 0.90}, {200, 0.30}} {
		w := ellipseWidth(c.perim, c.k)
		a, b := w/2, c.k*w/2
		const n = 20000
		sum := 0.0
		px, py := a, 0.0
		for i := 1; i <= n; i++ {
			ang := 2 * math.Pi * float64(i) / n
			x, y := a*math.Cos(ang), b*math.Sin(ang)
			sum += math.Hypot(x-px, y-py)
			px, py = x, y
		}
		if math.Abs(sum-c.perim) > 0.1 {
			t.Errorf("perimeter %.3f, want %.1f (k %.2f)", sum, c.perim, c.k)
		}
	}
}

func TestSlotAndVentCenters(t *testing.T) {
	cases := []struct {
		name         string
		base         string
		change       map[string]any
		slots, vents []float64
	}{
		{"wrist two slots six vents", "WRIST-M", nil, []float64{22.5, 157.5}, []float64{25, 51, 77, 103, 129, 155}},
		{"three slots one vent", "WRIST-M", map[string]any{"strap_slot_count": intN(3), "vent_count": intN(1)},
			[]float64{22.5, 90, 157.5}, []float64{90}},
		{"finger one slot no vents", "FINGER-M", nil, []float64{35}, []float64{}},
		{"thumb L", "THUMB-L", nil, []float64{25, 85}, []float64{25, 55, 85}},
	}
	near := func(a, b []float64) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if math.Abs(a[i]-b[i]) > 1e-9 {
				return false
			}
		}
		return true
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := presetSet(t, c.base, c.change)
			if got := slotCenters(s); !near(got, c.slots) {
				t.Errorf("slots %v, want %v", got, c.slots)
			}
			if got := ventCenters(s); !near(got, c.vents) {
				t.Errorf("vents %v, want %v", got, c.vents)
			}
		})
	}
}

func TestMirrorForLeft(t *testing.T) {
	right := presetSet(t, "THUMB-M", nil)
	left := presetSet(t, "THUMB-M", map[string]any{"side": "left"})
	rl, rh := expectedBBox(right)
	ll, lh := expectedBBox(left)
	if ll[0] != -rh[0] || lh[0] != -rl[0] {
		t.Errorf("x not mirrored: right %v %v, left %v %v", rl, rh, ll, lh)
	}
	if ll[1] != rl[1] || ll[2] != rl[2] || lh[1] != rh[1] || lh[2] != rh[2] {
		t.Errorf("y or z changed: right %v %v, left %v %v", rl, rh, ll, lh)
	}
}

func TestTrimPlane(t *testing.T) {
	for _, c := range []struct{ b, ratio, want float64 }{{20, 0.5, 0}, {20, 0.7, 8}, {10, 0.55, 1}} {
		if got := trimZ(c.b, c.ratio); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("trimZ(%v, %v) = %v, want %v", c.b, c.ratio, got, c.want)
		}
	}
}

func TestPythonNumberText(t *testing.T) {
	cases := []struct {
		n    Number
		want string
	}{
		{floatN(3.0), "3.0"}, {floatN(0.55), "0.55"}, {floatN(1e16), "1e+16"}, {floatN(1e-5), "1e-05"},
		{floatN(1e-4), "0.0001"}, {floatN(math.Copysign(0, -1)), "-0.0"}, {floatN(math.Inf(1)), "inf"},
		{floatN(1234567890123456), "1234567890123456.0"}, {intN(80), "80"}, {Number{F: 0, Int: true, lit: "-0"}, "0"},
	}
	for _, c := range cases {
		if got := c.n.String(); got != c.want {
			t.Errorf("String(%v) = %q, want %q", c.n.F, got, c.want)
		}
	}
}

func TestPythonRepr(t *testing.T) {
	cases := []struct {
		v    any
		want string
	}{
		{nil, "None"}, {true, "True"}, {"up", "'up'"}, {"it's", `"it's"`},
		{[]any{intN(1), "a", false}, "[1, 'a', False]"}, {map[string]any{"x": intN(1)}, "{'x': 1}"},
	}
	for _, c := range cases {
		if got := pyRepr(c.v); got != c.want {
			t.Errorf("pyRepr(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}

func TestSTLReadAndVolume(t *testing.T) {
	dir := filepath.Join(goldenDir(t), "inputs")
	for _, name := range []string{"box_ascii.stl", "box_binary.stl"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			tris, err := readTriangles(data)
			if err != nil {
				t.Fatal(err)
			}
			if len(tris) != 12 {
				t.Errorf("%d triangles, want 12", len(tris))
			}
			if v := stlVolume(tris); math.Abs(v-23*11*7.5) > 1e-6 {
				t.Errorf("volume %v, want %v", v, 23*11*7.5)
			}
		})
	}
	// An 84-byte header with a count of 0 is a binary STL with no triangles.
	header := make([]byte, 84)
	binary.LittleEndian.PutUint32(header[80:], 0)
	if tris, err := readTriangles(header); err != nil || len(tris) != 0 {
		t.Errorf("empty binary STL: %d triangles, err %v", len(tris), err)
	}
}

func TestInputErrors(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	empty := write("empty.json", "")
	badJSON := write("bad.json", `{"splint_type": `)
	badValue := write("value.json", `{"splint_type": "wrist", "side": "right", "wall_thickness": "thick"}`)
	badSTL := write("bad.stl", "solid x\nvertex 1 2\nvertex 1 2 3\nvertex 1 2 3\nendsolid x\n")
	cases := []struct {
		name string
		args []string
		exit int
	}{
		{"missing file", []string{"--check", filepath.Join(dir, "none.json")}, 2},
		{"empty file", []string{"--check", empty}, 2},
		{"bad JSON", []string{"--check", badJSON}, 2},
		{"bad value", []string{"--check", badValue}, 1},
		{"wrong option", []string{"--colour", "red"}, 2},
		{"extra argument", []string{"--check", empty, "more"}, 2},
		{"bad material", []string{"--material", "WOOD"}, 2},
		{"density not a number", []string{"--density", "abc"}, 2},
		{"density zero", []string{"--density", "0"}, 2},
		{"unknown preset", []string{"--only", "NOPE"}, 2},
		{"demo with argument", []string{"demo", "x"}, 2},
		{"bad STL", []string{"--mass", badSTL}, 1},
		{"help", []string{"--help"}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if code, out, errOut := runCLI(c.args...); code != c.exit {
				t.Errorf("exit code %d, want %d\n%s%s", code, c.exit, out, errOut)
			}
		})
	}
}

func TestDemo(t *testing.T) {
	t.Chdir(t.TempDir()) // the demo must not need or write files
	code, out, _ := runCLI("demo")
	if code != 0 {
		t.Fatalf("demo exit code %d\n%s", code, out)
	}
	for _, want := range []string{banner, "valid finger set (left)", "proximal_width: 21.76",
		"  THUMB-L: wrist width 68.7 mm, thumb width 25.1 mm, expected envelope 142 x 165 x 30 mm"} {
		if !strings.Contains(out, want) {
			t.Errorf("demo output has no %q\n%s", want, out)
		}
	}
	if entries, _ := os.ReadDir("."); len(entries) != 0 {
		t.Errorf("demo wrote files: %v", entries)
	}
}
