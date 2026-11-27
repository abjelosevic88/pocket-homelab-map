package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-map/internal/config"
)

// fakeCapCore is a Pocket Core that vouches for link tokens
// pcx_<alice|bob>_<search|day|widget|capture|read|write> from Pocket Search
// and remembers the manifest Map registers with.
type fakeCapCore struct {
	*httptest.Server
	mu       sync.Mutex
	manifest map[string]any
}

func newCapApp(t *testing.T) (*app, *fakeCapCore) {
	t.Helper()
	fc := &fakeCapCore{}
	scopes := map[string]string{"search": core.ScopeSearch, "day": core.ScopeDay, "widget": core.ScopeWidget, "capture": core.ScopeCapture,
		"read": "map:read", "write": "map:write"}
	fc.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/apps/register":
			var m map[string]any
			_ = json.NewDecoder(r.Body).Decode(&m)
			fc.mu.Lock()
			fc.manifest = m
			fc.mu.Unlock()
			io.WriteString(w, `{}`)
		case "/api/v1/auth/introspect":
			var in struct{ Token string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			parts := strings.Split(in.Token, "_")
			if len(parts) != 3 || parts[0] != "pcx" || scopes[parts[2]] == "" {
				io.WriteString(w, `{"active":false}`)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"active": true, "kind": "delegated", "audience": "map", "scope": scopes[parts[2]],
				"user": map[string]any{"id": 1, "sub": parts[1] + "@example.com", "email": parts[1] + "@example.com", "name": parts[1], "role": "member"},
				"app":  map[string]any{"id": 9, "slug": "search", "name": "Pocket Search"}})
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(fc.Close)
	return newApp(t, func(c *config.Config) { c.CoreURL, c.CoreRegistrationKey = fc.URL, "key" }), fc
}

// items are the rows of a capability answer.
func items(t *testing.T, m map[string]any) []map[string]any {
	t.Helper()
	l, ok := m["items"].([]any)
	if !ok {
		t.Fatalf("no items list in %v", m)
	}
	out := []map[string]any{}
	for _, v := range l {
		out = append(out, v.(map[string]any))
	}
	return out
}

// item finds the row with that title.
func item(t *testing.T, m map[string]any, title string) map[string]any {
	t.Helper()
	for _, it := range items(t, m) {
		if it["title"] == title {
			return it
		}
	}
	t.Fatalf("no %q in %v", title, m["items"])
	return nil
}

// ownThings gives a person a spot, a line and a saved view about coffee.
func (a *app) ownThings(tok string) (spot, line, view map[string]any) {
	a.t.Helper()
	spot = a.ok(tok, "POST", "/api/v1/spots", map[string]any{"name": "Kawa coffee", "kind": "coffee", "lat": 43.8578, "lng": 18.4166, "list": "Sarajevo",
		"note": "Best flat white in town", "address": "Ferhadija 12", "date": "2026-10-03"})
	line = a.ok(tok, "POST", "/api/v1/lines", map[string]any{"name": "Coffee walk", "note": "Along the river, then up to the old town",
		"line": [][2]float64{{43.8578, 18.4166}, {43.8590, 18.4300}}})
	view = a.ok(tok, "POST", "/api/v1/views", map[string]any{"name": "Coffee places", "layers": []string{"spots"}, "period": "30d"})
	return
}

func TestPocketSearch(t *testing.T) {
	a := newApp(t, nil)
	spot, line, view := a.ownThings(a.alice)

	// the name has the words: a spot, a line and a view in turn
	all := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=coffee", nil))
	if len(all) != 3 {
		t.Fatalf("coffee: %v", all)
	}
	if s := all[0]; s["id"] != "spot:"+id(spot) || s["kind"] != "spot" || s["title"] != "Kawa coffee" || s["url"] != "/?period=all&f=spots:"+id(spot) ||
		s["date"] != "2026-10-03" || s["snippet"] != "Coffee spot · Best flat white in town" {
		t.Fatalf("spot: %v", s)
	}
	if l := all[1]; l["id"] != "line:"+id(line) || l["kind"] != "line" || l["title"] != "Coffee walk" || l["url"] != "/?period=all&f=lines:"+id(line) ||
		l["snippet"] != "Line · 1.1 km · Along the river, then up to the old town" || l["date"] == nil {
		t.Fatalf("line: %v", l)
	}
	if v := all[2]; v["id"] != "view:"+id(view) || v["kind"] != "view" || v["title"] != "Coffee places" || v["url"] != "/?view="+id(view) ||
		v["snippet"] != "Saved view · Last 30 days" {
		t.Fatalf("view: %v", v)
	}
	// found by the notes, the list or the address, and it says where
	if got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=flat+white", nil)); len(got) != 1 || got[0]["kind"] != "spot" {
		t.Fatalf("by notes: %v", got)
	}
	if s := item(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=ferhadija", nil), "Kawa coffee"); s["snippet"] != "Coffee spot · Best flat white in town · Address: Ferhadija 12" {
		t.Fatalf("by address: %v", s)
	}
	if s := item(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=sarajevo", nil), "Kawa coffee"); s["snippet"] != "Coffee spot · Best flat white in town · List: Sarajevo" {
		t.Fatalf("by list: %v", s)
	}
	if got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=river", nil)); len(got) != 1 || got[0]["kind"] != "line" {
		t.Fatalf("line by notes: %v", got)
	}
	// a plain pin is just a spot; what has the words in its name comes first
	a.ok(a.alice, "POST", "/api/v1/spots", map[string]any{"name": "Bench", "lat": 43.86, "lng": 18.42, "note": "coffee to go from the kiosk"})
	got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=coffee", nil))
	if len(got) != 4 || got[3]["title"] != "Bench" || got[3]["snippet"] != "Spot · coffee to go from the kiosk" {
		t.Fatalf("by name first: %v", got)
	}
	if got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=coffee&limit=2", nil)); len(got) != 2 || got[0]["kind"] != "spot" || got[1]["kind"] != "line" {
		t.Fatalf("limit 2: %v", got)
	}
	// miles for someone who reads those
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"units": "imperial"})
	if l := item(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q=walk", nil), "Coffee walk"); !strings.HasPrefix(l["snippet"].(string), "Line · 0.7 mi · ") {
		t.Fatalf("imperial: %v", l)
	}
	// nothing to look for finds nothing, not everything
	for _, q := range []string{"", "??", "*", "%25", "_", "+"} {
		if got := items(t, a.ok(a.alice, "GET", "/api/v1/pocket/search?q="+q, nil)); len(got) != 0 {
			t.Fatalf("%q: %v", q, got)
		}
	}
	// no point, no line, no coordinates
	_, raw := a.raw(a.alice, "GET", "/api/v1/pocket/search?q=e&limit=50", "", nil)
	for _, no := range []string{`"lat"`, `"lng"`, `"line":`, "43.8", "18.4"} {
		if strings.Contains(string(raw), no) {
			t.Fatalf("the answer carries %q: %s", no, raw)
		}
	}
	// another person's spots, lines and views never appear
	for _, q := range []string{"coffee", "kawa", "river", "ferhadija", "sarajevo", "e"} {
		if got := items(t, a.ok(a.bob, "GET", "/api/v1/pocket/search?q="+q, nil)); len(got) != 0 {
			t.Fatalf("bob finds alice's %q: %v", q, got)
		}
	}
	a.expect(401, "", "GET", "/api/v1/pocket/search?q=coffee", nil)
	// the old route still answers as before
	old := a.ok(a.alice, "GET", "/api/v1/search?q=kawa&local=1", nil)
	if res := old["results"].([]any); len(res) != 1 || res[0].(map[string]any)["id"] != "spots:"+id(spot) || res[0].(map[string]any)["lat"] == nil {
		t.Fatalf("/search changed: %v", old)
	}
}

func TestPocketLinkTokens(t *testing.T) {
	a, _ := newCapApp(t)
	spot, _, _ := a.ownThings(a.alice)
	sid := id(spot)
	day := "2026-10-03"
	line := map[string]any{"request_id": "req-0000000000000001", "text": "Kawa coffee"}
	for _, c := range []struct {
		tok, method, path string
		body              any
		want              int
	}{
		{"pcx_alice_search", "GET", "/api/v1/pocket/search?q=coffee", nil, 200},
		{"pcx_alice_search", "GET", "/api/v1/auth/me", nil, 200},
		// Map offers no day, widget or quick capture: there is no such route, for anybody
		{"pcx_alice_day", "GET", "/api/v1/pocket/day/" + day, nil, 404},
		{"pcx_alice_widget", "GET", "/api/v1/pocket/widget", nil, 404},
		{"pcx_alice_capture", "POST", "/api/v1/pocket/capture", line, 404},
		{a.alice, "GET", "/api/v1/pocket/widget", nil, 404},
		{a.alice, "GET", "/api/v1/pocket/day/" + day, nil, 404},
		{a.alice, "POST", "/api/v1/pocket/capture", line, 404},
		// another capability's scope does not open search
		{"pcx_alice_day", "GET", "/api/v1/pocket/search?q=coffee", nil, 403},
		{"pcx_alice_widget", "GET", "/api/v1/pocket/search?q=coffee", nil, 403},
		{"pcx_alice_capture", "GET", "/api/v1/pocket/search?q=coffee", nil, 403},
		{"pcx_alice_search", "POST", "/api/v1/pocket/search?q=coffee", nil, 405},
		// the rest of the app, above all the other apps' layers and the spots themselves
		{"pcx_alice_search", "GET", "/api/v1/search?q=coffee", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/spots", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/spots/" + sid, nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/lines", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/views", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/layers/movement.tracks", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/features", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/day/" + day, nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/export.gpx", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/export.json", nil, 403},
		{"pcx_alice_search", "GET", "/api/v1/settings", nil, 403},
		{"pcx_alice_search", "POST", "/api/v1/spots", map[string]any{"name": "x", "lat": 1, "lng": 1}, 403},
		{"pcx_alice_search", "PUT", "/api/v1/spots/" + sid, map[string]any{"name": "x"}, 403},
		{"pcx_alice_search", "DELETE", "/api/v1/spots/" + sid, nil, 403},
		// the app's own scopes do not open the new route
		{"pcx_alice_read", "GET", "/api/v1/pocket/search?q=coffee", nil, 403},
		{"pcx_alice_write", "GET", "/api/v1/pocket/search?q=coffee", nil, 403},
		{"pcx_alice_read", "GET", "/api/v1/search?q=coffee&local=1", nil, 200},
		{"pcx_nobody", "GET", "/api/v1/pocket/search?q=coffee", nil, 401},
	} {
		if code, m, _ := a.call(c.tok, c.method, c.path, c.body); code != c.want {
			t.Errorf("%s %s %s → %d, want %d (%v)", c.tok, c.method, c.path, code, c.want, m)
		}
	}
	// the token acts for its person only
	if got := items(t, a.ok("pcx_alice_search", "GET", "/api/v1/pocket/search?q=coffee", nil)); len(got) != 3 || got[0]["title"] != "Kawa coffee" {
		t.Fatalf("alice through the link: %v", got)
	}
	if got := items(t, a.ok("pcx_bob_search", "GET", "/api/v1/pocket/search?q=coffee", nil)); len(got) != 0 {
		t.Fatalf("bob through the link finds alice's things: %v", got)
	}
	// and nothing was changed
	if l := a.list(a.alice, "/api/v1/spots"); len(l) != 1 || l[0].(map[string]any)["name"] != "Kawa coffee" {
		t.Fatalf("alice's spots: %v", l)
	}
}

func TestPocketLinkScopes(t *testing.T) {
	req := func(m, p string) *http.Request { return httptest.NewRequest(m, p, nil) }
	for _, c := range []struct {
		scope string
		r     *http.Request
		want  bool
	}{
		{core.ScopeSearch, req("GET", "/api/v1/pocket/search?q=x"), true},
		{core.ScopeSearch, req("GET", "/api/v1/auth/me"), true},
		{core.ScopeSearch, req("POST", "/api/v1/pocket/search"), false},
		{core.ScopeSearch, req("GET", "/api/v1/search"), false},
		{core.ScopeSearch, req("GET", "/api/v1/spots"), false},
		{core.ScopeDay, req("GET", "/api/v1/pocket/day/2026-01-02"), false},
		{core.ScopeWidget, req("GET", "/api/v1/pocket/widget"), false},
		{core.ScopeCapture, req("POST", "/api/v1/pocket/capture"), false},
		{core.ScopeDay, req("GET", "/api/v1/day/2026-01-02"), false},
		{"map:read", req("GET", "/api/v1/pocket/search?q=x"), false},
		{"map:write", req("GET", "/api/v1/pocket/search?q=x"), false},
		{"map:write", req("POST", "/api/v1/pocket/capture"), false},
	} {
		if got := linkAllows([]string{c.scope}, c.r); got != c.want {
			t.Errorf("%s %s %s = %v, want %v", c.scope, c.r.Method, c.r.URL.Path, got, c.want)
		}
	}
}

// Map tells Core what it can do, so Pocket Search finds it on its own.
func TestManifestCapabilities(t *testing.T) {
	a, fc := newCapApp(t)
	if err := a.s.registerWithCore(context.Background()); err != nil {
		t.Fatal(err)
	}
	fc.mu.Lock()
	m := fc.manifest
	fc.mu.Unlock()
	if m["slug"] != "map" || m["category"] != "Places" {
		t.Fatalf("manifest: %v %v", m["slug"], m["category"])
	}
	search, _ := m["search"].(map[string]any)
	if search == nil {
		t.Fatalf("no search in %v", m)
	}
	for _, k := range []string{"day", "widget", "capture"} {
		if m[k] != nil {
			t.Fatalf("Map offers no %s: %v", k, m[k])
		}
	}
	bangs, kinds := search["bangs"].([]any), search["kinds"].([]any)
	if len(bangs) != 2 || bangs[0] != "map" || bangs[1] != "spot" || len(kinds) != 3 || kinds[0] != "spot" || kinds[1] != "line" || kinds[2] != "view" {
		t.Fatalf("search: %v", search)
	}
	offered := map[string]bool{}
	for _, o := range m["offers"].([]any) {
		offered[o.(map[string]any)["scope"].(string)] = true
	}
	for _, sc := range []string{"map:read", "map:write", core.ScopeSearch, core.ScopeMoveExport, core.ScopeMoveImport} {
		if !offered[sc] {
			t.Errorf("%s is not offered", sc)
		}
	}
	for _, sc := range []string{core.ScopeDay, core.ScopeWidget, core.ScopeCapture} {
		if offered[sc] {
			t.Errorf("%s is offered", sc)
		}
	}
}
