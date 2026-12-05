package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type goldenCase struct {
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Args     []string `json:"args"`
	Exit     int      `json:"exit"`
}

// readText reads a file in text mode: CRLF becomes LF.
func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func goldenDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("golden")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func loadCases(t *testing.T, category string) []goldenCase {
	t.Helper()
	var all []goldenCase
	if err := json.Unmarshal([]byte(readText(t, filepath.Join(goldenDir(t), "cases.json"))), &all); err != nil {
		t.Fatal(err)
	}
	var out []goldenCase
	for _, c := range all {
		if c.Category == category {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no golden cases of category %q", category)
	}
	return out
}

func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// runGolden runs each case in golden/inputs and compares stdout and the exit code.
func runGolden(t *testing.T, category string) {
	dir := goldenDir(t)
	for _, c := range loadCases(t, category) {
		t.Run(c.Name, func(t *testing.T) {
			want := readText(t, filepath.Join(dir, c.Name+".out"))
			t.Chdir(filepath.Join(dir, "inputs"))
			code, got, _ := runCLI(c.Args...)
			if code != c.Exit {
				t.Errorf("exit code %d, want %d", code, c.Exit)
			}
			if got != want {
				t.Errorf("output differs\n--- got\n%s--- want\n%s", got, want)
			}
		})
	}
}

func TestGoldenClean(t *testing.T)  { runGolden(t, "clean") }
func TestGoldenDefect(t *testing.T) { runGolden(t, "defect") }
func TestGoldenEdge(t *testing.T)   { runGolden(t, "edge") }
func TestGoldenError(t *testing.T)  { runGolden(t, "error") }
func TestGoldenMass(t *testing.T)   { runGolden(t, "mass") }

// TestGoldenRun compares the preset summary. The two OpenSCAD lines of the
// original are not part of the port; the port prints its own last line.
func TestGoldenRun(t *testing.T) {
	dir := goldenDir(t)
	for _, c := range loadCases(t, "run") {
		t.Run(c.Name, func(t *testing.T) {
			var want []string
			for _, line := range strings.Split(readText(t, filepath.Join(dir, c.Name+".out")), "\n") {
				if !strings.HasPrefix(line, "OpenSCAD was not found") && !strings.HasPrefix(line, "Install OpenSCAD") {
					want = append(want, line)
				}
			}
			t.Chdir(t.TempDir())
			code, got, _ := runCLI(c.Args...)
			if code != c.Exit {
				t.Errorf("exit code %d, want %d", code, c.Exit)
			}
			lines := strings.Split(got, "\n")
			portLine := "This Go port has no OpenSCAD model. No PNG or STL was rendered."
			if len(lines) < 2 || lines[len(lines)-2] != portLine {
				t.Fatalf("last line is not the port line:\n%s", got)
			}
			gotLines := append(append([]string{}, lines[:len(lines)-2]...), "")
			if strings.Join(gotLines, "\n") != strings.Join(want, "\n") {
				t.Errorf("output differs\n--- got\n%s\n--- want\n%s", strings.Join(gotLines, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

func TestGoldenPresetsFile(t *testing.T) {
	want := readText(t, filepath.Join(goldenDir(t), "presets_file.json"))
	t.Chdir(t.TempDir())
	if code, out, _ := runCLI(); code != 0 {
		t.Fatalf("exit code %d\n%s", code, out)
	}
	if got := readText(t, filepath.FromSlash(presetPath)); got != want {
		t.Errorf("preset file differs\n--- got\n%s--- want\n%s", got, want)
	}
}
