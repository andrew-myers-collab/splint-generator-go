package main

import (
	"fmt"
	"math"
	"strings"
)

// Depth / width ratio of each ring ellipse.
const (
	kForearm = 0.75
	kWrist   = 0.65
	kPalm    = 0.30
	kFinger  = 0.90
	kThumb   = 0.90
)

// Computed at run time in float64, as the C library constant is.
// Note: float64(x*y) conversions below stop the compiler from fusing a
// multiply and an add (FMA), so results match the original bit for bit.
var piValue = math.Pi
var degToRad = piValue / 180.0

type vec [3]float64

// ring holds the inner semi-axes of one ring ellipse.
type ring struct{ a, b float64 }

// place moves a ring: shift y1, turn xAngle degrees about X, shift y0.
type place struct{ y0, xAngle, y1 float64 }

// frame moves a whole section after its placement: turn about Z, then shift.
type frame struct{ tx, ty, zAngle float64 }

type section struct {
	r0, r1 ring
	p0, p1 place
	fr     *frame
}

// ellipseWidth gives the width of an ellipse with perimeter c and depth/width
// ratio k (Ramanujan's first formula, solved for width).
func ellipseWidth(c, k float64) float64 {
	return c / (piValue / 2 * (float64(3*(1+k)) - math.Sqrt((3+k)*(1+float64(3*k)))))
}

func newRing(width, k, clearance float64) ring {
	return ring{width/2 + clearance, float64(k*width)/2 + clearance}
}

// trimZ gives the height of the trim plane of a ring with inner semi-axis b.
func trimZ(b, ratio float64) float64 { return -b + float64(ratio*2*b) }

type namedWidth struct {
	Name string
	W    Number
}

// widths gives the limb ellipse widths in report order.
func widths(s Set) []namedWidth {
	ew := func(key string, k float64) Number { return floatN(ellipseWidth(s.f(key), k)) }
	switch s.Type {
	case "wrist":
		return []namedWidth{{"wrist", ew("wrist_circumference", kWrist)},
			{"forearm", ew("forearm_circumference", kForearm)}, {"palm", s.N["palm_width"]}}
	case "finger":
		return []namedWidth{{"proximal", ew("finger_circ_proximal", kFinger)},
			{"distal", ew("finger_circ_distal", kFinger)}}
	}
	return []namedWidth{{"wrist", ew("wrist_circumference", kWrist)}, {"thumb", ew("thumb_circumference", kThumb)}}
}

// mainLength is the length L of the section with the strap slots and vents.
func mainLength(s Set) Number {
	key := map[string]string{"wrist": "forearm_length", "finger": "finger_length", "thumb": "thumb_forearm_length"}[s.Type]
	return s.N[key]
}

func sections(s Set) []section {
	c := s.f("clearance")
	w := widths(s)
	switch s.Type {
	case "wrist":
		rw, rf, rp := newRing(w[0].W.F, kWrist, c), newRing(w[1].W.F, kForearm, c), newRing(w[2].W.F, kPalm, c)
		fl := s.f("forearm_length")
		return []section{
			{rf, rw, place{}, place{fl, 0, 0}, nil},
			{rw, rp, place{fl, 0, 0}, place{fl, s.f("wrist_extension_angle"), s.f("palm_length")}, nil},
		}
	case "finger":
		rp, rd := newRing(w[0].W.F, kFinger, c), newRing(w[1].W.F, kFinger, c)
		return []section{{rp, rd, place{}, place{s.f("finger_length"), 0, 0}, nil}}
	}
	rw, rt := newRing(w[0].W.F, kWrist, c), newRing(w[1].W.F, kThumb, c)
	fl := s.f("thumb_forearm_length")
	fr := &frame{0.5 * w[0].W.F, fl, -s.f("thumb_abduction_angle")}
	return []section{
		{rw, rw, place{}, place{fl, 0, 0}, nil},
		{rt, rt, place{}, place{s.f("thumb_length"), 0, 0}, fr},
	}
}

func rotX(p vec, deg float64) vec {
	c, s := math.Cos(deg*degToRad), math.Sin(deg*degToRad)
	return vec{p[0], float64(p[1]*c) - float64(p[2]*s), float64(p[1]*s) + float64(p[2]*c)}
}

func rotZ(p vec, deg float64) vec {
	c, s := math.Cos(deg*degToRad), math.Sin(deg*degToRad)
	return vec{float64(p[0]*c) - float64(p[1]*s), float64(p[0]*s) + float64(p[1]*c), p[2]}
}

// toWorld moves a ring-local point by its placement, then by the section frame.
func toWorld(p vec, pl place, fr *frame) vec {
	q := rotX(vec{p[0], p[1] + pl.y1, p[2]}, pl.xAngle)
	q[1] += pl.y0
	if fr != nil {
		q = rotZ(q, fr.zAngle)
		q[0] += fr.tx
		q[1] += fr.ty
	}
	return q
}

// ringPoints gives the points that set the bounding box (right side).
func ringPoints(s Set) []vec {
	wall, ratio := s.f("wall_thickness"), s.f("trim_ratio")
	secs := sections(s)
	var pts []vec
	for _, sec := range secs {
		for _, rp := range []struct {
			r  ring
			pl place
		}{{sec.r0, sec.p0}, {sec.r1, sec.p1}} {
			a, b := rp.r.a, rp.r.b
			for _, xz := range [][2]float64{{a + wall, 0}, {-(a + wall), 0}, {0, -(b + wall)}, {0, trimZ(b, ratio)}} {
				pts = append(pts, toWorld(vec{xz[0], 0, xz[1]}, rp.pl, sec.fr))
			}
		}
	}
	if s.Type == "finger" && s.TipClosed {
		pts = append(pts, vec{0, s.f("finger_length") + secs[0].r1.a + wall, 0}) // tip of the half dome
	}
	return pts
}

// expectedBBox gives the min and max corners of the shell.
func expectedBBox(s Set) (lo, hi vec) {
	pts := ringPoints(s)
	lo, hi = pts[0], pts[0]
	for _, p := range pts[1:] {
		for i := 0; i < 3; i++ {
			if p[i] < lo[i] {
				lo[i] = p[i]
			}
			if p[i] > hi[i] {
				hi[i] = p[i]
			}
		}
	}
	if s.Side == "left" {
		lo[0], hi[0] = -hi[0], -lo[0]
	}
	return lo, hi
}

// slotCenters gives the Y centers of the strap slots along the main section.
func slotCenters(s Set) []float64 {
	n, w, L := s.f("strap_slot_count"), s.f("strap_slot_width"), mainLength(s).F
	out := []float64{}
	pitch := 0.0
	if n > 1 {
		pitch = (L-20-float64(n*w))/(n-1) + w
	}
	for i := 0.0; i < n; i++ {
		out = append(out, L/2+float64((i-(n-1)/2)*pitch))
	}
	return out
}

// ventCenters gives the Y centers of the vents along the main section.
func ventCenters(s Set) []float64 {
	n, L := s.f("vent_count"), mainLength(s).F // a finger set has no vent_count: 0
	out := []float64{}
	switch {
	case n == 0:
	case n == 1:
		out = append(out, L/2)
	default:
		for i := 0.0; i < n; i++ {
			out = append(out, 25+float64(i*(L-50))/(n-1))
		}
	}
	return out
}

// Derived holds the values that --check prints for a valid set.
type Derived struct {
	Widths       []namedWidth
	MainLength   Number
	SmallestRing float64
	TrimProximal float64
	SlotCenters  []float64
	SlotZ        []float64
	VentCenters  []float64
	BBoxMin      vec
	BBoxMax      vec
	Envelope     vec
}

func derive(s Set) Derived {
	d := Derived{Widths: widths(s), MainLength: mainLength(s)}
	var rings []ring
	for _, sec := range sections(s) {
		rings = append(rings, sec.r0, sec.r1)
	}
	d.SmallestRing = 2 * rings[0].a
	for _, r := range rings[1:] {
		if 2*r.a < d.SmallestRing {
			d.SmallestRing = 2 * r.a
		}
	}
	ratio := s.f("trim_ratio")
	tz0, tz1 := trimZ(rings[0].b, ratio), trimZ(rings[1].b, ratio)
	d.TrimProximal = tz0
	d.SlotCenters = slotCenters(s)
	d.SlotZ = []float64{}
	for _, y := range d.SlotCenters {
		d.SlotZ = append(d.SlotZ, tz0+float64((tz1-tz0)*y)/d.MainLength.F-6)
	}
	d.VentCenters = ventCenters(s)
	d.BBoxMin, d.BBoxMax = expectedBBox(s)
	for i := range d.Envelope {
		d.Envelope[i] = d.BBoxMax[i] - d.BBoxMin[i]
	}
	return d
}

// fmtNum prints an integer as is and a float with two decimals.
func fmtNum(n Number) string {
	if n.Int {
		return n.String()
	}
	return fmt.Sprintf("%.2f", n.F)
}

func fmtList(xs []float64) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = fmt.Sprintf("%.2f", x)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Lines gives the "key: value" report lines in the order of the original.
func (d Derived) Lines() []string {
	var out []string
	for _, w := range d.Widths {
		out = append(out, w.Name+"_width: "+fmtNum(w.W))
	}
	out = append(out,
		"main_length: "+fmtNum(d.MainLength),
		fmt.Sprintf("smallest_ring_width: %.2f", d.SmallestRing),
		fmt.Sprintf("trim_plane_proximal: %.2f", d.TrimProximal),
		"slot_centers: "+fmtList(d.SlotCenters),
		"slot_z: "+fmtList(d.SlotZ),
		"vent_centers: "+fmtList(d.VentCenters),
		"bbox_min: "+fmtList(d.BBoxMin[:]),
		"bbox_max: "+fmtList(d.BBoxMax[:]),
		"envelope: "+fmtList(d.Envelope[:]),
	)
	return out
}
