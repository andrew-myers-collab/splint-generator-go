package main

import (
	"strings"
	"testing"
)

// ruleCase changes one preset and says whether the rule must fire.
type ruleCase struct {
	name   string
	base   string
	change map[string]any
	drop   []string
	fires  bool
}

func presetParams(t *testing.T, name string) map[string]any {
	t.Helper()
	p, ok := findPreset(name)
	if !ok {
		t.Fatalf("no preset %s", name)
	}
	return with(p.Params, nil)
}

func errorIDs(errs []string) map[string]bool {
	ids := map[string]bool{}
	for _, e := range errs {
		ids[strings.SplitN(e, ":", 2)[0]] = true
	}
	return ids
}

func runRule(t *testing.T, id string, cases []ruleCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := with(presetParams(t, c.base), c.change)
			for _, k := range c.drop {
				delete(p, k)
			}
			errs := validate(p)
			if got := errorIDs(errs)[id]; got != c.fires {
				t.Errorf("%s fires = %v, want %v; errors: %v", id, got, c.fires, errs)
			}
		})
	}
}

func TestVAL001UnknownKey(t *testing.T) {
	runRule(t, "VAL001", []ruleCase{
		{"key of other type", "FINGER-M", map[string]any{"palm_width": intN(80)}, nil, true},
		{"unknown key", "WRIST-M", map[string]any{"colour": "red"}, nil, true},
		{"clean preset", "WRIST-M", nil, nil, false},
	})
	errs := validate(with(presetParams(t, "FINGER-M"), map[string]any{"palm_width": intN(80)}))
	if len(errs) != 1 || errs[0] != "VAL001: palm_width: not a key of splint_type finger" {
		t.Errorf("message: %v", errs)
	}
}

func TestVAL002MissingKey(t *testing.T) {
	runRule(t, "VAL002", []ruleCase{
		{"missing thumb_length", "THUMB-M", nil, []string{"thumb_length"}, true},
		{"missing side", "WRIST-M", nil, []string{"side"}, true},
		{"all keys present", "THUMB-M", nil, nil, false},
	})
	p := presetParams(t, "THUMB-M")
	delete(p, "thumb_length")
	if errs := validate(p); len(errs) != 1 || errs[0] != "VAL002: thumb_length: missing" {
		t.Errorf("message: %v", errs)
	}
}

func TestVAL003NotANumber(t *testing.T) {
	runRule(t, "VAL003", []ruleCase{
		{"bool", "WRIST-M", map[string]any{"clearance": true}, nil, true},
		{"string", "WRIST-M", map[string]any{"forearm_length": "180"}, nil, true},
		{"null", "WRIST-M", map[string]any{"palm_width": nil}, nil, true},
		{"not whole", "WRIST-M", map[string]any{"vent_count": floatN(2.5)}, nil, true},
		{"number", "WRIST-M", map[string]any{"forearm_length": floatN(181.5)}, nil, false},
	})
	if errs := validate([]any{intN(1)}); len(errs) != 1 || errs[0] != "VAL003: the parameter set must be a JSON object" {
		t.Errorf("non-object: %v", errs)
	}
}

func TestVAL004Range(t *testing.T) {
	runRule(t, "VAL004", []ruleCase{
		{"wall too thick", "WRIST-M", map[string]any{"wall_thickness": floatN(6.0)}, nil, true},
		{"wall off step", "WRIST-M", map[string]any{"wall_thickness": floatN(2.2)}, nil, true},
		{"vent above range", "THUMB-M", map[string]any{"vent_diameter": floatN(10.5)}, nil, true},
		{"at upper bound", "WRIST-M", map[string]any{"wall_thickness": floatN(5.0)}, nil, false},
		{"at lower bound", "WRIST-M", map[string]any{"clearance": intN(0)}, nil, false},
	})
}

func TestVAL005Choice(t *testing.T) {
	runRule(t, "VAL005", []ruleCase{
		{"bad side", "WRIST-M", map[string]any{"side": "up"}, nil, true},
		{"tip_closed as string", "FINGER-M", map[string]any{"tip_closed": "true"}, nil, true},
		{"bad type", "WRIST-M", map[string]any{"splint_type": "elbow"}, nil, true},
		{"left side", "WRIST-M", map[string]any{"side": "left"}, nil, false},
	})
}

func TestVAL010ForearmSmallerThanWrist(t *testing.T) {
	runRule(t, "VAL010", []ruleCase{
		{"forearm too small", "WRIST-M", map[string]any{"forearm_circumference": intN(165)}, nil, true},
		{"exactly wrist + 10", "WRIST-M", map[string]any{"forearm_circumference": intN(170)}, nil, false},
	})
}

func TestVAL011FingerWidens(t *testing.T) {
	runRule(t, "VAL011", []ruleCase{
		{"distal wider", "FINGER-M", map[string]any{"finger_circ_proximal": intN(55), "finger_circ_distal": intN(60)}, nil, true},
		{"equal", "FINGER-M", map[string]any{"finger_circ_proximal": intN(55), "finger_circ_distal": intN(55)}, nil, false},
	})
}

func TestVAL012WallClosesShell(t *testing.T) {
	runRule(t, "VAL012", []ruleCase{
		{"thick wall on thin finger", "FINGER-TIP", map[string]any{"wall_thickness": floatN(5.0), "clearance": intN(0)}, nil, true},
		{"preset", "FINGER-TIP", nil, nil, false},
	})
}

func TestVAL013SlotsDoNotFit(t *testing.T) {
	runRule(t, "VAL013", []ruleCase{
		{"four wide slots", "WRIST-M", map[string]any{"strap_slot_count": intN(4), "strap_slot_width": intN(40)}, nil, true},
		{"no slots", "WRIST-M", map[string]any{"strap_slot_count": intN(0), "strap_slot_width": intN(40)}, nil, false},
		{"three slots fit", "WRIST-M", map[string]any{"strap_slot_count": intN(3)}, nil, false},
	})
}

func TestVAL014SlotTooWide(t *testing.T) {
	runRule(t, "VAL014", []ruleCase{
		{"finger", "FINGER-M", map[string]any{"strap_slot_width": intN(40), "finger_length": intN(60)}, nil, true},
		{"wrist is exempt", "WRIST-M", map[string]any{"strap_slot_width": intN(40), "strap_slot_count": intN(1)}, nil, false},
		{"preset", "FINGER-M", nil, nil, false},
	})
}

func TestVAL015VentsOverlap(t *testing.T) {
	runRule(t, "VAL015", []ruleCase{
		{"twelve large vents", "WRIST-M", map[string]any{"vent_count": intN(12), "vent_diameter": intN(10)}, nil, true},
		{"one vent", "WRIST-M", map[string]any{"vent_count": intN(1), "vent_diameter": intN(10)}, nil, false},
		{"preset", "WRIST-M", nil, nil, false},
	})
}

func TestVAL016VentTooLarge(t *testing.T) {
	runRule(t, "VAL016", []ruleCase{
		{"large vent on thin thumb", "THUMB-M", map[string]any{"vent_diameter": intN(10), "thumb_circumference": intN(45), "clearance": intN(0)}, nil, true},
		{"no vents", "THUMB-M", map[string]any{"vent_count": intN(0), "vent_diameter": intN(10), "thumb_circumference": intN(45), "clearance": intN(0)}, nil, false},
	})
}

func TestVAL017PalmTaper(t *testing.T) {
	// VAL017 cannot fire inside the published ranges; widen the palm range to reach it.
	saved := ranges["palm_width"]
	ranges["palm_width"] = rangeI(10, 110, kNum)
	defer func() { ranges["palm_width"] = saved }()
	change := map[string]any{"palm_width": intN(40), "clearance": intN(0), "wrist_circumference": intN(220),
		"forearm_circumference": intN(320)}
	runRule(t, "VAL017", []ruleCase{
		{"narrow palm", "WRIST-M", change, nil, true},
		{"preset", "WRIST-M", nil, nil, false},
	})
	if errs := validate(with(presetParams(t, "WRIST-M"), change)); len(errs) != 1 {
		t.Errorf("want only VAL017, got %v", errs)
	}
}
