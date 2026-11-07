// Package geo is the arithmetic of lines on a map (distances, thinning) and
// reading and writing GPX, KML, TCX and GeoJSON files. No network.
package geo

import (
	"math"

	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

const earthR = 6371008.8

func rad(d float64) float64 { return d * math.Pi / 180 }

// Dist is the great-circle distance in metres.
func Dist(lat1, lng1, lat2, lng2 float64) float64 {
	dLat, dLng := rad(lat2-lat1), rad(lng2-lng1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(rad(lat1))*math.Cos(rad(lat2))*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthR * math.Asin(math.Min(1, math.Sqrt(a)))
}

func d(a, b store.Pt) float64 { return Dist(a.Lat, a.Lng, b.Lat, b.Lng) }

// Cumulative is the distance from the start at each point.
func Cumulative(t []store.Pt) []float64 {
	out := make([]float64, len(t))
	for i := 1; i < len(t); i++ {
		out[i] = out[i-1] + d(t[i-1], t[i])
	}
	return out
}

func Simplify(t []store.Pt, tol float64) []store.Pt {
	if len(t) < 3 {
		return t
	}
	keep := make([]bool, len(t))
	keep[0], keep[len(t)-1] = true, true
	type span struct{ a, b int }
	stack := []span{{0, len(t) - 1}}
	for len(stack) > 0 {
		sp := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		best, at := 0.0, -1
		for i := sp.a + 1; i < sp.b; i++ {
			if v := segDist(t[i], t[sp.a], t[sp.b]); v > best {
				best, at = v, i
			}
		}
		if at >= 0 && best > tol {
			keep[at] = true
			stack = append(stack, span{sp.a, at}, span{at, sp.b})
		}
	}
	out := make([]store.Pt, 0, len(t)/2)
	for i, k := range keep {
		if k {
			out = append(out, t[i])
		}
	}
	return out
}

func Thin(t []store.Pt, max int) []store.Pt {
	if len(t) <= max {
		return t
	}
	for tol := 2.0; ; tol *= 1.6 {
		s := Simplify(t, tol)
		if len(s) <= max || tol > 5000 {
			return s
		}
	}
}

func segDist(p, a, b store.Pt) float64 {
	px, py := project(p, a)
	bx, by := project(b, a)
	l2 := bx*bx + by*by
	if l2 == 0 {
		return math.Hypot(px, py)
	}
	u := math.Max(0, math.Min(1, (px*bx+py*by)/l2))
	return math.Hypot(px-u*bx, py-u*by)
}

func project(p, origin store.Pt) (x, y float64) {
	x = rad(p.Lng-origin.Lng) * math.Cos(rad(origin.Lat)) * earthR
	y = rad(p.Lat-origin.Lat) * earthR
	return
}

func Clean(t []store.Pt) []store.Pt {
	if len(t) < 2 {
		return t
	}
	out := []store.Pt{t[0]}
	for _, p := range t[1:] {
		prev := out[len(out)-1]
		dist := d(prev, p)
		if dist < 1 {
			continue
		}
		if p.T > 0 && prev.T > 0 {
			dt := float64(p.T - prev.T)
			if dt < 0 || (dt > 0 && dist/dt > 40 && dist > 200) { // back in time, or faster than 144 km/h
				continue
			}
		}
		out = append(out, p)
	}
	return out
}
