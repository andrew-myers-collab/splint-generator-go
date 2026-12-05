package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Number is a JSON number. Int records whether the original text was an
// integer, because the reports print 80 and 80.0 differently.
type Number struct {
	F   float64
	Int bool
	lit string // integer text from the input file, if any
}

func intN(n int) Number       { return Number{F: float64(n), Int: true} }
func floatN(x float64) Number { return Number{F: x} }

// String formats the number as Python str() does.
func (n Number) String() string {
	if !n.Int {
		return pyFloat(n.F)
	}
	if n.lit != "" {
		if i, err := strconv.ParseInt(n.lit, 10, 64); err == nil {
			return strconv.FormatInt(i, 10)
		}
		return n.lit
	}
	return strconv.FormatInt(int64(n.F), 10)
}

// pyFloat formats a float as Python repr(): shortest digits, ".0" on whole
// numbers, exponent form below 1e-4 and from 1e16.
func pyFloat(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	case math.IsNaN(f):
		return "nan"
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(s[strings.IndexByte(s, 'e')+1:])
	if exp < -4 || exp >= 16 {
		return s
	}
	s = strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// pyRepr formats a decoded JSON value as Python repr() does.
func pyRepr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return pyStrRepr(x)
	case Number:
		return x.String()
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = pyRepr(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // Go maps lose key order; sort for a stable text
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = pyStrRepr(k) + ": " + pyRepr(x[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

func pyStrRepr(s string) string {
	quote := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		quote = `"`
	}
	var b strings.Builder
	b.WriteString(quote)
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case string(r) == quote:
			b.WriteString(`\` + quote)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteString(quote)
	return b.String()
}

// decodeJSON parses one JSON document. Numbers become Number values.
func decodeJSON(data []byte) (any, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("the file is not UTF-8 text")
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("extra data after the JSON value")
	}
	return convertNumbers(v), nil
}

func convertNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		s := string(x)
		f, _ := strconv.ParseFloat(s, 64) // a range error gives +-Inf, as Python float() does
		if strings.ContainsAny(s, ".eE") {
			return Number{F: f}
		}
		return Number{F: f, Int: true, lit: s}
	case []any:
		for i := range x {
			x[i] = convertNumbers(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = convertNumbers(x[k])
		}
	}
	return v
}

// ---------------------------------------------------------------- parameter table

var types = []string{"wrist", "finger", "thumb"}

type kind int

const (
	kNum  kind = iota
	kInt       // whole number
	kHalf      // step 0.5
)

type limits struct {
	lo, hi Number
	kind   kind
}

func rangeI(lo, hi int, k kind) limits     { return limits{intN(lo), intN(hi), k} }
func rangeF(lo, hi float64, k kind) limits { return limits{floatN(lo), floatN(hi), k} }
func (l limits) contains(v float64) bool   { return l.lo.F <= v && v <= l.hi.F }
func (l limits) String() string            { return l.lo.String() + ".." + l.hi.String() }

var ranges = map[string]limits{
	"wall_thickness":        rangeF(2.0, 5.0, kHalf),
	"clearance":             rangeI(0, 6, kNum),
	"trim_ratio":            rangeF(0.50, 0.70, kNum),
	"strap_slot_count":      rangeI(0, 4, kInt),
	"strap_slot_width":      rangeI(10, 40, kNum),
	"strap_slot_height":     rangeI(3, 6, kNum),
	"vent_count":            rangeI(0, 12, kInt),
	"vent_diameter":         rangeI(4, 10, kNum),
	"forearm_length":        rangeI(120, 260, kNum),
	"forearm_circumference": rangeI(160, 320, kNum),
	"wrist_circumference":   rangeI(120, 220, kNum),
	"palm_width":            rangeI(60, 110, kNum),
	"palm_length":           rangeI(40, 90, kNum),
	"wrist_extension_angle": rangeI(0, 30, kNum),
	"finger_length":         rangeI(30, 110, kNum),
	"finger_circ_proximal":  rangeI(40, 90, kNum),
	"finger_circ_distal":    rangeI(35, 80, kNum),
	"thumb_length":          rangeI(40, 90, kNum),
	"thumb_circumference":   rangeI(45, 90, kNum),
	"thumb_abduction_angle": rangeI(20, 60, kNum),
	"thumb_forearm_length":  rangeI(40, 120, kNum),
}

var choiceText = map[string]string{
	"splint_type": "wrist, finger, thumb",
	"side":        "right, left",
	"tip_closed":  "True, False",
}

var commonKeys = []string{"splint_type", "side", "wall_thickness", "clearance", "trim_ratio",
	"strap_slot_count", "strap_slot_width", "strap_slot_height"}

var typeKeys = map[string][]string{
	"wrist": {"vent_count", "vent_diameter", "forearm_length", "forearm_circumference",
		"wrist_circumference", "palm_width", "palm_length", "wrist_extension_angle"},
	"finger": {"finger_length", "finger_circ_proximal", "finger_circ_distal", "tip_closed"},
	"thumb": {"vent_count", "vent_diameter", "wrist_circumference", "thumb_length",
		"thumb_circumference", "thumb_abduction_angle", "thumb_forearm_length"},
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func isAnyKey(name string) bool {
	if contains(commonKeys, name) {
		return true
	}
	for _, keys := range typeKeys {
		if contains(keys, name) {
			return true
		}
	}
	return false
}

// Set is a parameter set that passed the range checks.
type Set struct {
	Type, Side string
	TipClosed  bool
	N          map[string]Number
}

func (s Set) f(name string) float64 { return s.N[name].F }

// ---------------------------------------------------------------- validation

// choiceOK reports whether v is an allowed value of a choice key.
func choiceOK(name string, v any) bool {
	if name == "tip_closed" {
		_, ok := v.(bool)
		return ok
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	if name == "side" {
		return s == "right" || s == "left"
	}
	return contains(types, s)
}

func rangeErrors(p map[string]any) []string {
	var errs []string
	t, _ := p["splint_type"].(string)
	tOK := contains(types, t)

	var unknown []string
	for name := range p {
		allowed := contains(commonKeys, name) || (tOK && contains(typeKeys[t], name)) || (!tOK && isAnyKey(name))
		if !allowed {
			unknown = append(unknown, name)
		}
	}
	sort.Strings(unknown)
	for _, name := range unknown {
		if isAnyKey(name) {
			errs = append(errs, fmt.Sprintf("VAL001: %s: not a key of splint_type %s", name, t))
		} else {
			errs = append(errs, fmt.Sprintf("VAL001: %s: unknown key", name))
		}
	}

	needed := append([]string{}, commonKeys...)
	if tOK {
		needed = append(needed, typeKeys[t]...)
	}
	for _, name := range needed {
		v, ok := p[name]
		if !ok {
			errs = append(errs, fmt.Sprintf("VAL002: %s: missing", name))
			continue
		}
		if opts, isChoice := choiceText[name]; isChoice {
			if !choiceOK(name, v) {
				errs = append(errs, fmt.Sprintf("VAL005: %s: %s is not one of %s", name, pyRepr(v), opts))
			}
			continue
		}
		lim := ranges[name]
		n, isNum := v.(Number)
		switch {
		case !isNum || math.IsInf(n.F, 0) || math.IsNaN(n.F):
			errs = append(errs, fmt.Sprintf("VAL003: %s: not a number (%s)", name, pyRepr(v)))
		case lim.kind == kInt && n.F != math.Trunc(n.F):
			errs = append(errs, fmt.Sprintf("VAL003: %s: must be a whole number (%s)", name, n))
		case !lim.contains(n.F):
			errs = append(errs, fmt.Sprintf("VAL004: %s: %s is outside %s", name, n, lim))
		case lim.kind == kHalf && n.F*2 != math.Trunc(n.F*2):
			errs = append(errs, fmt.Sprintf("VAL004: %s: %s is not on the 0.5 step", name, n))
		}
	}
	return errs
}

// toSet converts a map that passed the range checks.
func toSet(p map[string]any) Set {
	s := Set{Type: p["splint_type"].(string), Side: p["side"].(string), N: map[string]Number{}}
	for k, v := range p {
		switch x := v.(type) {
		case Number:
			s.N[k] = x
		case bool:
			s.TipClosed = x
		}
	}
	return s
}

// validate returns "ID: message" strings. No strings means a valid set.
func validate(raw any) []string {
	p, ok := raw.(map[string]any)
	if !ok {
		return []string{"VAL003: the parameter set must be a JSON object"}
	}
	if errs := rangeErrors(p); len(errs) > 0 {
		return errs // the cross checks need valid values
	}
	return crossErrors(toSet(p))
}

func crossErrors(s Set) []string {
	var errs []string
	add := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }
	d := derive(s)
	L, wall := d.MainLength.F, s.f("wall_thickness")
	n, sw := s.f("strap_slot_count"), s.f("strap_slot_width")
	small := d.SmallestRing

	if s.Type == "wrist" && s.f("forearm_circumference") < s.f("wrist_circumference")+10 {
		add("VAL010: forearm_circumference must be at least wrist_circumference + 10")
	}
	if s.Type == "finger" && s.f("finger_circ_distal") > s.f("finger_circ_proximal") {
		add("VAL011: finger_circ_distal must not exceed finger_circ_proximal")
	}
	if 4*wall > small {
		add("VAL012: 4 x wall_thickness exceeds the smallest ring width %.1f (the shell would close on itself)", small)
	}
	if n >= 1 && float64(n*(sw+10))+10 > L {
		add("VAL013: %s strap slots of width %s do not fit in the main section (%s mm)",
			s.N["strap_slot_count"], s.N["strap_slot_width"], d.MainLength)
	}
	if s.Type != "wrist" && n >= 1 && sw > 0.6*L {
		add("VAL014: strap_slot_width %s exceeds 0.6 x main section length (%.1f)", s.N["strap_slot_width"], 0.6*L)
	}
	if s.Type != "finger" {
		c, vd := s.f("vent_count"), s.f("vent_diameter")
		if c >= 2 && (L-50)/(c-1) < vd+5 {
			add("VAL015: vents overlap: pitch %.1f < vent_diameter + 5", (L-50)/(c-1))
		}
		if c >= 1 && vd > 0.4*small {
			add("VAL016: vent_diameter exceeds 0.4 x the smallest ring width (%.1f)", 0.4*small)
		}
	}
	if s.Type == "wrist" {
		palmRing := s.f("palm_width") + float64(2*s.f("clearance"))
		wristRing := d.Widths[0].W.F + float64(2*s.f("clearance"))
		if palmRing < wristRing-40 {
			add("VAL017: palm ring width %.1f is less than wrist ring width - 40 (%.1f)", palmRing, wristRing-40)
		}
	}
	return errs
}
