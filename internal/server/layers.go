package server

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// ---- layers: what the map can show ----
//
// Most of the map is read from the other Pocket apps when it opens, as the
// person (their own Core link or direct token), one layer at a time: where
// you went from Pocket Movement, your places from Pocket Places, routes and
// outings from Pocket Trails, trips from Pocket Travel, photos, workouts,
// fuel stops, payments, matches, weather places and check-ins. Only your
// own spots, lines and saved views are kept here. A layer whose app is not
// there is greyed in the list with what to do; the rest of the map works.

// Feature is one thing on the map: a point, or a line with its start.
type Feature struct {
	ID    string       `json:"id"` // "<layer>:<ref>", unique on one map
	Layer string       `json:"layer"`
	Kind  string       `json:"kind"` // point | line
	Icon  string       `json:"icon,omitempty"`
	Title string       `json:"title"`
	Sub   string       `json:"sub,omitempty"`
	Lat   float64      `json:"lat"`
	Lng   float64      `json:"lng"`
	Line  [][2]float64 `json:"line,omitempty"`
	Date  string       `json:"date,omitempty"` // YYYY-MM-DD, local
	Time  string       `json:"time,omitempty"` // HH:MM when known
	End   string       `json:"end,omitempty"`  // last day, for things that last (a trip)
	Facts []string     `json:"facts,omitempty"`
	URL   string       `json:"url,omitempty"`   // open it in its own app
	Thumb string       `json:"thumb,omitempty"` // a small picture (photos)
	Color string       `json:"color,omitempty"`
}

// window is the time the map shows (local days, both ends included).
type window struct {
	From, To string // "" = no limit
	Period   string
}

func (w window) start() time.Time {
	t, _ := time.ParseInLocation("2006-01-02", w.From, time.Local)
	return t
}

func (w window) end() time.Time {
	t, err := time.ParseInLocation("2006-01-02", w.To, time.Local)
	if err != nil {
		return time.Now()
	}
	return t.AddDate(0, 0, 1)
}

func (w window) has(date string) bool {
	if date == "" {
		return false
	}
	return (w.From == "" || date >= w.From) && (w.To == "" || date <= w.To)
}

// overlaps is whether [from, to] shares a day with the window.
func (w window) overlaps(from, to string) bool {
	if to == "" {
		to = from
	}
	return (w.To == "" || from <= w.To) && (w.From == "" || to >= w.From)
}

func (w window) days() int {
	if w.From == "" {
		return 100000
	}
	return int(w.end().Sub(w.start()).Hours()/24 + 0.5)
}

// windowFor turns a period (or from/to) into days.
func windowFor(period, from, to string) (window, error) {
	today := store.Today()
	w := window{Period: period}
	switch period {
	case "today":
		w.From, w.To = today, today
	case "7d":
		w.From, w.To = store.AddDays(today, -6), today
	case "", "30d":
		w.From, w.To, w.Period = store.AddDays(today, -29), today, "30d"
	case "90d":
		w.From, w.To = store.AddDays(today, -89), today
	case "year":
		w.From, w.To = today[:4]+"-01-01", today
	case "all":
	case "custom":
		if !validDate(from) || !validDate(to) || from == "" {
			return w, errors.New("pick the first and the last day")
		}
		if to == "" {
			to = from
		}
		if to < from {
			from, to = to, from
		}
		w.From, w.To = from, to
	default:
		return w, errors.New("unknown period")
	}
	return w, nil
}

// layerDef is one layer.
type layerDef struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Desc  string `json:"desc"`
	Group string `json:"group"` // the app it comes from ("" = yours)
	Icon  string `json:"icon"`
	Color string `json:"color"`
	Dated bool   `json:"dated"` // false = shown whatever the period
	On    bool   `json:"default_on"`

	app     *pocketApp
	scopes  []string
	service string // a service through Pocket Core instead of an app (immich)
	fetch   func(ctx context.Context, lc *layerCtx) ([]Feature, error)
}

// layerCtx is what a layer reads with.
type layerCtx struct {
	s   *Server
	c   *clients
	sib *siblingConn
	w   window
	uid int64
}

// open is a page in the layer's app.
func (lc *layerCtx) open(path string) string { return linkTo(lc.sib, path) }

// maxFeatures caps one layer (the map stays quick on a phone).
const maxFeatures = 4000

func layerByKey(key string) (*layerDef, bool) {
	for _, l := range layers {
		if l.Key == key {
			return l, true
		}
	}
	return nil, false
}

// layerOn is whether a person has a layer on (their switch, else its default).
func layerOn(st store.Settings, l *layerDef) bool {
	if v, ok := st.Layers[l.Key]; ok {
		return v
	}
	return l.On
}

// ---- the layer cache: a minute or two per person, layer and period ----

type layerResult struct {
	Features  []Feature `json:"features"`
	Truncated bool      `json:"truncated"`
	Error     string    `json:"error,omitempty"`
	State     string    `json:"state,omitempty"` // the app's state when it could not be read
	at        time.Time
}

type layerCache struct {
	mu sync.Mutex
	m  map[string]*layerResult
}

func (s *Server) cachedLayer(key string) *layerResult {
	s.lcache.mu.Lock()
	defer s.lcache.mu.Unlock()
	r, ok := s.lcache.m[key]
	if !ok || time.Since(r.at) > 2*time.Minute {
		return nil
	}
	return r
}

func (s *Server) keepLayer(key string, r *layerResult) {
	s.lcache.mu.Lock()
	defer s.lcache.mu.Unlock()
	if s.lcache.m == nil {
		s.lcache.m = map[string]*layerResult{}
	}
	for k, v := range s.lcache.m {
		if time.Since(v.at) > 5*time.Minute {
			delete(s.lcache.m, k)
		}
	}
	r.at = time.Now()
	s.lcache.m[key] = r
}

// forgetLayers drops a person's cached layers (their settings or connections changed).
func (s *Server) forgetLayers(uid int64) {
	s.lcache.mu.Lock()
	defer s.lcache.mu.Unlock()
	p := fmt.Sprintf("%d|", uid)
	for k := range s.lcache.m {
		if strings.HasPrefix(k, p) {
			delete(s.lcache.m, k)
		}
	}
}

// readLayer reads one layer for one person (cached for the other apps).
func (s *Server) readLayer(ctx context.Context, uid int64, l *layerDef, w window, fresh bool) *layerResult {
	if s.cfg.DemoData && (l.app != nil || l.service != "") {
		return capLayer(&layerResult{Features: s.demoLayer(l, w)})
	}
	if l.app == nil && l.service == "" {
		feats, err := l.fetch(ctx, &layerCtx{s: s, w: w, uid: uid})
		r := &layerResult{Features: feats}
		if err != nil {
			r.Error = err.Error()
		}
		return capLayer(r)
	}
	key := fmt.Sprintf("%d|%s|%s|%s", uid, l.Key, w.From, w.To)
	if !fresh {
		if r := s.cachedLayer(key); r != nil {
			return r
		}
	}
	c := s.clients(ctx, uid)
	if l.service != "" {
		st := s.serviceState(ctx, c.u, l.service)
		if st.Via == "" {
			return &layerResult{Features: []Feature{}, Error: st.Name + ": " + firstNonEmpty(st.Detail, "not connected"), State: st.State}
		}
		ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
		defer cancel()
		feats, err := l.fetch(ctx, &layerCtx{s: s, c: c, w: w, uid: uid})
		if err != nil {
			return &layerResult{Features: []Feature{}, Error: st.Name + ": " + err.Error(), State: "error"}
		}
		r := capLayer(&layerResult{Features: feats})
		s.keepLayer(key, r)
		return r
	}
	st := c.status(ctx, *l.app)
	ok := st.Via != ""
	for _, sc := range l.scopes {
		if ok && st.Via == modeCore && !st.Can(sc) {
			ok = false
		}
	}
	if !ok {
		why := firstNonEmpty(st.Detail, "not connected")
		if st.Via != "" {
			why = "the " + strings.Join(l.scopes, ", ") + " link is off"
		}
		return &layerResult{Features: []Feature{}, Error: st.Name + ": " + why, State: st.State}
	}
	sib, err := c.conn(ctx, *l.app, l.scopes...)
	if err != nil {
		return &layerResult{Features: []Feature{}, Error: err.Error(), State: "error"}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	feats, err := l.fetch(ctx, &layerCtx{s: s, c: c, sib: sib, w: w, uid: uid})
	r := &layerResult{Features: feats}
	if err != nil {
		r.Error, r.State = l.app.name+": "+err.Error(), "error"
		if len(feats) == 0 {
			r.Features = []Feature{}
		}
		return r // errors are not kept: the next look tries again
	}
	r = capLayer(r)
	s.keepLayer(key, r)
	return r
}

// capLayer sorts a layer newest first and keeps it to maxFeatures.
func capLayer(r *layerResult) *layerResult {
	if r.Features == nil {
		r.Features = []Feature{}
	}
	sort.SliceStable(r.Features, func(i, j int) bool {
		a, b := r.Features[i], r.Features[j]
		if a.Date != b.Date {
			return a.Date > b.Date
		}
		return a.Time > b.Time
	})
	if len(r.Features) > maxFeatures {
		r.Features, r.Truncated = r.Features[:maxFeatures], true
	}
	return r
}

// ---- handlers ----

// handleLayers lists every layer, whether it is on for the person, and
// whether its app works for them.
func (s *Server) handleLayers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	c := s.clients(ctx, uid)
	type layerOut struct {
		*layerDef
		Enabled bool      `json:"on"`
		App     *appState `json:"app,omitempty"`
		Works   bool      `json:"works"`
	}
	out := []layerOut{}
	for _, l := range layers {
		o := layerOut{layerDef: l, Enabled: layerOn(c.st, l), Works: true}
		if s.cfg.DemoData && (l.app != nil || l.service != "") {
			st := appState{Slug: l.Group, Name: l.Group, Mode: modeCore, Via: modeCore, State: "on", On: l.scopes}
			o.App = &st
			out = append(out, o)
			continue
		}
		if l.service != "" {
			st := s.serviceState(ctx, c.u, l.service)
			o.App, o.Works = &st, st.Via != ""
		}
		if l.app != nil {
			st := c.status(ctx, *l.app)
			o.App = &st
			o.Works = st.Via != ""
			for _, sc := range l.scopes {
				if st.Via == modeCore && !st.Can(sc) {
					o.Works = false
				}
			}
		}
		out = append(out, o)
	}
	writeJSON(w, http.StatusOK, map[string]any{"layers": out, "core": s.core.Configured()})
}

func (s *Server) windowOf(r *http.Request) (window, error) {
	q := r.URL.Query()
	p := q.Get("period")
	if p == "" && (q.Get("from") != "" || q.Get("to") != "") {
		p = "custom"
	}
	if p == "" {
		p = s.settingsOf(r.Context(), actorID(r.Context())).Period
	}
	return windowFor(p, q.Get("from"), q.Get("to"))
}

// handleLayer reads one layer for the period (the map asks for each
// layer that is on, side by side, and draws them as they come).
func (s *Server) handleLayer(w http.ResponseWriter, r *http.Request) {
	l, ok := layerByKey(chiParam(r, "key"))
	if !ok {
		writeErr(w, http.StatusNotFound, "no such layer")
		return
	}
	win, err := s.windowOf(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	start := time.Now()
	res := s.readLayer(r.Context(), actorID(r.Context()), l, win, queryBool(r, "fresh"))
	writeJSON(w, http.StatusOK, map[string]any{"layer": l.Key, "from": win.From, "to": win.To, "features": res.Features, "truncated": res.Truncated,
		"error": res.Error, "state": res.State, "ms": time.Since(start).Milliseconds()})
}

// handleFeatures reads every layer that is on (or those asked for) at once:
// for the other apps (Pocket Day's "this day on the map", Pocket AI).
func (s *Server) handleFeatures(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	win, err := s.windowOf(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	want := map[string]bool{}
	for _, k := range strings.Split(r.URL.Query().Get("layers"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			want[k] = true
		}
	}
	feats, info := s.readLayers(ctx, uid, win, want)
	writeJSON(w, http.StatusOK, map[string]any{"from": win.From, "to": win.To, "features": s.absolute(feats), "layers": info})
}

// readLayers reads several layers side by side.
func (s *Server) readLayers(ctx context.Context, uid int64, win window, want map[string]bool) ([]Feature, map[string]any) {
	st := s.settingsOf(ctx, uid)
	var pick []*layerDef
	for _, l := range layers {
		if (len(want) == 0 && layerOn(st, l)) || want[l.Key] {
			pick = append(pick, l)
		}
	}
	res := make([]*layerResult, len(pick))
	var wg sync.WaitGroup
	for i, l := range pick {
		wg.Add(1)
		go func(i int, l *layerDef) {
			defer wg.Done()
			res[i] = s.readLayer(ctx, uid, l, win, false)
		}(i, l)
	}
	wg.Wait()
	feats := []Feature{}
	info := map[string]any{}
	for i, l := range pick {
		feats = append(feats, res[i].Features...)
		info[l.Key] = map[string]any{"count": len(res[i].Features), "error": res[i].Error, "truncated": res[i].Truncated}
	}
	sort.SliceStable(feats, func(i, j int) bool {
		if feats[i].Date != feats[j].Date {
			return feats[i].Date > feats[j].Date
		}
		return feats[i].Time > feats[j].Time
	})
	return feats, info
}

// handleDay is one day on the map, for Pocket Day: every dated layer
// that is on, plus the spots dated that day.
func (s *Server) handleDay(w http.ResponseWriter, r *http.Request) {
	d := chiParam(r, "date")
	if !validDate(d) || d == "" {
		writeErr(w, http.StatusBadRequest, "the day is YYYY-MM-DD")
		return
	}
	ctx := r.Context()
	uid := actorID(ctx)
	st := s.settingsOf(ctx, uid)
	want := map[string]bool{}
	for _, l := range layers {
		if l.Dated && layerOn(st, l) {
			want[l.Key] = true
		}
	}
	want["spots"] = true
	feats, info := s.readLayers(ctx, uid, window{From: d, To: d, Period: "custom"}, want)
	kept := []Feature{}
	for _, f := range feats {
		if f.Date == d || (f.End != "" && f.Date <= d && d <= f.End) {
			kept = append(kept, f)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": d, "features": s.absolute(kept), "layers": info,
		"url": strings.TrimRight(s.cfg.BaseURL, "/") + "/?period=custom&from=" + d + "&to=" + d})
}

// absolute makes Map's own links and thumbnails full addresses, for the
// other apps that show them.
func (s *Server) absolute(feats []Feature) []Feature {
	out := make([]Feature, len(feats))
	for i, f := range feats {
		if strings.HasPrefix(f.URL, "/") {
			f.URL = s.link(f.URL)
		}
		if strings.HasPrefix(f.Thumb, "/") {
			f.Thumb = s.link(f.Thumb)
		}
		out[i] = f
	}
	return out
}

// ---- small helpers for the layers ----

func validLatLng(lat, lng float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lng) && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180 && !(lat == 0 && lng == 0)
}

// latLng finds a coordinate pair in an app's JSON under the first names that have one.
func latLng(m map[string]any, pairs ...[2]string) (float64, float64, bool) {
	if len(pairs) == 0 {
		pairs = [][2]string{{"lat", "lng"}, {"lat", "lon"}, {"latitude", "longitude"}}
	}
	for _, p := range pairs {
		a, okA := m[p[0]]
		b, okB := m[p[1]]
		if !okA || !okB || a == nil || b == nil {
			continue
		}
		lat, lng := num(m, p[0]), num(m, p[1])
		if validLatLng(lat, lng) {
			return lat, lng, true
		}
	}
	return 0, 0, false
}

// lineOf reads a line in any of the usual shapes: [[lat,lng,…],…],
// [{lat,lng},…] or a GeoJSON LineString ([lng,lat] pairs).
func lineOf(v any) [][2]float64 {
	out := [][2]float64{}
	switch t := v.(type) {
	case []any:
		for _, p := range t {
			switch q := p.(type) {
			case []any:
				if len(q) >= 2 {
					lat, _ := q[0].(float64)
					lng, _ := q[1].(float64)
					if validLatLng(lat, lng) {
						out = append(out, [2]float64{round6(lat), round6(lng)})
					}
				}
			case map[string]any:
				if lat, lng, ok := latLng(q); ok {
					out = append(out, [2]float64{round6(lat), round6(lng)})
				}
			}
		}
	case map[string]any:
		if c, ok := t["coordinates"].([]any); ok {
			for _, p := range c {
				if q, ok := p.([]any); ok && len(q) >= 2 {
					lng, _ := q[0].(float64)
					lat, _ := q[1].(float64)
					if validLatLng(lat, lng) {
						out = append(out, [2]float64{round6(lat), round6(lng)})
					}
				}
			}
		}
	}
	return out
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// localDay is the local YYYY-MM-DD and HH:MM of a timestamp or unix seconds.
func localDay(v any) (string, string) {
	var t time.Time
	switch x := v.(type) {
	case string:
		if x == "" {
			return "", ""
		}
		for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04"} {
			if p, err := time.ParseInLocation(f, x, time.Local); err == nil {
				t = p
				break
			}
		}
		if t.IsZero() {
			return day10(x), ""
		}
	case float64:
		if x < 1e9 {
			return "", ""
		}
		if x > 1e12 {
			x /= 1000
		}
		t = time.Unix(int64(x), 0)
	default:
		return "", ""
	}
	t = t.In(time.Local)
	return t.Format("2006-01-02"), t.Format("15:04")
}

func fmtKm(m float64) string {
	if m <= 0 {
		return ""
	}
	if m < 1000 {
		return fmt.Sprintf("%.0f m", m)
	}
	return fmt.Sprintf("%.1f km", m/1000)
}

// thinLine keeps a line to about n points (Douglas–Peucker, then even steps).
func thinLine(l [][2]float64, n int) [][2]float64 {
	if len(l) <= n {
		return l
	}
	pts := make([]store.Pt, len(l))
	for i, p := range l {
		pts[i] = store.Pt{Lat: p[0], Lng: p[1]}
	}
	pts = geoThin(pts, n)
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		out[i] = [2]float64{round6(p.Lat), round6(p.Lng)}
	}
	return out
}
