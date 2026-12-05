package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// defaults gives the default parameter set of one splint type.
func defaults(t string) map[string]any {
	p := map[string]any{
		"splint_type": t, "side": "right", "wall_thickness": floatN(3.0), "clearance": intN(2),
		"trim_ratio": floatN(0.55), "strap_slot_count": intN(2), "strap_slot_width": intN(25),
		"strap_slot_height": intN(4),
	}
	var extra map[string]any
	switch t {
	case "wrist":
		extra = map[string]any{"vent_count": intN(6), "vent_diameter": intN(6), "forearm_length": intN(180),
			"forearm_circumference": intN(230), "wrist_circumference": intN(160), "palm_width": intN(80),
			"palm_length": intN(60), "wrist_extension_angle": intN(15)}
	case "finger":
		extra = map[string]any{"finger_length": intN(70), "finger_circ_proximal": intN(65),
			"finger_circ_distal": intN(55), "tip_closed": false}
	case "thumb":
		extra = map[string]any{"vent_count": intN(2), "vent_diameter": intN(6), "wrist_circumference": intN(160),
			"thumb_length": intN(60), "thumb_circumference": intN(65), "thumb_abduction_angle": intN(40),
			"thumb_forearm_length": intN(90)}
	}
	return with(p, extra)
}

// with returns a copy of base with the changes applied.
func with(base, changes map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range changes {
		out[k] = v
	}
	return out
}

type preset struct {
	Name   string
	Params map[string]any
}

// presets are six synthetic sets. They are not taken from any person.
var presets = []preset{
	{"WRIST-S", with(defaults("wrist"), map[string]any{"wall_thickness": floatN(2.5), "clearance": floatN(1.5),
		"trim_ratio": floatN(0.6), "strap_slot_width": intN(20), "vent_count": intN(4), "vent_diameter": intN(5),
		"forearm_length": intN(150), "forearm_circumference": intN(200), "wrist_circumference": intN(140),
		"palm_width": intN(70), "palm_length": intN(50), "wrist_extension_angle": intN(10)})},
	{"WRIST-M", defaults("wrist")},
	{"FINGER-M", with(defaults("finger"), map[string]any{"side": "left", "wall_thickness": floatN(2.0),
		"clearance": intN(1), "strap_slot_count": intN(1), "strap_slot_width": intN(12), "strap_slot_height": intN(3)})},
	{"FINGER-TIP", with(defaults("finger"), map[string]any{"wall_thickness": floatN(2.0), "clearance": intN(1),
		"trim_ratio": floatN(0.6), "strap_slot_count": intN(1), "strap_slot_width": intN(10),
		"strap_slot_height": intN(3), "finger_length": intN(50), "finger_circ_proximal": intN(55),
		"finger_circ_distal": intN(48), "tip_closed": true})},
	{"THUMB-M", defaults("thumb")},
	{"THUMB-L", with(defaults("thumb"), map[string]any{"side": "left", "wall_thickness": floatN(3.5),
		"strap_slot_width": intN(30), "vent_count": intN(3), "wrist_circumference": intN(180),
		"thumb_length": intN(70), "thumb_circumference": intN(75), "thumb_abduction_angle": intN(55),
		"thumb_forearm_length": intN(110)})},
}

func presetNames() []string {
	names := make([]string, len(presets))
	for i, p := range presets {
		names[i] = p.Name
	}
	return names
}

func findPreset(name string) (preset, bool) {
	for _, p := range presets {
		if p.Name == name {
			return p, true
		}
	}
	return preset{}, false
}

// scadValue formats a value as a string for the OpenSCAD parameter set file.
func scadValue(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "true"
		}
		return "false"
	case Number:
		return x.String()
	}
	return fmt.Sprint(v)
}

func quoteJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// presetFileText builds the OpenSCAD parameter set file. Key order follows
// the parameter table, as in the original file.
func presetFileText(list []preset) (string, error) {
	var b strings.Builder
	b.WriteString("{\n  \"fileFormatVersion\": \"1\",\n  \"parameterSets\": {\n")
	for i, p := range list {
		if errs := validate(p.Params); len(errs) > 0 {
			return "", fmt.Errorf("preset %s is invalid: %v", p.Name, errs)
		}
		keys := append(append([]string{}, commonKeys...), typeKeys[p.Params["splint_type"].(string)]...)
		fmt.Fprintf(&b, "    %s: {\n", quoteJSON(p.Name))
		for j, k := range keys {
			sep := ","
			if j == len(keys)-1 {
				sep = ""
			}
			fmt.Fprintf(&b, "      %s: %s%s\n", quoteJSON(k), quoteJSON(scadValue(p.Params[k])), sep)
		}
		if i == len(list)-1 {
			b.WriteString("    }\n")
		} else {
			b.WriteString("    },\n")
		}
	}
	b.WriteString("  }\n}\n")
	return b.String(), nil
}

// writePresets validates all presets and writes the parameter set file.
func writePresets(path string) error {
	text, err := presetFileText(presets)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text), 0o644)
}

// summary gives one line with the main widths and the expected envelope.
func summary(name string, s Set) string {
	d := derive(s)
	var parts []string
	for _, w := range d.Widths {
		if w.Name != "palm" {
			parts = append(parts, fmt.Sprintf("%s width %.1f mm", w.Name, w.W.F))
		}
	}
	size := fmt.Sprintf("%.0f x %.0f x %.0f", d.Envelope[0], d.Envelope[1], d.Envelope[2])
	return fmt.Sprintf("  %s: %s, expected envelope %s mm", name, strings.Join(parts, ", "), size)
}
