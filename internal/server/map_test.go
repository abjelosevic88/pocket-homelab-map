package server

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abjelosevic88/pocket-homelab-map/internal/config"
)

const testGPX = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test" xmlns="http://www.topografix.com/GPX/1/1">
  <metadata><name>Trebević loop</name></metadata>
  <wpt lat="43.8256" lon="18.4524"><name>Summit</name><sym>Summit</sym></wpt>
  <wpt lat="43.8460" lon="18.4490"><name>Drinking water</name></wpt>
  <trk><name>Trebević loop</name><trkseg>
    <trkpt lat="43.8467" lon="18.4486"></trkpt>
    <trkpt lat="43.8421" lon="18.4529"></trkpt>
    <trkpt lat="43.8372" lon="18.4561"></trkpt>
    <trkpt lat="43.8256" lon="18.4524"></trkpt>
  </trkseg></trk>
</gpx>`

func upload(a *app, tok, path, name, body string) map[string]any {
	a.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write([]byte(body))
	_ = mw.Close()
	req, _ := http.NewRequest("POST", a.url+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != 200 {
		a.t.Fatalf("upload %s → %d %v", path, res.StatusCode, out)
	}
	return out
}

// Everything is per person: Bob never sees, changes or removes Alice's
// spots, lines or views — they are simply not there for him (404).
func TestPerPersonIsolation(t *testing.T) {
	a := newApp(t, nil)
	spot := a.ok(a.alice, "POST", "/api/v1/spots", map[string]any{"name": "Kawa", "kind": "coffee", "lat": 43.8578, "lng": 18.4166, "list": "Coffee"})
	line := a.ok(a.alice, "POST", "/api/v1/lines", map[string]any{"name": "Walk", "line": [][2]float64{{43.85, 18.41}, {43.86, 18.42}}})
	view := a.ok(a.alice, "POST", "/api/v1/views", map[string]any{"name": "Coffee", "layers": []string{"spots", "places", "nope"}, "period": "30d"})
	if got := view["layers"].([]any); len(got) != 2 {
		t.Fatalf("unknown layers kept: %v", got)
	}
	for _, p := range []string{"/api/v1/spots/" + id(spot), "/api/v1/lines/" + id(line)} {
		a.expect(404, a.bob, "GET", p, nil)
		a.expect(404, a.bob, "PUT", p, map[string]any{"name": "mine now"})
		a.expect(404, a.bob, "DELETE", p, nil)
	}
	a.expect(404, a.bob, "PUT", "/api/v1/views/"+id(view), map[string]any{"name": "x"})
	a.expect(404, a.bob, "DELETE", "/api/v1/views/"+id(view), nil)
	if l := a.list(a.bob, "/api/v1/spots"); len(l) != 0 {
		t.Fatalf("bob sees %d spots", len(l))
	}
	if l := a.list(a.bob, "/api/v1/lists"); len(l) != 0 {
		t.Fatalf("bob sees lists %v", l)
	}
	if l := a.list(a.alice, "/api/v1/spots"); len(l) != 1 {
		t.Fatalf("alice has %d spots", len(l))
	}
	feats := a.ok(a.bob, "GET", "/api/v1/layers/spots", nil)["features"].([]any)
	if len(feats) != 0 {
		t.Fatal("bob's spot layer shows alice's spot")
	}
	feats = a.ok(a.alice, "GET", "/api/v1/layers/lines", nil)["features"].([]any)
	if len(feats) != 1 || feats[0].(map[string]any)["kind"] != "line" {
		t.Fatalf("alice's lines layer: %v", feats)
	}
	// a bad spot is a 400 with a reason
	a.expect(400, a.alice, "POST", "/api/v1/spots", map[string]any{"name": "Nowhere"})
	a.expect(400, a.alice, "POST", "/api/v1/spots", map[string]any{"name": "x", "lat": 95, "lng": 10})
	a.expect(400, a.alice, "POST", "/api/v1/spots", map[string]any{"name": "x", "lat": 1, "lng": 1, "kind": "volcano"})
}

func TestSettingsPerPerson(t *testing.T) {
	a := newApp(t, nil)
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"map_style": "topo", "layers": map[string]bool{"places": false, "garage.fuel": true, "bogus": true}, "period": "year"})
	al := a.ok(a.alice, "GET", "/api/v1/settings", nil)
	if al["map_style"] != "topo" || al["period"] != "year" {
		t.Fatalf("alice: %v %v", al["map_style"], al["period"])
	}
	if l := al["layers"].(map[string]any); len(l) != 2 || l["garage.fuel"] != true {
		t.Fatalf("alice layers %v", l)
	}
	bob := a.ok(a.bob, "GET", "/api/v1/settings", nil)
	if bob["map_style"] != "streets" || bob["period"] != "30d" {
		t.Fatalf("bob got alice's settings: %v %v", bob["map_style"], bob["period"])
	}
	a.expect(400, a.alice, "PUT", "/api/v1/settings", map[string]any{"map_style": "watercolour"})
	a.expect(400, a.alice, "PUT", "/api/v1/settings", map[string]any{"period": "custom"})
	// layers on and off follow the person
	ls := a.ok(a.alice, "GET", "/api/v1/layers", nil)["layers"].([]any)
	for _, x := range ls {
		l := x.(map[string]any)
		if l["key"] == "places" && l["on"] != false || l["key"] == "garage.fuel" && l["on"] != true {
			t.Fatalf("layer %v on=%v", l["key"], l["on"])
		}
	}
}

// A map file twice is the same as once; an export brought back twice too.
func TestImportFileAndExportIdempotent(t *testing.T) {
	a := newApp(t, nil)
	out := upload(a, a.alice, "/api/v1/import/file", "trebevic.gpx", testGPX)
	if out["lines"].(float64) != 1 || out["spots"].(float64) != 2 || out["list"] != "trebevic" {
		t.Fatalf("first import: %v", out)
	}
	out = upload(a, a.alice, "/api/v1/import/file", "trebevic.gpx", testGPX)
	if out["lines"].(float64) != 0 || out["spots"].(float64) != 0 || out["same"].(float64) != 3 {
		t.Fatalf("second import: %v", out)
	}
	a.ok(a.alice, "POST", "/api/v1/views", map[string]any{"name": "Hikes", "layers": []string{"lines"}, "period": "all"})
	req, _ := http.NewRequest("GET", a.url+"/api/v1/export.json", nil)
	req.Header.Set("Authorization", "Bearer "+a.alice)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	_ = json.NewDecoder(res.Body).Decode(&doc)
	res.Body.Close()
	if len(doc["spots"].([]any)) != 2 || len(doc["lines"].([]any)) != 1 || len(doc["views"].([]any)) != 1 {
		t.Fatalf("export: %v", doc)
	}
	first := a.ok(a.bob, "POST", "/api/v1/import", doc)
	if ad := first["added"].(map[string]any); ad["spots"].(float64) != 2 || ad["lines"].(float64) != 1 || ad["views"].(float64) != 1 {
		t.Fatalf("bob first import: %v", first)
	}
	second := a.ok(a.bob, "POST", "/api/v1/import", doc)
	if len(second["added"].(map[string]any)) != 0 || second["same"].(float64) != 4 {
		t.Fatalf("bob second import: %v", second)
	}
	if l := a.list(a.alice, "/api/v1/spots"); len(l) != 2 {
		t.Fatalf("alice now has %d spots", len(l))
	}
	// GPX and GeoJSON downloads
	for _, p := range []string{"/api/v1/export.gpx", "/api/v1/export.geojson?list=trebevic"} {
		req, _ := http.NewRequest("GET", a.url+p, nil)
		req.Header.Set("Authorization", "Bearer "+a.bob)
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("%s: %v %v", p, err, res.StatusCode)
		}
		res.Body.Close()
	}
}

func TestLinkScopes(t *testing.T) {
	cases := []struct {
		scopes []string
		method string
		path   string
		want   bool
	}{
		{[]string{"map:read"}, "GET", "/api/v1/spots", true},
		{[]string{"map:read"}, "GET", "/api/v1/day/2026-11-07", true},
		{[]string{"map:read"}, "GET", "/api/v1/layers/movement.tracks", true},
		{[]string{"map:read"}, "GET", "/api/v1/features", true},
		{[]string{"map:read"}, "POST", "/api/v1/spots", false},
		{[]string{"map:write"}, "POST", "/api/v1/spots", true},
		{[]string{"map:write"}, "DELETE", "/api/v1/lines/3", true},
		{[]string{"map:write"}, "GET", "/api/v1/spots", false},
		{[]string{"map:read", "map:write"}, "PUT", "/api/v1/views/1", false},
		{[]string{"map:read", "map:write"}, "GET", "/api/v1/settings", false},
		{[]string{"map:read", "map:write"}, "GET", "/api/v1/photos/abc/thumb", false},
		{[]string{"map:read", "map:write"}, "POST", "/api/v1/spots/1/place", false},
		{nil, "GET", "/api/v1/auth/me", true},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, c.path, nil)
		if got := linkAllows(c.scopes, r); got != c.want {
			t.Errorf("%v %s %s = %v, want %v", c.scopes, c.method, c.path, got, c.want)
		}
	}
	// a link app may change only what it added itself
	ctx := context.WithValue(context.Background(), linkAppKey, "day")
	if mineToChange(ctx, "") || !mineToChange(ctx, "day") || mineToChange(ctx, "trails") || !mineToChange(context.Background(), "day") {
		t.Fatal("mineToChange")
	}
}

func TestWindows(t *testing.T) {
	for _, p := range []string{"today", "7d", "30d", "90d", "year", "all"} {
		w, err := windowFor(p, "", "")
		if err != nil {
			t.Fatal(p, err)
		}
		if p == "all" && (w.From != "" || !w.has("1999-01-01")) {
			t.Fatal("all", w)
		}
		if p == "7d" && w.days() != 7 {
			t.Fatal("7d is", w.days(), "days")
		}
	}
	w, err := windowFor("custom", "2026-05-10", "2026-05-01")
	if err != nil || w.From != "2026-05-01" || w.To != "2026-05-10" || !w.has("2026-05-05") || w.has("2026-05-11") {
		t.Fatal("custom", w, err)
	}
	if !w.overlaps("2026-04-28", "2026-05-02") || w.overlaps("2026-05-11", "2026-05-12") {
		t.Fatal("overlaps")
	}
	if _, err := windowFor("custom", "", ""); err == nil {
		t.Fatal("custom without days")
	}
}

func TestPolylineAndShapes(t *testing.T) {
	got := decodePolyline("_p~iF~ps|U_ulLnnqC_mqNvxq`@")
	want := [][2]float64{{38.5, -120.2}, {40.7, -120.95}, {43.252, -126.453}}
	if len(got) != 3 {
		t.Fatal(got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("point %d: %v want %v", i, got[i], want[i])
		}
	}
	if l := lineOf([]any{[]any{43.1, 18.1, nil}, map[string]any{"lat": 43.2, "lng": 18.2}}); len(l) != 2 {
		t.Fatal("lineOf rows", l)
	}
	if l := lineOf(map[string]any{"type": "LineString", "coordinates": []any{[]any{18.1, 43.1}, []any{18.2, 43.2}}}); len(l) != 2 || l[0][0] != 43.1 {
		t.Fatal("lineOf geojson", l)
	}
	if _, _, ok := latLng(map[string]any{"lat": nil, "lng": nil}); ok {
		t.Fatal("nil coordinates")
	}
	if lat, lng, ok := latLng(map[string]any{"venue_lat": 43.0, "venue_lon": 18.0}, [2]string{"venue_lat", "venue_lon"}); !ok || lat != 43 || lng != 18 {
		t.Fatal("venue")
	}
}

// With DEMO_DATA every layer of the other apps is made up, and the owner
// has spots, lines and views of their own.
func TestDemoLayers(t *testing.T) {
	a := newApp(t, func(c *config.Config) { c.DemoData = true })
	if err := a.s.seedDemo(context.Background(), a.ids["Alice"]); err != nil {
		t.Fatal(err)
	}
	for _, l := range layers {
		res := a.ok(a.alice, "GET", "/api/v1/layers/"+l.Key+"?period=90d", nil)
		if f, _ := res["features"].([]any); len(f) == 0 {
			t.Errorf("demo layer %s is empty (%v)", l.Key, res["error"])
		}
	}
	day := a.ok(a.alice, "GET", "/api/v1/day/"+ago(3), nil)
	if f, _ := day["features"].([]any); len(f) == 0 {
		t.Error("demo day is empty")
	}
	if v := a.list(a.alice, "/api/v1/views"); len(v) != 3 {
		t.Errorf("demo views: %d", len(v))
	}
}
