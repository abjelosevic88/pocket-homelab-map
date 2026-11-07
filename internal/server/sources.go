package server

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// ---- every layer, and how each one is read ----

// The colours are the map's own (one per layer, the same in light and
// dark); the icon names are in web/src/components/icons.tsx.
var layers = []*layerDef{
	{Key: "spots", Name: "Your spots", Desc: "The pins you put on the map yourself", Icon: "pin", Color: "#1f7a8c", On: true, fetch: ownSpots},
	{Key: "lines", Name: "Your lines", Desc: "Lines you drew or brought from a GPX, KML or GeoJSON file", Icon: "pen", Color: "#7c3aed", On: true, fetch: ownLines},

	{Key: "movement.tracks", Name: "Where you went", Desc: "Every journey Pocket Movement recorded, coloured by how you travelled", Group: "movement", Icon: "route", Color: "#2563eb", Dated: true, On: true,
		app: &appMovement, scopes: []string{scopeMovementRead}, fetch: movementTracks},
	{Key: "movement.visits", Name: "Where you stopped", Desc: "The places you stayed a while, with how long", Group: "movement", Icon: "stop", Color: "#0891b2", Dated: true, On: false,
		app: &appMovement, scopes: []string{scopeMovementRead}, fetch: movementVisits},
	{Key: "places", Name: "Your places", Desc: "Restaurants, sights and stays from Pocket Places: where you have been and where you want to go", Group: "places", Icon: "star", Color: "#e11d48", On: true,
		app: &appPlaces, scopes: []string{scopePlacesRead}, fetch: placesPlaces},
	{Key: "trails.routes", Name: "Trail routes", Desc: "Your hiking, running and cycling routes from Pocket Trails", Group: "trails", Icon: "mountain", Color: "#2e6b4a", On: true,
		app: &appTrails, scopes: []string{scopeTrailsRead}, fetch: trailsRoutes},
	{Key: "trails.outings", Name: "Outings", Desc: "Hikes and rides you planned or made, on the day", Group: "trails", Icon: "flag", Color: "#16a34a", Dated: true, On: true,
		app: &appTrails, scopes: []string{scopeTrailsRead}, fetch: trailsOutings},
	{Key: "travel.trips", Name: "Trips", Desc: "Where your trips in Pocket Travel went, for the days they lasted", Group: "travel", Icon: "plane", Color: "#ea580c", Dated: true, On: true,
		app: &appTravel, scopes: []string{scopeTripsRead}, fetch: travelTrips},
	{Key: "photos", Name: "Photos", Desc: "Photos from Immich that know where they were taken", Group: "immich", Icon: "camera", Color: "#c026d3", Dated: true, On: true,
		service: "immich", fetch: immichPhotos},
	{Key: "money.payments", Name: "Payments", Desc: "Where you paid for things, from Pocket Money", Group: "money", Icon: "wallet", Color: "#d97706", Dated: true, On: false,
		app: &appMoney, scopes: []string{scopeTxRead}, fetch: moneyPayments},
	{Key: "garage.fuel", Name: "Fuel stops", Desc: "Where you filled up, from Pocket Garage", Group: "garage", Icon: "fuel", Color: "#64748b", Dated: true, On: false,
		app: &appGarage, scopes: []string{scopeVehiclesRead}, fetch: garageFuel},
	{Key: "league.games", Name: "Games and matches", Desc: "Where your games in Pocket League are played", Group: "league", Icon: "ball", Color: "#4f46e5", Dated: true, On: false,
		app: &appLeague, scopes: []string{scopeLeagueRead}, fetch: leagueGames},
	{Key: "weather.places", Name: "Weather places", Desc: "The places you follow in Pocket Weather", Group: "weather", Icon: "sun", Color: "#0ea5e9", On: false,
		app: &appWeather, scopes: []string{scopeWeatherRead}, fetch: weatherPlaces},
}

// ---- yours ----

func ownSpots(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	list, err := lc.s.store.ListSpots(ctx, lc.uid, store.SpotFilter{})
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, p := range list {
		out = append(out, spotFeature(p))
	}
	return out, nil
}

func spotFeature(p *store.Spot) Feature {
	f := Feature{ID: "spots:" + itoa(p.ID), Layer: "spots", Kind: "point", Icon: p.Kind, Title: p.Name, Sub: joinNonEmpty(" · ", p.List, p.Address),
		Lat: p.Lat, Lng: p.Lng, Date: p.Date, URL: "/?f=spots:" + itoa(p.ID)}
	if p.Note != "" {
		f.Facts = append(f.Facts, clip(p.Note, 140))
	}
	return f
}

func ownLines(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	list, err := lc.s.store.ListLines(ctx, lc.uid, store.SpotFilter{})
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, l := range list {
		if f, ok := lineFeature(l); ok {
			out = append(out, f)
		}
	}
	return out, nil
}

func lineFeature(l *store.Line) (Feature, bool) {
	if len(l.Line) < 2 {
		return Feature{}, false
	}
	f := Feature{ID: "lines:" + itoa(l.ID), Layer: "lines", Kind: "line", Icon: "pen", Title: l.Name, Sub: l.List, Lat: l.Line[0][0], Lng: l.Line[0][1],
		Line: l.Line, Date: l.Date, Color: l.Color, URL: "/?f=lines:" + itoa(l.ID)}
	if d := fmtKm(l.DistanceM); d != "" {
		f.Facts = append(f.Facts, d)
	}
	return f, true
}

// ---- Pocket Movement ----

var modeWords = map[string]string{"walking": "Walk", "running": "Run", "cycling": "Bike ride", "driving": "Drive", "bus": "Bus", "train": "Train",
	"boat": "Boat", "flying": "Flight", "unknown": "Journey"}

var modeColor = map[string]string{"walking": "#16a34a", "running": "#65a30d", "cycling": "#0891b2", "driving": "#2563eb", "bus": "#7c3aed",
	"train": "#c026d3", "boat": "#0e7490", "flying": "#e11d48"}

// movementRange is the from/to Movement understands (all = since 2010).
func movementRange(w window) url.Values {
	from, to := w.From, w.To
	if from == "" {
		from = "2010-01-01"
	}
	if to == "" {
		to = store.Today()
	}
	return url.Values{"from": {from}, "to": {to}}
}

func movementTracks(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/map", movementRange(lc.w))
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	out := []Feature{}
	for _, t := range rows(m, "tracks") {
		line := decodePolyline(str(t, "polyline"))
		if len(line) < 2 {
			continue
		}
		mode := firstNonEmpty(str(t, "mode"), "unknown")
		date, at := localDay(t["start_ts"])
		_, until := localDay(t["end_ts"])
		f := Feature{ID: "movement.tracks:" + idOf(t), Layer: "movement.tracks", Kind: "line", Icon: "mode-" + mode,
			Title: firstNonEmpty(modeWords[mode], "Journey"), Lat: line[0][0], Lng: line[0][1], Line: line, Date: date, Time: at,
			Color: modeColor[mode], URL: lc.open("/timeline/" + date)}
		if at != "" && until != "" {
			f.Sub = at + "–" + until
		}
		if d := fmtKm(num(t, "distance")); d != "" {
			f.Facts = append(f.Facts, d)
		}
		if up := num(t, "elevation_gain"); up >= 20 {
			f.Facts = append(f.Facts, fmt.Sprintf("%.0f m up", up))
		}
		if c := str(t, "countries"); c != "" && strings.Contains(c, ",") {
			f.Facts = append(f.Facts, c)
		}
		out = append(out, f)
	}
	return out, nil
}

func movementVisits(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	q := movementRange(lc.w)
	q.Set("limit", "3000")
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/visits", q)
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, it := range rows(v, "visits") {
		lat, lng, ok := latLng(it)
		pl := obj(it, "place")
		if !ok {
			if lat, lng, ok = latLng(pl); !ok {
				continue
			}
		}
		date, at := localDay(it["start_ts"])
		if date == "" {
			date, at = localDay(it["started_at"])
		}
		_, until := localDay(firstNonNil(it["end_ts"], it["ended_at"]))
		f := Feature{ID: "movement.visits:" + idOf(it), Layer: "movement.visits", Kind: "point", Icon: "stop",
			Title: firstNonEmpty(str(it, "name"), str(pl, "name"), "A stop"), Sub: joinNonEmpty(", ", str(pl, "city"), str(pl, "country")),
			Lat: lat, Lng: lng, Date: date, Time: at, URL: lc.open("/timeline/" + date)}
		if at != "" && until != "" {
			f.Facts = append(f.Facts, at+"–"+until)
		}
		if mins := num(it, "duration"); mins > 0 {
			f.Facts = append(f.Facts, minutesWords(int(mins)))
		}
		out = append(out, f)
	}
	return out, nil
}

func minutesWords(m int) string {
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

// decodePolyline reads a Google encoded polyline (precision 1e5).
func decodePolyline(s string) [][2]float64 {
	out := [][2]float64{}
	var lat, lng int
	for i := 0; i < len(s); {
		var d [2]int
		for k := 0; k < 2; k++ {
			shift, res := 0, 0
			for i < len(s) {
				b := int(s[i]) - 63
				i++
				res |= (b & 0x1f) << shift
				shift += 5
				if b < 0x20 {
					break
				}
			}
			if res&1 != 0 {
				d[k] = ^(res >> 1)
			} else {
				d[k] = res >> 1
			}
		}
		lat += d[0]
		lng += d[1]
		out = append(out, [2]float64{float64(lat) / 1e5, float64(lng) / 1e5})
	}
	return out
}

// ---- Pocket Places ----

var placeIcon = map[string]string{"restaurant": "food", "cafe": "coffee", "bar": "food", "bakery": "food", "street_food": "food", "dessert": "food",
	"market": "shop", "shop": "shop", "museum": "culture", "sight": "culture", "park": "nature", "viewpoint": "view", "beach": "nature",
	"nature": "nature", "activity": "sport", "hotel": "home"}

func placesPlaces(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/places", url.Values{"limit": {"5000"}})
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, p := range rows(v, "places") {
		lat, lng, ok := latLng(p)
		if !ok {
			continue
		}
		status := str(p, "status")
		f := Feature{ID: "places:" + idOf(p), Layer: "places", Kind: "point", Icon: firstNonEmpty(placeIcon[str(p, "kind")], "star"),
			Title: str(p, "name"), Sub: joinNonEmpty(", ", str(p, "city"), str(p, "country")), Lat: lat, Lng: lng,
			Date: day10(p["last_visit"]), URL: lc.open("/places/" + idOf(p))}
		if status == "want" {
			f.Facts = append(f.Facts, "Want to go")
			f.Color = "#f59e0b"
		} else if n := num(p, "visits"); n > 0 {
			f.Facts = append(f.Facts, fmt.Sprintf("Been %d×", int(n)))
		}
		if r := num(p, "rating"); r > 0 {
			f.Facts = append(f.Facts, strings.Repeat("★", int(r)))
		}
		if fav, _ := p["favourite"].(bool); fav {
			f.Facts = append(f.Facts, "Favourite")
		}
		out = append(out, f)
	}
	return out, nil
}

// ---- Pocket Trails ----

var trailWords = map[string]string{"hike": "Hike", "walk": "Walk", "run": "Run", "bike": "Bike ride", "gravel": "Gravel ride", "mtb": "Mountain bike", "ski": "Ski tour", "other": "Outing"}

func trailsRoutes(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/routes", nil)
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, r := range rows(v, "routes") {
		line := lineOf(r["preview"])
		lat, lng, ok := latLng(r, [2]string{"start_lat", "start_lng"})
		if len(line) < 2 && !ok {
			continue
		}
		if !ok {
			lat, lng = line[0][0], line[0][1]
		}
		f := Feature{ID: "trails.routes:" + idOf(r), Layer: "trails.routes", Kind: "line", Icon: "mountain", Title: str(r, "name"),
			Sub: joinNonEmpty(" · ", trailWords[str(r, "activity")], str(r, "region")), Lat: lat, Lng: lng, Line: line,
			Date: day10(r["last_done"]), URL: lc.open("/routes/" + idOf(r))}
		if len(line) < 2 {
			f.Kind, f.Line = "point", nil
		}
		f.Facts = trailFacts(r)
		if n := num(r, "done"); n > 0 {
			f.Facts = append(f.Facts, fmt.Sprintf("Done %d×", int(n)))
		}
		out = append(out, f)
	}
	return out, nil
}

func trailFacts(r map[string]any) []string {
	var out []string
	if d := fmtKm(num(r, "distance_m")); d != "" {
		out = append(out, d)
	}
	if up := num(r, "gain_m"); up >= 10 {
		out = append(out, fmt.Sprintf("%.0f m up", up))
	}
	if m := num(r, "minutes"); m > 0 {
		out = append(out, "about "+minutesWords(int(m)))
	}
	return out
}

var outingWords = map[string]string{"planned": "Planned", "out": "Out now", "done": "Done", "cancelled": "Called off"}

func trailsOutings(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	q := url.Values{"status": {"planned,out,done"}, "limit": {"2000"}}
	if lc.w.From != "" {
		q.Set("from", lc.w.From)
	}
	if lc.w.To != "" {
		q.Set("to", lc.w.To)
	}
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/outings", q)
	if err != nil {
		return nil, err
	}
	list := rows(v, "outings")
	if len(list) == 0 {
		return []Feature{}, nil
	}
	lines := map[string][][2]float64{}
	if rv, err := getJSONFrom(ctx, lc.sib, "/api/v1/routes", nil); err == nil {
		for _, r := range rows(rv, "routes") {
			lines[idOf(r)] = lineOf(r["preview"])
		}
	}
	out := []Feature{}
	for _, o := range list {
		date := day10(o["date"])
		if !lc.w.has(date) {
			continue
		}
		rid := str(o, "route_id")
		line := lines[rid]
		lat, lng, ok := latLng(o, [2]string{"start_lat", "start_lng"})
		if !ok && len(line) > 0 {
			lat, lng, ok = line[0][0], line[0][1], true
		}
		if !ok {
			continue
		}
		f := Feature{ID: "trails.outings:" + idOf(o), Layer: "trails.outings", Kind: "point", Icon: "flag",
			Title: firstNonEmpty(str(o, "title"), str(o, "route_name"), trailWords[str(o, "activity")]), Sub: outingWords[str(o, "status")],
			Lat: lat, Lng: lng, Date: date, Time: str(o, "start_time"), URL: lc.open("/outings/" + idOf(o))}
		if len(line) >= 2 {
			f.Kind, f.Line = "line", line
		}
		if name := str(o, "route_name"); name != "" && name != f.Title {
			f.Facts = append(f.Facts, name)
		}
		f.Facts = append(f.Facts, trailFacts(o)...)
		out = append(out, f)
	}
	return out, nil
}

// ---- Pocket Travel ----

func travelTrips(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/trips", nil)
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, t := range rows(v, "trips") {
		lat, lng, ok := latLng(t)
		if !ok {
			continue
		}
		from, to := day10(t["start_date"]), day10(t["end_date"])
		if from == "" || !lc.w.overlaps(from, to) {
			continue
		}
		f := Feature{ID: "travel.trips:" + idOf(t), Layer: "travel.trips", Kind: "point", Icon: "plane", Title: firstNonEmpty(str(t, "name"), str(t, "destination")),
			Sub: str(t, "destination"), Lat: lat, Lng: lng, Date: from, End: to, Color: str(t, "color"), URL: lc.open("/trips/" + idOf(t))}
		if f.Sub == f.Title {
			f.Sub = ""
		}
		if to != "" && to != from {
			f.Facts = append(f.Facts, from+" – "+to)
		}
		out = append(out, f)
	}
	return out, nil
}

// ---- Pocket Money ----

func moneyPayments(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	q := movementRange(lc.w)
	q.Set("limit", "999")
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/places", q)
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, it := range rows(v, "items") {
		lat, lng, ok := latLng(it)
		if !ok {
			continue
		}
		date := day10(it["date"])
		at := ""
		if known, _ := it["time_known"].(bool); known {
			at = hhmm5(str(it, "time"))
		}
		f := Feature{ID: "money.payments:" + idOf(it), Layer: "money.payments", Kind: "point", Icon: "wallet",
			Title: firstNonEmpty(str(it, "shop"), str(it, "payee"), str(it, "description"), "A payment"), Sub: joinNonEmpty(" · ", str(it, "category"), str(it, "city")),
			Lat: lat, Lng: lng, Date: date, Time: at, URL: str(it, "url")}
		if a := moneyText(num(it, "amount"), str(it, "currency")); a != "" {
			f.Facts = append(f.Facts, a)
		}
		out = append(out, f)
	}
	return out, nil
}

func hhmm5(v string) string {
	if len(v) >= 5 && v[2] == ':' {
		return v[:5]
	}
	return ""
}

// moneyText writes an amount in minor units ("-2350", "BAM") as "−23.50 BAM".
func moneyText(minor float64, cur string) string {
	if minor == 0 {
		return ""
	}
	sign := ""
	if minor < 0 {
		sign, minor = "−", -minor
	}
	return strings.TrimSpace(fmt.Sprintf("%s%.2f %s", sign, minor/100, cur))
}

// ---- Pocket Garage ----

func garageFuel(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/vehicles", url.Values{"bare": {"1"}})
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, car := range rows(v, "vehicles") {
		vid := idOf(car)
		fv, err := getJSONFrom(ctx, lc.sib, "/api/v1/vehicles/"+vid+"/fuel", nil)
		if err != nil {
			return out, err
		}
		name := firstNonEmpty(str(car, "name"), joinNonEmpty(" ", str(car, "make"), str(car, "model")), "Your car")
		for _, it := range rows(fv, "fuel", "records") {
			lat, lng, ok := latLng(it)
			date := day10(it["date"])
			if !ok || !lc.w.has(date) && lc.w.From != "" {
				continue
			}
			f := Feature{ID: "garage.fuel:" + vid + "-" + idOf(it), Layer: "garage.fuel", Kind: "point", Icon: "fuel",
				Title: firstNonEmpty(str(it, "station"), "Fuel"), Sub: name, Lat: lat, Lng: lng, Date: date, URL: lc.open("/vehicles/" + vid + "/fuel")}
			if l := num(it, "volume"); l > 0 {
				f.Facts = append(f.Facts, strconv.FormatFloat(l, 'f', 1, 64)+" l")
			}
			if c := num(it, "cost"); c > 0 {
				f.Facts = append(f.Facts, strings.TrimSpace(strconv.FormatFloat(c, 'f', 2, 64)+" "+str(it, "currency")))
			}
			out = append(out, f)
		}
	}
	return out, nil
}

// ---- Pocket League ----

func leagueGames(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	q := url.Values{"limit": {"2000"}}
	if lc.w.From != "" {
		q.Set("from", lc.w.From)
	}
	if lc.w.To != "" {
		q.Set("to", lc.w.To)
	}
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/games", q)
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, g := range rows(v, "games") {
		lat, lng, ok := latLng(g, [2]string{"venue_lat", "venue_lon"})
		if !ok {
			continue
		}
		date, at := localDay(g["starts_at"])
		if lc.w.From != "" && !lc.w.has(date) {
			continue
		}
		f := Feature{ID: "league.games:" + idOf(g), Layer: "league.games", Kind: "point", Icon: "ball",
			Title: firstNonEmpty(str(g, "title"), str(g, "group_name"), "A game"), Sub: joinNonEmpty(" · ", str(g, "group_name"), str(g, "venue_name")),
			Lat: lat, Lng: lng, Date: date, Time: at, Color: str(g, "group_color"), URL: lc.open("/games/" + idOf(g))}
		if f.Sub == f.Title {
			f.Sub = str(g, "venue_name")
		}
		if a := str(g, "venue_address"); a != "" {
			f.Facts = append(f.Facts, a)
		}
		out = append(out, f)
	}
	return out, nil
}

// ---- Pocket Weather ----

func weatherPlaces(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	v, err := getJSONFrom(ctx, lc.sib, "/api/v1/locations", nil)
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, p := range rows(v, "locations") {
		lat, lng, ok := latLng(p, [2]string{"lat", "lon"})
		if !ok {
			continue
		}
		f := Feature{ID: "weather.places:" + idOf(p), Layer: "weather.places", Kind: "point", Icon: "sun", Title: str(p, "name"),
			Sub: joinNonEmpty(", ", str(p, "region"), str(p, "country")), Lat: lat, Lng: lng, URL: lc.open("/places/" + idOf(p))}
		if home, _ := p["is_home"].(bool); home {
			f.Facts = append(f.Facts, "Home")
		}
		out = append(out, f)
	}
	return out, nil
}

// ---- Immich (photos) ----

// photoWindow keeps the photo layer to a year at a time (newest first):
// Immich is asked page by page, and a map of ten thousand dots says little.
func photoWindow(w window) (time.Time, time.Time) {
	to := w.end()
	from := w.start()
	if w.From == "" || to.Sub(from) > 366*24*time.Hour {
		from = to.AddDate(-1, 0, 0)
	}
	return from, to
}

func immichPhotos(ctx context.Context, lc *layerCtx) ([]Feature, error) {
	ic, public, err := lc.s.immichFor(ctx, lc.uid)
	if err != nil {
		return nil, err
	}
	from, to := photoWindow(lc.w)
	assets, err := ic.Search(ctx, from, to, 6000)
	if err != nil {
		return nil, err
	}
	out := []Feature{}
	for _, a := range assets {
		if a.Lat == nil || a.Lng == nil || !validLatLng(*a.Lat, *a.Lng) {
			continue
		}
		date, at := "", ""
		if len(a.TakenAt) >= 16 {
			date, at = a.TakenAt[:10], a.TakenAt[11:16]
		}
		f := Feature{ID: "photos:" + a.ID, Layer: "photos", Kind: "point", Icon: "camera", Title: firstNonEmpty(joinNonEmpty(", ", a.City, a.Country), "A photo"),
			Sub: a.FileName, Lat: *a.Lat, Lng: *a.Lng, Date: date, Time: at, Thumb: "/api/v1/photos/" + url.PathEscape(a.ID) + "/thumb"}
		if public != "" {
			f.URL = strings.TrimRight(public, "/") + "/photos/" + a.ID
		}
		if a.Type == "VIDEO" {
			f.Facts = append(f.Facts, joinNonEmpty(" ", "Video", a.Duration))
		}
		if a.Favorite {
			f.Facts = append(f.Facts, "Favourite")
		}
		out = append(out, f)
	}
	return out, nil
}

func firstNonNil(v ...any) any {
	for _, x := range v {
		if x != nil {
			return x
		}
	}
	return nil
}
