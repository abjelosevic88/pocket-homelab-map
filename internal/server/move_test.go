package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-map/internal/config"
)

// moveLinks starts Map behind a fake Core whose pcx_<who>_<export|import|read>
// tokens are Pocket Move links acting for alice@ or bob@.
func moveLinks(t *testing.T) *app {
	t.Helper()
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/api/v1/auth/introspect" {
			io.WriteString(w, `{}`)
			return
		}
		var in struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		parts := strings.SplitN(strings.TrimPrefix(in.Token, "pcx_"), "_", 2)
		if len(parts) != 2 {
			io.WriteString(w, `{"active":false}`)
			return
		}
		scope := map[string]string{"export": core.ScopeMoveExport, "import": core.ScopeMoveImport, "read": "map:read"}[parts[1]]
		email := parts[0] + "@example.com"
		fmt.Fprintf(w, `{"active":true,"kind":"delegated","scope":%q,"audience":"map","user":{"id":1,"sub":%q,"email":%q,"name":%q,"role":"member"},"app":{"id":7,"slug":"move","name":"Pocket Move"}}`, scope, email, email, parts[0])
	}))
	t.Cleanup(coreSrv.Close)
	return newApp(t, func(c *config.Config) { c.CoreURL = coreSrv.URL })
}

func (a *app) raw(tok, method, path, ctype string, body []byte) (int, []byte) {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.url+path, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func TestMoveLinkScopes(t *testing.T) {
	a := moveLinks(t)
	exp, imp, read := "pcx_bob_export", "pcx_bob_import", "pcx_bob_read"
	for _, c := range []struct {
		tok, method, path string
		want              int
	}{
		{exp, "GET", core.PortablePath, 200},
		{exp, "GET", "/api/v1/export.json", 200},
		{exp, "GET", "/api/v1/export.gpx", 200},
		{exp, "GET", "/api/v1/export.geojson", 200},
		{exp, "GET", "/api/v1/export.csv", 200},
		{exp, "POST", "/api/v1/import", 403},
		{exp, "POST", "/api/v1/import/file", 403},
		{exp, "GET", "/api/v1/settings", 403},
		{exp, "GET", "/api/v1/spots", 403},
		{exp, "GET", "/api/v1/backup", 403},
		{imp, "GET", core.PortablePath, 200},
		{imp, "GET", "/api/v1/export.json", 403},
		{imp, "PUT", "/api/v1/settings", 403},
		{imp, "POST", "/api/v1/spots", 403},
		{imp, "POST", "/api/v1/views", 403},
		{read, "GET", core.PortablePath, 403},
		{read, "GET", "/api/v1/export.json", 403},
	} {
		if code, body := a.raw(c.tok, c.method, c.path, "application/json", []byte("{}")); code != c.want {
			t.Errorf("%s %s %s → %d, want %d (%s)", c.tok, c.method, c.path, code, c.want, body)
		}
	}
	_, body := a.raw(exp, "GET", core.PortablePath, "", nil)
	var p core.Portable
	if err := json.Unmarshal(body, &p); err != nil || len(p.Exports) != 4 || p.Exports[0].Kind != core.KindPocket || len(p.Imports) != 5 {
		t.Fatalf("portable: %s", body)
	}
}

// Move brings Alice's map to Bob: each import adds once, and nothing of one
// person shows up for the other.
func TestMoveImportsAddOnce(t *testing.T) {
	a := moveLinks(t)
	upload(a, a.alice, "/api/v1/import/file", "trebevic.gpx", testGPX)
	a.ok(a.alice, "POST", "/api/v1/views", map[string]any{"name": "Hikes", "layers": []string{"lines"}, "period": "all"})

	code, export := a.raw("pcx_alice_export", "GET", "/api/v1/export.json", "", nil)
	if code != 200 || !strings.Contains(string(export), "Trebević") {
		t.Fatalf("alice's export: %d %s", code, export)
	}
	if _, bob := a.raw("pcx_bob_export", "GET", "/api/v1/export.json", "", nil); strings.Contains(string(bob), "Trebević") || strings.Contains(string(bob), "Hikes") {
		t.Fatalf("bob's export holds alice's map: %s", bob)
	}

	first := upload(a, "pcx_bob_import", "/api/v1/import", "map.json", string(export))
	if num(first, "spots") != 2 || num(first, "lines") != 1 || num(first, "views") != 1 {
		t.Fatalf("first import: %v", first)
	}
	second := upload(a, "pcx_bob_import", "/api/v1/import", "map.json", string(export))
	if num(second, "spots")+num(second, "lines")+num(second, "views") != 0 || num(second, "skipped") != 4 {
		t.Fatalf("second import: %v", second)
	}

	// a Google Maps saved place, twice
	saved := `{"type":"FeatureCollection","features":[{"type":"Feature","geometry":{"type":"Point","coordinates":[18.4131,43.8563]},
		"properties":{"google_maps_url":"https://maps.google.com/?cid=1","location":{"name":"Baščaršija","address":"Sarajevo"}}}]}`
	g1 := upload(a, "pcx_bob_import", "/api/v1/import/file", "Saved Places.json", saved)
	g2 := upload(a, "pcx_bob_import", "/api/v1/import/file", "Saved Places.json", saved)
	if num(g1, "spots") != 1 || num(g2, "spots") != 0 || num(g2, "same") != 1 {
		t.Fatalf("saved places: %v then %v", g1, g2)
	}
	if !strings.Contains(fmt.Sprint(a.list(a.bob, "/api/v1/spots")), "Baščaršija") {
		t.Fatal("the saved place lost its name")
	}

	if l := a.list(a.bob, "/api/v1/spots"); len(l) != 3 {
		t.Fatalf("bob's spots: %d", len(l))
	}
	if l := a.list(a.alice, "/api/v1/spots"); len(l) != 2 {
		t.Fatalf("alice's spots changed: %d", len(l))
	}
}
