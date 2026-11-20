package geo

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// Parsed is one route found in a file.
type Parsed struct {
	Name      string
	Desc      string
	Activity  string // a guess from the file ("" = no idea)
	Link      string
	Track     []store.Pt
	Waypoints []ParsedWpt
}

// ParsedWpt is a spot found in a file.
type ParsedWpt struct {
	Name, Note, Kind string
	Lat, Lng         float64
	Ele              *float64
}

// ErrNoTrack means the file had nothing to put on the map.
var ErrNoTrack = errors.New("there are no lines or spots in this file")

// ParseFile reads a GPX, KML, TCX or GeoJSON file (by its content, the
// name only breaks ties): every track or route is a line, every waypoint
// or point a spot.
func ParseFile(name string, data []byte) ([]Parsed, []ParsedWpt, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	trim := bytes.TrimSpace(data)
	lower := strings.ToLower(name)
	var out []Parsed
	var wpts []ParsedWpt
	var err error
	switch {
	case len(trim) > 0 && (trim[0] == '{' || strings.HasSuffix(lower, ".geojson") || strings.HasSuffix(lower, ".json")):
		out, wpts, err = parseGeoJSON(trim)
	case bytes.Contains(firstK(trim), []byte("<gpx")):
		out, wpts, err = parseGPX(trim)
	case bytes.Contains(firstK(trim), []byte("<kml")):
		out, wpts, err = parseKML(trim)
	case bytes.Contains(firstK(trim), []byte("TrainingCenterDatabase")):
		out, err = parseTCX(trim)
	case strings.HasSuffix(lower, ".gpx"):
		out, wpts, err = parseGPX(trim)
	case strings.HasSuffix(lower, ".kml"):
		out, wpts, err = parseKML(trim)
	default:
		return nil, nil, errors.New("this is not a GPX, KML, TCX or GeoJSON file")
	}
	if err != nil {
		return nil, nil, err
	}
	kept := out[:0]
	for _, p := range out {
		if len(p.Track) >= 2 {
			kept = append(kept, p)
		}
	}
	out = kept
	if len(out) == 0 && len(wpts) == 0 {
		return nil, nil, ErrNoTrack
	}
	base := strings.TrimSuffix(name, fileExt(name))
	for i := range out {
		if strings.TrimSpace(out[i].Name) == "" {
			out[i].Name = base
			if len(out) > 1 {
				out[i].Name = fmt.Sprintf("%s (%d)", base, i+1)
			}
		}
		out[i].Name = clean(out[i].Name, 200)
		out[i].Desc = clean(out[i].Desc, 4000)
	}
	for i := range wpts {
		wpts[i].Name = clean(firstOf(wpts[i].Name, base), 200)
		wpts[i].Note = clean(wpts[i].Note, 4000)
	}
	return out, wpts, nil
}

func firstK(b []byte) []byte {
	if len(b) > 1024 {
		return b[:1024]
	}
	return b
}

func fileExt(n string) string {
	if i := strings.LastIndexByte(n, '.'); i > 0 && len(n)-i <= 8 {
		return n[i:]
	}
	return ""
}

func clean(s string, n int) string {
	s = strings.TrimSpace(html.UnescapeString(stripTags(s)))
	if len([]rune(s)) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

func stripTags(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ---- GPX ----

type gpxDoc struct {
	Meta struct {
		Name string `xml:"name"`
		Desc string `xml:"desc"`
	} `xml:"metadata"`
	Wpt []gpxPt `xml:"wpt"`
	Rte []struct {
		Name string  `xml:"name"`
		Desc string  `xml:"desc"`
		Type string  `xml:"type"`
		Link gpxLink `xml:"link"`
		Pts  []gpxPt `xml:"rtept"`
	} `xml:"rte"`
	Trk []struct {
		Name string  `xml:"name"`
		Desc string  `xml:"desc"`
		Type string  `xml:"type"`
		Link gpxLink `xml:"link"`
		Seg  []struct {
			Pts []gpxPt `xml:"trkpt"`
		} `xml:"trkseg"`
	} `xml:"trk"`
}

type gpxLink struct {
	Href string `xml:"href,attr"`
}

type gpxPt struct {
	Lat  string `xml:"lat,attr"`
	Lon  string `xml:"lon,attr"`
	Ele  string `xml:"ele"`
	Time string `xml:"time"`
	Name string `xml:"name"`
	Desc string `xml:"desc"`
	Cmt  string `xml:"cmt"`
	Sym  string `xml:"sym"`
	Type string `xml:"type"`
}

func (g gpxPt) pt() (store.Pt, bool) {
	lat, e1 := strconv.ParseFloat(strings.TrimSpace(g.Lat), 64)
	lng, e2 := strconv.ParseFloat(strings.TrimSpace(g.Lon), 64)
	if e1 != nil || e2 != nil || !validLL(lat, lng) {
		return store.Pt{}, false
	}
	p := store.Pt{Lat: lat, Lng: lng}
	if v, err := strconv.ParseFloat(strings.TrimSpace(g.Ele), 64); err == nil && v > -500 && v < 9000 {
		p.Ele = &v
	}
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(g.Time)); err == nil {
		p.T = t.Unix()
	}
	return p, true
}

func validLL(lat, lng float64) bool {
	return lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180 && !(lat == 0 && lng == 0)
}

func xmlDecoder(b []byte) *xml.Decoder {
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.Strict = false
	dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	return dec
}

func parseGPX(b []byte) ([]Parsed, []ParsedWpt, error) {
	var doc gpxDoc
	if err := xmlDecoder(b).Decode(&doc); err != nil {
		return nil, nil, fmt.Errorf("the GPX file could not be read: %w", err)
	}
	var out []Parsed
	for _, t := range doc.Trk {
		p := Parsed{Name: firstOf(t.Name, doc.Meta.Name), Desc: firstOf(t.Desc, doc.Meta.Desc), Activity: guessActivity(t.Type + " " + t.Name), Link: t.Link.Href}
		for _, s := range t.Seg {
			for _, g := range s.Pts {
				if pt, ok := g.pt(); ok {
					p.Track = append(p.Track, pt)
				}
			}
		}
		out = append(out, p)
	}
	for _, r := range doc.Rte {
		p := Parsed{Name: firstOf(r.Name, doc.Meta.Name), Desc: firstOf(r.Desc, doc.Meta.Desc), Activity: guessActivity(r.Type + " " + r.Name), Link: r.Link.Href}
		for _, g := range r.Pts {
			if pt, ok := g.pt(); ok {
				p.Track = append(p.Track, pt)
			}
		}
		// a route next to a track of the same name is usually the same line
		if len(p.Track) >= 2 && !sameAsOne(out, p) {
			out = append(out, p)
		}
	}
	var wpts []ParsedWpt
	for _, g := range doc.Wpt {
		pt, ok := g.pt()
		if !ok {
			continue
		}
		wpts = append(wpts, ParsedWpt{Name: clean(g.Name, 200), Note: clean(firstOf(g.Desc, g.Cmt), 2000), Kind: GuessKind(g.Sym + " " + g.Type + " " + g.Name), Lat: pt.Lat, Lng: pt.Lng, Ele: pt.Ele})
	}
	return out, wpts, nil
}

func sameAsOne(have []Parsed, p Parsed) bool {
	for _, h := range have {
		if len(h.Track) > 0 && d(h.Track[0], p.Track[0]) < 50 && d(h.Track[len(h.Track)-1], p.Track[len(p.Track)-1]) < 50 {
			return true
		}
	}
	return false
}

func firstOf(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// ---- KML (Google Earth, My Maps) ----

func parseKML(b []byte) ([]Parsed, []ParsedWpt, error) {
	dec := xmlDecoder(b)
	var out []Parsed
	var wpts []ParsedWpt
	var stack []string
	var name, desc string
	var lines [][]store.Pt
	var point *store.Pt
	var whens []string
	var coords []string
	var text strings.Builder
	inPlacemark := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("the KML file could not be read: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			text.Reset()
			if t.Name.Local == "Placemark" {
				inPlacemark, name, desc, lines, point, whens, coords = true, "", "", nil, nil, nil, nil
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			el := t.Name.Local
			parent := ""
			if len(stack) >= 2 {
				parent = stack[len(stack)-2]
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			v := strings.TrimSpace(text.String())
			if !inPlacemark {
				continue
			}
			switch el {
			case "name":
				if parent == "Placemark" {
					name = v
				}
			case "description":
				if parent == "Placemark" {
					desc = v
				}
			case "coordinates":
				pts := kmlCoords(v)
				if parent == "Point" && len(pts) > 0 {
					point = &pts[0]
				} else if len(pts) > 0 {
					lines = append(lines, pts)
				}
			case "when":
				whens = append(whens, v)
			case "coord":
				coords = append(coords, v)
			case "Track":
				var tr []store.Pt
				for i, c := range coords {
					f := strings.Fields(c)
					if len(f) < 2 {
						continue
					}
					lng, e1 := strconv.ParseFloat(f[0], 64)
					lat, e2 := strconv.ParseFloat(f[1], 64)
					if e1 != nil || e2 != nil || !validLL(lat, lng) {
						continue
					}
					p := store.Pt{Lat: lat, Lng: lng}
					if len(f) > 2 {
						if e, err := strconv.ParseFloat(f[2], 64); err == nil {
							p.Ele = &e
						}
					}
					if i < len(whens) {
						if tt, err := time.Parse(time.RFC3339, whens[i]); err == nil {
							p.T = tt.Unix()
						}
					}
					tr = append(tr, p)
				}
				if len(tr) > 0 {
					lines = append(lines, tr)
				}
				coords, whens = nil, nil
			case "Placemark":
				inPlacemark = false
				if len(lines) > 0 {
					p := Parsed{Name: name, Desc: desc, Activity: guessActivity(name)}
					for _, l := range lines {
						p.Track = append(p.Track, l...)
					}
					out = append(out, p)
				} else if point != nil {
					wpts = append(wpts, ParsedWpt{Name: clean(name, 200), Note: clean(desc, 2000), Kind: GuessKind(name), Lat: point.Lat, Lng: point.Lng, Ele: point.Ele})
				}
			}
		}
	}
	return out, wpts, nil
}

func kmlCoords(s string) []store.Pt {
	var out []store.Pt
	for _, f := range strings.Fields(s) {
		parts := strings.Split(f, ",")
		if len(parts) < 2 {
			continue
		}
		lng, e1 := strconv.ParseFloat(parts[0], 64)
		lat, e2 := strconv.ParseFloat(parts[1], 64)
		if e1 != nil || e2 != nil || !validLL(lat, lng) {
			continue
		}
		p := store.Pt{Lat: lat, Lng: lng}
		if len(parts) > 2 {
			if e, err := strconv.ParseFloat(parts[2], 64); err == nil && e != 0 {
				p.Ele = &e
			}
		}
		out = append(out, p)
	}
	return out
}

// ---- TCX (Garmin) ----

func parseTCX(b []byte) ([]Parsed, error) {
	var doc struct {
		Activities []struct {
			Sport string `xml:"Sport,attr"`
			Laps  []struct {
				Track []struct {
					Pts []struct {
						Time string   `xml:"Time"`
						Lat  float64  `xml:"Position>LatitudeDegrees"`
						Lng  float64  `xml:"Position>LongitudeDegrees"`
						Alt  *float64 `xml:"AltitudeMeters"`
					} `xml:"Trackpoint"`
				} `xml:"Track"`
			} `xml:"Lap"`
		} `xml:"Activities>Activity"`
		Courses []struct {
			Name  string `xml:"Name"`
			Track []struct {
				Pts []struct {
					Lat float64  `xml:"Position>LatitudeDegrees"`
					Lng float64  `xml:"Position>LongitudeDegrees"`
					Alt *float64 `xml:"AltitudeMeters"`
				} `xml:"Trackpoint"`
			} `xml:"Track"`
		} `xml:"Courses>Course"`
	}
	if err := xmlDecoder(b).Decode(&doc); err != nil {
		return nil, fmt.Errorf("the TCX file could not be read: %w", err)
	}
	var out []Parsed
	for _, a := range doc.Activities {
		p := Parsed{Activity: guessActivity(a.Sport)}
		for _, l := range a.Laps {
			for _, tr := range l.Track {
				for _, x := range tr.Pts {
					if !validLL(x.Lat, x.Lng) {
						continue
					}
					pt := store.Pt{Lat: x.Lat, Lng: x.Lng, Ele: x.Alt}
					if t, err := time.Parse(time.RFC3339, x.Time); err == nil {
						pt.T = t.Unix()
					}
					p.Track = append(p.Track, pt)
				}
			}
		}
		out = append(out, p)
	}
	for _, c := range doc.Courses {
		p := Parsed{Name: c.Name}
		for _, tr := range c.Track {
			for _, x := range tr.Pts {
				if validLL(x.Lat, x.Lng) {
					p.Track = append(p.Track, store.Pt{Lat: x.Lat, Lng: x.Lng, Ele: x.Alt})
				}
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// ---- GeoJSON ----

type gjGeom struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
	Geometries  []gjGeom        `json:"geometries"`
}

type gjFeature struct {
	Type       string         `json:"type"`
	Geometry   *gjGeom        `json:"geometry"`
	Properties map[string]any `json:"properties"`
	Features   []gjFeature    `json:"features"`
}

func parseGeoJSON(b []byte) ([]Parsed, []ParsedWpt, error) {
	var root gjFeature
	if err := json.Unmarshal(b, &root); err != nil {
		return nil, nil, fmt.Errorf("the GeoJSON file could not be read: %w", err)
	}
	feats := root.Features
	switch root.Type {
	case "Feature":
		feats = []gjFeature{root}
	case "LineString", "MultiLineString", "Point", "GeometryCollection":
		var g gjGeom
		_ = json.Unmarshal(b, &g)
		feats = []gjFeature{{Type: "Feature", Geometry: &g}}
	}
	var out []Parsed
	var wpts []ParsedWpt
	for _, f := range feats {
		if f.Geometry == nil {
			continue
		}
		name, desc := featureText(f.Properties)
		var lines [][]store.Pt
		var points []store.Pt
		collect(*f.Geometry, &lines, &points)
		if len(lines) > 0 {
			p := Parsed{Name: name, Desc: desc, Activity: guessActivity(name)}
			for _, l := range lines {
				p.Track = append(p.Track, l...)
			}
			out = append(out, p)
		}
		for _, pt := range points {
			wpts = append(wpts, ParsedWpt{Name: clean(name, 200), Note: clean(desc, 2000), Kind: GuessKind(name), Lat: pt.Lat, Lng: pt.Lng, Ele: pt.Ele})
		}
	}
	return out, wpts, nil
}

// featureText is a feature's name and description: "name"/"description",
// else Google Maps saved places ("location": {"name", "address"}, older
// takeouts "Title" and "Location": {"Business Name", "Address"}).
func featureText(props map[string]any) (string, string) {
	str := func(m map[string]any, keys ...string) string {
		for _, k := range keys {
			if v, _ := m[k].(string); strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	name, desc := str(props, "name", "Name", "title", "Title"), str(props, "description", "desc")
	for _, k := range []string{"location", "Location"} {
		if loc, ok := props[k].(map[string]any); ok {
			if name == "" {
				name = str(loc, "name", "Business Name")
			}
			if desc == "" {
				desc = str(loc, "address", "Address")
			}
		}
	}
	return name, desc
}

func collect(g gjGeom, lines *[][]store.Pt, points *[]store.Pt) {
	pos := func(a []float64) (store.Pt, bool) {
		if len(a) < 2 || !validLL(a[1], a[0]) {
			return store.Pt{}, false
		}
		p := store.Pt{Lat: a[1], Lng: a[0]}
		if len(a) > 2 {
			e := a[2]
			p.Ele = &e
		}
		return p, true
	}
	switch g.Type {
	case "Point":
		var a []float64
		if json.Unmarshal(g.Coordinates, &a) == nil {
			if p, ok := pos(a); ok {
				*points = append(*points, p)
			}
		}
	case "LineString":
		var a [][]float64
		if json.Unmarshal(g.Coordinates, &a) == nil {
			var l []store.Pt
			for _, c := range a {
				if p, ok := pos(c); ok {
					l = append(l, p)
				}
			}
			*lines = append(*lines, l)
		}
	case "MultiLineString":
		var a [][][]float64
		if json.Unmarshal(g.Coordinates, &a) == nil {
			for _, line := range a {
				var l []store.Pt
				for _, c := range line {
					if p, ok := pos(c); ok {
						l = append(l, p)
					}
				}
				*lines = append(*lines, l)
			}
		}
	case "GeometryCollection":
		for _, sub := range g.Geometries {
			collect(sub, lines, points)
		}
	}
}

// ---- guesses ----

func guessActivity(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "mountain") && strings.Contains(s, "bik"), strings.Contains(s, "mtb"):
		return "mtb"
	case strings.Contains(s, "gravel"):
		return "gravel"
	case strings.Contains(s, "cycl"), strings.Contains(s, "bik"), strings.Contains(s, "ride"), strings.Contains(s, "road"):
		return "bike"
	case strings.Contains(s, "run"), strings.Contains(s, "jog"):
		return "run"
	case strings.Contains(s, "ski"), strings.Contains(s, "snowshoe"):
		return "ski"
	case strings.Contains(s, "walk"):
		return "walk"
	case strings.Contains(s, "hik"), strings.Contains(s, "trek"), strings.Contains(s, "mountaineer"):
		return "hike"
	}
	return ""
}

// GuessKind maps a GPX symbol or a name to a waypoint kind.
func GuessKind(s string) string {
	s = strings.ToLower(s)
	has := func(w ...string) bool {
		for _, x := range w {
			if strings.Contains(s, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("water", "spring", "fountain", "izvor", "česma", "cesma", "quelle", "brunnen"):
		return "water"
	case has("hut", "lodge", "lodging", "refuge", "rifugio", "hütte", "dom ", "koliba", "planinarski"):
		return "hut"
	case has("summit", "peak", "vrh", "gipfel", "top"):
		return "summit"
	case has("parking", "car park", "trailhead"):
		return "parking"
	case has("view", "scenic", "vidikovac", "aussicht"):
		return "viewpoint"
	case has("restaurant", "food", "café", "cafe", "bar", "inn"):
		return "food"
	case has("camp", "tent", "bivouac", "bivak"):
		return "camp"
	case has("shelter", "skloni"):
		return "shelter"
	case has("lake", "jezero", "see "):
		return "lake"
	case has("bus", "train", "station", "stop", "ferry", "cable car", "gondola"):
		return "transport"
	case has("danger", "warning", "caution", "exposed", "scramble"):
		return "danger"
	case has("junction", "crossing", "fork"):
		return "junction"
	case has("photo"):
		return "photo"
	}
	return "other"
}

// ---- writing GPX ----

// GPXTrack is one line to write.
type GPXTrack struct {
	Name string
	Desc string
	Pts  [][2]float64
}

// GPXPoint is one spot to write.
type GPXPoint struct {
	Name, Desc, Kind string
	Lat, Lng         float64
}

// WriteGPX writes lines and spots as GPX 1.1, readable by every map app
// (OsmAnd, Organic Maps, Komoot, Garmin).
func WriteGPX(w io.Writer, name string, tracks []GPXTrack, points []GPXPoint) error {
	esc := func(s string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<gpx version="1.1" creator="Pocket Map" xmlns="http://www.topografix.com/GPX/1/1">` + "\n")
	b.WriteString("  <metadata><name>" + esc(name) + "</name><time>" + time.Now().UTC().Format(time.RFC3339) + "</time></metadata>\n")
	for _, p := range points {
		fmt.Fprintf(&b, `  <wpt lat="%.6f" lon="%.6f">`, p.Lat, p.Lng)
		b.WriteString("<name>" + esc(firstOf(p.Name, p.Kind)) + "</name>")
		if p.Desc != "" {
			b.WriteString("<desc>" + esc(p.Desc) + "</desc>")
		}
		if p.Kind != "" {
			b.WriteString("<type>" + esc(p.Kind) + "</type>")
		}
		b.WriteString("</wpt>\n")
	}
	for _, t := range tracks {
		b.WriteString("  <trk><name>" + esc(t.Name) + "</name>")
		if t.Desc != "" {
			b.WriteString("<desc>" + esc(t.Desc) + "</desc>")
		}
		b.WriteString("<trkseg>\n")
		for _, p := range t.Pts {
			fmt.Fprintf(&b, "    <trkpt lat=\"%.6f\" lon=\"%.6f\"/>\n", p[0], p[1])
		}
		b.WriteString("  </trkseg></trk>\n")
	}
	b.WriteString("</gpx>\n")
	_, err := io.WriteString(w, b.String())
	return err
}
