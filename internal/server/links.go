package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// Pocket Core app links (docs/links.md in pocket-homelab-core), Map as
// the target: another Pocket app the person allowed in Core may act here for
// them with a pcx_ token, only within these scopes. Every route not listed
// in linkRoutes, portable or capabilities stays closed to it (403).

var linkOffers = []core.Offer{
	{Scope: "map:read", Name: "See your map", Description: "Read your own spots, lines, lists and saved views, and what your map shows for a day or a period from the layers you switched on — for your journal (\"this day on the map\"), search and Pocket AI."},
	{Scope: "map:write", Name: "Put spots and lines on your map", Description: "Add a spot or a line to your map (\"pin this café\", a route you recorded). It may change or remove only the spots and lines it added itself."},
}

// portable is what Pocket Move may copy out and bring in for a person
// (docs/move.md in pocket-homelab-core); Register adds move:export/import.
// What the other apps show on the map is theirs and moves with them.
var portable = &core.Portable{
	Exports: []core.PortableExport{
		{Path: "/api/v1/export.json", File: "map.json", Kind: core.KindPocket, Title: "Your own spots, lines and saved views"},
		{Path: "/api/v1/export.gpx", File: "map.gpx", Kind: core.KindGPX, Title: "Your spots as waypoints and your lines as tracks, for any GPS app"},
		{Path: "/api/v1/export.geojson", File: "map.geojson", Kind: core.KindPlaces, Title: "Your spots and lines as GeoJSON, for any map"},
		{Path: "/api/v1/export.csv", File: "map-spots.csv", Kind: core.KindCSV, Title: "Your spots as a table"},
	},
	Imports: []core.PortableImport{
		{Path: "/api/v1/import", Kind: core.KindPocket, Form: "file", Title: "Adds the spots, lines and views from another box; what came in before is left alone"},
		{Path: "/api/v1/import/file", Kind: core.KindGPX, Form: "file", Title: "Adds the tracks and waypoints of a GPX file as lines and spots, in a list named after the file; the same file twice adds nothing"},
		{Path: "/api/v1/import/file", Kind: core.KindPlaces, Form: "file", Title: "Adds the points and lines of a GeoJSON file (Google Maps saved places too) as spots and lines; the same file twice adds nothing"},
		{Path: "/api/v1/import/file", Kind: "kml", Form: "file", Title: "Adds the placemarks and paths of a KML file (Google My Maps, Google Earth)"},
		{Path: "/api/v1/import/file", Kind: "tcx", Form: "file", Title: "Adds the track of a TCX file (Garmin and other sport watches) as a line"},
	},
}

// capabilities are what Pocket Search may ask Map (docs/capabilities.md in
// pocket-homelab-core); Register adds the pocket:* offer. The route is in
// capabilities.go. Only Map's own spots, lines and saved views: what the
// other apps show on the map is found in those apps. There is no day (the
// day's places are Pocket Movement's, Places' and Trails'), no widget (what
// is worth a glance on a map comes from the other apps' layers, not from the
// spots kept here) and no quick capture (a spot needs a point on the map).
var capabilities = core.Capabilities{
	Search: &core.Searchable{What: "Your own spots, lines and saved views, by name and notes",
		Kinds: []string{"spot", "line", "view"}, Bangs: []string{"map", "spot"}},
}

type linkRoute struct {
	methods string
	path    *regexp.Regexp
	scope   string // "" = any linked app
}

var linkRoutes = []linkRoute{
	{"GET", regexp.MustCompile(`^/api/v1/auth/me$`), ""},
	{"GET", regexp.MustCompile(`^/api/v1/(summary|search|spots|lines|lists|views|layers|features|day/\d{4}-\d{2}-\d{2})$`), "map:read"},
	{"GET", regexp.MustCompile(`^/api/v1/(spots|lines)/\d+$`), "map:read"},
	{"GET", regexp.MustCompile(`^/api/v1/layers/[a-z.]+$`), "map:read"},
	{"GET", regexp.MustCompile(`^/api/v1/export\.(gpx|geojson)$`), "map:read"},
	{"POST", regexp.MustCompile(`^/api/v1/(spots|lines)$`), "map:write"},
	{"PUT DELETE", regexp.MustCompile(`^/api/v1/(spots|lines)/\d+$`), "map:write"},
}

var errLinkScope = errors.New("outside the link's scope")

// linkAllows reports whether a link token with these scopes may make this request.
func linkAllows(scopes []string, r *http.Request) bool {
	if portable.LinkAllows(scopes, r) || capabilities.LinkAllows(scopes, r) {
		return true
	}
	for _, lr := range linkRoutes {
		if !strings.Contains(" "+lr.methods+" ", " "+r.Method+" ") || !lr.path.MatchString(r.URL.Path) {
			continue
		}
		if lr.scope == "" {
			return true
		}
		for _, sc := range scopes {
			if sc == lr.scope {
				return true
			}
		}
	}
	return false
}

// linkUser validates a pcx_ token, checks the route against its scopes and
// maps it to the person it acts for. The second value is the acting app's slug.
func (s *Server) linkUser(ctx context.Context, tok string, r *http.Request) (*store.User, string, error) {
	in, err := s.core.Introspect(ctx, tok)
	if err != nil {
		return nil, "", err
	}
	if !in.Active || !in.Delegated() || in.Audience != "map" || in.User == nil || in.User.Email == "" || in.App == nil || in.App.Slug == "" {
		return nil, "", http.ErrNoCookie
	}
	if !linkAllows(strings.Fields(in.Scope), r) {
		return nil, "", errLinkScope
	}
	u, err := s.coreIdentityUser(ctx, in)
	return u, in.App.Slug, err
}

const linkAppKey ctxKey = 2

// linkApp is the acting app's slug when the request came in on a link token.
func linkApp(ctx context.Context) string {
	a, _ := ctx.Value(linkAppKey).(string)
	return a
}
