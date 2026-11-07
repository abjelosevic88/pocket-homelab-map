package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-map/internal/geo"
	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// ---- your spots ----

type spotIn struct {
	Name      *string  `json:"name"`
	Note      *string  `json:"note"`
	Kind      *string  `json:"kind"`
	List      *string  `json:"list"`
	Lat       *float64 `json:"lat"`
	Lng       *float64 `json:"lng"`
	Address   *string  `json:"address"`
	Date      *string  `json:"date"`
	LinkURL   *string  `json:"link_url"`
	SourceRef *string  `json:"source_ref"`
}

var reColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// apply checks and copies what was sent onto a spot.
func (in spotIn) apply(p *store.Spot) error {
	if in.Name != nil {
		p.Name = clip(strings.TrimSpace(*in.Name), 200)
	}
	if in.Note != nil {
		p.Note = clip(strings.TrimSpace(*in.Note), 4000)
	}
	if in.Kind != nil {
		if !oneOf(*in.Kind, store.SpotKinds) {
			return &userErr{"unknown kind of spot"}
		}
		p.Kind = *in.Kind
	}
	if in.List != nil {
		p.List = clip(strings.TrimSpace(*in.List), 80)
	}
	if in.Lat != nil || in.Lng != nil {
		if in.Lat == nil || in.Lng == nil || !validLatLng(*in.Lat, *in.Lng) {
			return &userErr{"a spot needs a latitude and a longitude"}
		}
		p.Lat, p.Lng = round6(*in.Lat), round6(*in.Lng)
	}
	if in.Address != nil {
		p.Address = clip(strings.TrimSpace(*in.Address), 300)
	}
	if in.Date != nil {
		if !validDate(*in.Date) {
			return &userErr{"the day is YYYY-MM-DD"}
		}
		p.Date = *in.Date
	}
	if in.LinkURL != nil {
		v, ok := cleanURL(*in.LinkURL)
		if !ok {
			return &userErr{"the link does not look like a web address"}
		}
		p.LinkURL = v
	}
	if p.Name == "" {
		p.Name = "A spot"
	}
	if p.Kind == "" {
		p.Kind = "pin"
	}
	return nil
}

func (s *Server) handleListSpots(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListSpots(r.Context(), actorID(r.Context()), store.SpotFilter{Q: r.URL.Query().Get("q"), List: r.URL.Query().Get("list")})
	if err != nil {
		s.fail(w, err, "spots")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetSpot(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetSpot(r.Context(), actorID(r.Context()), idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "spot")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// handleCreateSpot adds a spot. Another app (a link token) adds it under
// its own name; with a source_ref sent twice it gets the same spot back.
func (s *Server) handleCreateSpot(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	var in spotIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if in.Lat == nil || in.Lng == nil {
		writeErr(w, http.StatusBadRequest, "a spot needs a latitude and a longitude")
		return
	}
	p := &store.Spot{Source: linkApp(ctx)}
	if in.SourceRef != nil {
		p.SourceRef = clip(strings.TrimSpace(*in.SourceRef), 120)
	}
	if p.SourceRef != "" {
		if have, err := s.store.SpotBySource(ctx, uid, p.Source, p.SourceRef); err == nil {
			writeJSON(w, http.StatusOK, have)
			return
		}
	}
	if err := in.apply(p); err != nil {
		s.userFail(w, err, "spot")
		return
	}
	if err := s.store.CreateSpot(ctx, uid, p); err != nil {
		s.fail(w, err, "spot")
		return
	}
	s.publish(ctx, uid, "map.spot_added", p.Name, map[string]any{"spot_id": p.ID, "name": p.Name, "lat": p.Lat, "lng": p.Lng, "list": p.List, "kind": p.Kind, "source": p.Source})
	writeJSON(w, http.StatusCreated, p)
}

// mineToChange is the spot or line a link token may change: only its own.
func mineToChange(ctx context.Context, source string) bool {
	app := linkApp(ctx)
	return app == "" || app == source
}

func (s *Server) handleUpdateSpot(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	p, err := s.store.GetSpot(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "spot")
		return
	}
	if !mineToChange(ctx, p.Source) {
		writeErr(w, http.StatusForbidden, "this spot was not added by your app")
		return
	}
	var in spotIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := in.apply(p); err != nil {
		s.userFail(w, err, "spot")
		return
	}
	if err := s.store.UpdateSpot(ctx, uid, p); err != nil {
		s.fail(w, err, "spot")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteSpot(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	p, err := s.store.GetSpot(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "spot")
		return
	}
	if !mineToChange(ctx, p.Source) {
		writeErr(w, http.StatusForbidden, "this spot was not added by your app")
		return
	}
	if err := s.store.DeleteSpot(ctx, uid, p.ID); err != nil {
		s.fail(w, err, "spot")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// placeKindOf is the Pocket Places kind closest to a spot's.
var placeKindOf = map[string]string{"food": "restaurant", "coffee": "cafe", "view": "viewpoint", "nature": "nature", "camp": "nature", "shop": "shop",
	"culture": "sight", "sport": "activity", "home": "hotel"}

// handleSpotToPlace saves a spot in Pocket Places as a place you want to go to.
func (s *Server) handleSpotToPlace(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	p, err := s.store.GetSpot(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "spot")
		return
	}
	c := s.clients(ctx, uid)
	sib, err := c.conn(ctx, appPlaces, scopePlacesWrite)
	if err != nil {
		s.userFail(w, err, "places")
		return
	}
	status := "want"
	if p.Date != "" && p.Date <= store.Today() {
		status = "been"
	}
	res, err := postJSONTo(ctx, sib, "/api/v1/places", map[string]any{"name": p.Name, "kind": firstNonEmpty(placeKindOf[p.Kind], "other"), "status": status,
		"lat": p.Lat, "lng": p.Lng, "address": p.Address, "notes": joinNonEmpty("\n\n", p.Note, "From Pocket Map"), "source_ref": fmt.Sprintf("map:spot:%d", p.ID)})
	if err != nil {
		writeErr(w, http.StatusBadGateway, "Pocket Places: "+err.Error())
		return
	}
	s.forgetLayers(uid)
	writeJSON(w, http.StatusOK, map[string]any{"id": idOf(res), "url": linkTo(sib, "/places/"+idOf(res))})
}

// ---- your lines ----

type lineIn struct {
	Name      *string       `json:"name"`
	Note      *string       `json:"note"`
	Color     *string       `json:"color"`
	List      *string       `json:"list"`
	Line      *[][2]float64 `json:"line"`
	Date      *string       `json:"date"`
	SourceRef *string       `json:"source_ref"`
}

func (in lineIn) apply(l *store.Line) error {
	if in.Name != nil {
		l.Name = clip(strings.TrimSpace(*in.Name), 200)
	}
	if in.Note != nil {
		l.Note = clip(strings.TrimSpace(*in.Note), 4000)
	}
	if in.Color != nil {
		if *in.Color != "" && !reColor.MatchString(*in.Color) {
			return &userErr{"the colour is #rrggbb"}
		}
		l.Color = *in.Color
	}
	if in.List != nil {
		l.List = clip(strings.TrimSpace(*in.List), 80)
	}
	if in.Date != nil {
		if !validDate(*in.Date) {
			return &userErr{"the day is YYYY-MM-DD"}
		}
		l.Date = *in.Date
	}
	if in.Line != nil {
		pts := [][2]float64{}
		for _, p := range *in.Line {
			if validLatLng(p[0], p[1]) {
				pts = append(pts, [2]float64{round6(p[0]), round6(p[1])})
			}
		}
		if len(pts) < 2 {
			return &userErr{"a line needs at least two points"}
		}
		l.Line = thinLine(pts, 3000)
		l.DistanceM = lineLength(l.Line)
	}
	if l.Name == "" {
		l.Name = "A line"
	}
	return nil
}

func lineLength(l [][2]float64) float64 {
	var d float64
	for i := 1; i < len(l); i++ {
		d += geo.Dist(l[i-1][0], l[i-1][1], l[i][0], l[i][1])
	}
	return d
}

func geoThin(pts []store.Pt, n int) []store.Pt { return geo.Thin(pts, n) }

func (s *Server) handleListLines(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListLines(r.Context(), actorID(r.Context()), store.SpotFilter{Q: r.URL.Query().Get("q"), List: r.URL.Query().Get("list")})
	if err != nil {
		s.fail(w, err, "lines")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetLine(w http.ResponseWriter, r *http.Request) {
	l, err := s.store.GetLine(r.Context(), actorID(r.Context()), idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "line")
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) handleCreateLine(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	var in lineIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if in.Line == nil {
		writeErr(w, http.StatusBadRequest, "a line needs at least two points")
		return
	}
	l := &store.Line{Source: linkApp(ctx)}
	if in.SourceRef != nil {
		l.SourceRef = clip(strings.TrimSpace(*in.SourceRef), 120)
	}
	if l.SourceRef != "" {
		if have, err := s.store.LineBySource(ctx, uid, l.Source, l.SourceRef); err == nil {
			writeJSON(w, http.StatusOK, have)
			return
		}
	}
	if err := in.apply(l); err != nil {
		s.userFail(w, err, "line")
		return
	}
	if err := s.store.CreateLine(ctx, uid, l); err != nil {
		s.fail(w, err, "line")
		return
	}
	s.publish(ctx, uid, "map.line_added", l.Name, map[string]any{"line_id": l.ID, "name": l.Name, "distance_m": l.DistanceM, "source": l.Source})
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) handleUpdateLine(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	l, err := s.store.GetLine(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "line")
		return
	}
	if !mineToChange(ctx, l.Source) {
		writeErr(w, http.StatusForbidden, "this line was not added by your app")
		return
	}
	var in lineIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := in.apply(l); err != nil {
		s.userFail(w, err, "line")
		return
	}
	if err := s.store.UpdateLine(ctx, uid, l); err != nil {
		s.fail(w, err, "line")
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) handleDeleteLine(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	l, err := s.store.GetLine(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "line")
		return
	}
	if !mineToChange(ctx, l.Source) {
		writeErr(w, http.StatusForbidden, "this line was not added by your app")
		return
	}
	if err := s.store.DeleteLine(ctx, uid, l.ID); err != nil {
		s.fail(w, err, "line")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleLists is every list name with what is in it.
func (s *Server) handleLists(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Lists(r.Context(), actorID(r.Context()))
	if err != nil {
		s.fail(w, err, "lists")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---- files: GPX, KML, TCX, GeoJSON in; GPX and GeoJSON out ----

// handleImportFile brings the lines and spots of a map file in, into a
// list named after the file (or the one asked for). The same file twice
// gives the same lines and spots, not a second copy.
func (s *Server) handleImportFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "send the file as a form upload (field \"file\")")
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "no file")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, s.cfg.MaxBodyBytes))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not read the file")
		return
	}
	lines, wpts, err := geo.ParseFile(hdr.Filename, data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	list := strings.TrimSpace(r.FormValue("list"))
	if list == "" && r.FormValue("no_list") == "" {
		list = clip(strings.TrimSuffix(hdr.Filename, fileExtOf(hdr.Filename)), 80)
	}
	stem := clip(hdr.Filename, 60)
	added, same := 0, 0
	var firstLine int64
	for i, p := range lines {
		pts := make([][2]float64, 0, len(p.Track))
		for _, q := range p.Track {
			pts = append(pts, [2]float64{q.Lat, q.Lng})
		}
		date := ""
		if len(p.Track) > 0 && p.Track[0].T > 0 {
			date = time.Unix(p.Track[0].T, 0).In(time.Local).Format("2006-01-02")
		}
		ref := fmt.Sprintf("file:%s:%d:%d", stem, i, len(pts))
		if _, err := s.store.LineBySource(ctx, uid, "", ref); err == nil {
			same++
			continue
		}
		name, note := p.Name, p.Desc
		l := &store.Line{SourceRef: ref}
		if err := (lineIn{Name: &name, Note: &note, List: &list, Line: &pts, Date: &date}).apply(l); err != nil {
			continue
		}
		if err := s.store.CreateLine(ctx, uid, l); err != nil {
			s.fail(w, err, "line")
			return
		}
		if firstLine == 0 {
			firstLine = l.ID
		}
		added++
	}
	spots := 0
	for i, wp := range wpts {
		ref := fmt.Sprintf("file:%s:wpt:%d:%.5f,%.5f", stem, i, wp.Lat, wp.Lng)
		if _, err := s.store.SpotBySource(ctx, uid, "", ref); err == nil {
			same++
			continue
		}
		kind := spotKindOf(wp.Kind)
		lat, lng, name, note := wp.Lat, wp.Lng, wp.Name, wp.Note
		p := &store.Spot{SourceRef: ref}
		if err := (spotIn{Name: &name, Note: &note, Kind: &kind, List: &list, Lat: &lat, Lng: &lng}).apply(p); err != nil {
			continue
		}
		if err := s.store.CreateSpot(ctx, uid, p); err != nil {
			s.fail(w, err, "spot")
			return
		}
		spots++
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": added, "spots": spots, "same": same, "list": list, "first_line": firstLine})
}

func fileExtOf(n string) string {
	if i := strings.LastIndex(n, "."); i > 0 {
		return n[i:]
	}
	return ""
}

// spotKindOf turns a waypoint kind from a file (or Trails) into a spot kind.
func spotKindOf(k string) string {
	switch k {
	case "food", "hut":
		return "food"
	case "camp", "shelter":
		return "camp"
	case "viewpoint", "summit", "photo":
		return "view"
	case "lake", "water":
		return "nature"
	case "parking":
		return "parking"
	}
	return "pin"
}

// ownFilter is the list a download is limited to ("" = everything of yours).
func (s *Server) ownFor(ctx context.Context, uid int64, list string) ([]*store.Spot, []*store.Line, error) {
	spots, err := s.store.ListSpots(ctx, uid, store.SpotFilter{List: list})
	if err != nil {
		return nil, nil, err
	}
	lines, err := s.store.ListLines(ctx, uid, store.SpotFilter{List: list})
	return spots, lines, err
}

// handleExportGPX downloads your spots and lines (or one list's) as GPX.
func (s *Server) handleExportGPX(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list := r.URL.Query().Get("list")
	spots, lines, err := s.ownFor(ctx, actorID(ctx), list)
	if err != nil {
		s.fail(w, err, "export")
		return
	}
	var pts []geo.GPXPoint
	for _, p := range spots {
		pts = append(pts, geo.GPXPoint{Name: p.Name, Desc: p.Note, Kind: p.Kind, Lat: p.Lat, Lng: p.Lng})
	}
	var trks []geo.GPXTrack
	for _, l := range lines {
		trks = append(trks, geo.GPXTrack{Name: l.Name, Desc: l.Note, Pts: l.Line})
	}
	name := firstNonEmpty(list, "Pocket Map")
	w.Header().Set("Content-Type", "application/gpx+xml")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fileName(name)+`.gpx"`)
	_ = geo.WriteGPX(w, name, trks, pts)
}

// handleExportGeoJSON downloads your spots and lines (or one list's) as GeoJSON.
func (s *Server) handleExportGeoJSON(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list := r.URL.Query().Get("list")
	spots, lines, err := s.ownFor(ctx, actorID(ctx), list)
	if err != nil {
		s.fail(w, err, "export")
		return
	}
	feats := []map[string]any{}
	for _, p := range spots {
		feats = append(feats, map[string]any{"type": "Feature", "geometry": map[string]any{"type": "Point", "coordinates": []float64{p.Lng, p.Lat}},
			"properties": map[string]any{"name": p.Name, "description": p.Note, "kind": p.Kind, "list": p.List, "address": p.Address, "date": p.Date, "link": p.LinkURL}})
	}
	for _, l := range lines {
		coords := make([][]float64, 0, len(l.Line))
		for _, p := range l.Line {
			coords = append(coords, []float64{p[1], p[0]})
		}
		feats = append(feats, map[string]any{"type": "Feature", "geometry": map[string]any{"type": "LineString", "coordinates": coords},
			"properties": map[string]any{"name": l.Name, "description": l.Note, "list": l.List, "date": l.Date, "stroke": l.Color, "distance_m": l.DistanceM}})
	}
	w.Header().Set("Content-Type", "application/geo+json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fileName(firstNonEmpty(list, "Pocket Map"))+`.geojson"`)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "FeatureCollection", "features": feats})
}

var reFileName = regexp.MustCompile(`[^\pL\pN ._-]+`)

func fileName(s string) string {
	s = strings.TrimSpace(reFileName.ReplaceAllString(s, ""))
	if s == "" {
		return "pocket-map"
	}
	return s
}

// ---- saved views ----

type viewIn struct {
	Name     *string   `json:"name"`
	Layers   *[]string `json:"layers"`
	Period   *string   `json:"period"`
	DateFrom *string   `json:"date_from"`
	DateTo   *string   `json:"date_to"`
	Lat      *float64  `json:"lat"`
	Lng      *float64  `json:"lng"`
	Zoom     *int      `json:"zoom"`
	Position *int      `json:"position"`
}

func (in viewIn) apply(v *store.View, keys map[string]bool) error {
	if in.Name != nil {
		v.Name = clip(strings.TrimSpace(*in.Name), 80)
	}
	if in.Layers != nil {
		v.Layers = []string{}
		for _, k := range *in.Layers {
			if _, ok := layerByKey(k); ok {
				v.Layers = append(v.Layers, k)
			}
		}
	}
	if in.Period != nil {
		if !oneOf(*in.Period, store.Periods) {
			return &userErr{"unknown period"}
		}
		v.Period = *in.Period
	}
	if in.DateFrom != nil {
		v.DateFrom = *in.DateFrom
	}
	if in.DateTo != nil {
		v.DateTo = *in.DateTo
	}
	if !validDate(v.DateFrom) || !validDate(v.DateTo) {
		return &userErr{"the days are YYYY-MM-DD"}
	}
	if v.Period == "custom" && v.DateFrom == "" {
		return &userErr{"pick the first day"}
	}
	if keys["lat"] || keys["lng"] {
		if (in.Lat == nil) != (in.Lng == nil) || (in.Lat != nil && !validLatLng(*in.Lat, *in.Lng)) {
			return &userErr{"where the map looks needs a latitude and a longitude"}
		}
		v.Lat, v.Lng = in.Lat, in.Lng
	}
	if in.Zoom != nil {
		if *in.Zoom < 0 || *in.Zoom > 19 {
			return &userErr{"the zoom is 0 to 19"}
		}
		v.Zoom = *in.Zoom
	}
	if in.Position != nil {
		v.Position = *in.Position
	}
	if v.Name == "" {
		return &userErr{"give the view a name"}
	}
	if v.Period == "" {
		v.Period = "30d"
	}
	return nil
}

func (s *Server) handleListViews(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListViews(r.Context(), actorID(r.Context()))
	if err != nil {
		s.fail(w, err, "views")
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in viewIn
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	v := &store.View{}
	if err := in.apply(v, keys); err != nil {
		s.userFail(w, err, "view")
		return
	}
	if err := s.store.CreateView(ctx, actorID(ctx), v); err != nil {
		s.fail(w, err, "view")
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) handleUpdateView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	v, err := s.store.GetView(ctx, uid, idParam(r, "id"))
	if err != nil {
		s.fail(w, err, "view")
		return
	}
	var in viewIn
	keys, err := decodeKeys(r, &in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := in.apply(v, keys); err != nil {
		s.userFail(w, err, "view")
		return
	}
	if err := s.store.UpdateView(ctx, uid, v); err != nil {
		s.fail(w, err, "view")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleDeleteView(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := s.store.DeleteView(ctx, actorID(ctx), idParam(r, "id")); err != nil {
		s.fail(w, err, "view")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- summary and search ----

// handleSummary is what the sidebar and the other apps show: how much is
// yours, your lists and views.
func (s *Server) handleSummary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	counts := s.store.CountsFor(ctx, uid)
	lists, _ := s.store.Lists(ctx, uid)
	views, _ := s.store.ListViews(ctx, uid)
	writeJSON(w, http.StatusOK, map[string]any{"spots": counts["spots"], "lines": counts["lines"], "lists": lists, "views": views, "today": store.Today()})
}

// handleSearch finds your spots, lines and lists, what the map has read
// lately, and (when the person allows it) places on OpenStreetMap.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []Feature{}
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"results": out, "found": []foundPlace{}})
		return
	}
	spots, _ := s.store.ListSpots(ctx, uid, store.SpotFilter{Q: q})
	for _, p := range spots {
		out = append(out, spotFeature(p))
	}
	lines, _ := s.store.ListLines(ctx, uid, store.SpotFilter{Q: q})
	for _, l := range lines {
		if f, ok := lineFeature(l); ok {
			out = append(out, f)
		}
	}
	// what the map read in the last few minutes (the cache), newest first
	lq := strings.ToLower(q)
	seen := map[string]bool{}
	for _, f := range out {
		seen[f.ID] = true
	}
	s.lcache.mu.Lock()
	var cached []Feature
	prefix := fmt.Sprintf("%d|", uid)
	for k, v := range s.lcache.m {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		for _, f := range v.Features {
			if seen[f.ID] || !(strings.Contains(strings.ToLower(f.Title), lq) || strings.Contains(strings.ToLower(f.Sub), lq)) {
				continue
			}
			seen[f.ID] = true
			cached = append(cached, f)
		}
	}
	s.lcache.mu.Unlock()
	sort.SliceStable(cached, func(i, j int) bool { return cached[i].Date > cached[j].Date })
	if len(cached) > 40 {
		cached = cached[:40]
	}
	out = append(out, cached...)
	found := []foundPlace{}
	if st := s.settingsOf(ctx, uid); s.online(st) && len(q) >= 3 && !queryBool(r, "local") {
		if f, err := s.searchPlaces(ctx, q); err == nil {
			found = f
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out, "found": found})
}

// handleReverse names a point (for a new spot), when online lookups are on.
func (s *Server) handleReverse(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	st := s.settingsOf(ctx, actorID(ctx))
	lat, lng := queryFloat(r, "lat"), queryFloat(r, "lng")
	if !validLatLng(lat, lng) {
		writeErr(w, http.StatusBadRequest, "lat and lng")
		return
	}
	if !s.online(st) {
		writeJSON(w, http.StatusOK, map[string]any{"name": "", "address": ""})
		return
	}
	name, addr, err := s.reverse(ctx, lat, lng)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"name": "", "address": "", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name, "address": addr})
}

func queryFloat(r *http.Request, k string) float64 {
	var f float64
	_, _ = fmt.Sscanf(r.URL.Query().Get(k), "%g", &f)
	return f
}
