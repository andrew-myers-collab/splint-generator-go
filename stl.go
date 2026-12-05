package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type triangle [3]vec

// materials holds typical handbook densities in g/cm3 for generic polymers.
var materials = map[string]float64{"PP": 0.90, "PA12": 1.01, "PLA": 1.24, "PETG": 1.27}

// readTriangles reads an ASCII or binary STL file.
func readTriangles(data []byte) ([]triangle, error) {
	if len(data) >= 84 {
		count := uint64(binary.LittleEndian.Uint32(data[80:84]))
		if uint64(len(data)) == 84+50*count { // binary layout
			tris := make([]triangle, count)
			for i := range tris {
				off := 84 + 50*i + 12 // skip the normal
				for v := 0; v < 3; v++ {
					for c := 0; c < 3; c++ {
						bits := binary.LittleEndian.Uint32(data[off+12*v+4*c:])
						tris[i][v][c] = float64(math.Float32frombits(bits))
					}
				}
			}
			return tris, nil
		}
	}
	// A vertex line gives up to 3 numbers. A short vertex is an error only
	// when it is part of a triangle, as in the original.
	var verts [][]float64
	lines := strings.FieldsFunc(string(data), func(r rune) bool { return r == '\n' || r == '\r' })
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "vertex") {
			continue
		}
		f := strings.Fields(line)[1:]
		if len(f) > 3 {
			f = f[:3]
		}
		v := make([]float64, len(f))
		for i, text := range f {
			x, err := strconv.ParseFloat(text, 64)
			if errors.Is(err, strconv.ErrSyntax) { // a range error gives +-Inf or 0, as in Python
				return nil, fmt.Errorf("bad number in vertex line: %q", line)
			}
			v[i] = x
		}
		verts = append(verts, v)
	}
	tris := make([]triangle, 0, len(verts)/3)
	for i := 0; i+2 < len(verts); i += 3 {
		var t triangle
		for j := 0; j < 3; j++ {
			if len(verts[i+j]) != 3 {
				return nil, fmt.Errorf("vertex %d has %d numbers, not 3", i+j+1, len(verts[i+j]))
			}
			copy(t[j][:], verts[i+j])
		}
		tris = append(tris, t)
	}
	return tris, nil
}

// stlVolume gives the volume in mm3 of a closed mesh: the sum of signed
// tetrahedra to the origin.
func stlVolume(tris []triangle) float64 {
	total := 0.0
	for _, t := range tris {
		a, b, c := t[0], t[1], t[2]
		total += float64(a[0]*(float64(b[1]*c[2])-float64(b[2]*c[1]))) -
			float64(a[1]*(float64(b[0]*c[2])-float64(b[2]*c[0]))) +
			float64(a[2]*(float64(b[0]*c[1])-float64(b[1]*c[0])))
	}
	return math.Abs(total) / 6.0
}
