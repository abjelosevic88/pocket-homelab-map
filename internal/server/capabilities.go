package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// What Pocket Search asks Map (the capabilities value in links.go): one
// route, in the shape every Pocket app answers in. It finds the person's own
// spots, lines and saved views, with the same words /search uses for them,
// and changes nothing. What the other apps show on the map (journeys,
// places, routes, photos…) is theirs and is found in those apps, so nothing
// here asks them; and no point or line leaves the app, only names and words.

// spotWords are the pins as the spot form names them.
var spotWords = map[string]string{"pin": "Pin", "star": "Favourite", "home": "Home or a stay", "work": "Work", "food": "Food", "coffee": "Coffee",
	"view": "View", "nature": "Nature", "camp": "Camp", "parking": "Parking", "shop": "Shop", "culture": "Culture", "sport": "Sport"}

// periodWords are the periods as the map's period picker names them.
var periodWords = map[string]string{"today": "Today", "7d": "Last 7 days", "30d": "Last 30 days", "90d": "Last 3 months", "year": "This year",
	"all": "Everything", "custom": "Chosen days"}

// hasWord reports whether there is a letter or a digit to look for.
func hasWord(q string) bool {
	return strings.IndexFunc(q, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

// fmtDist is a length the way the Spots page shows it: "850 m", "5.4 km", "12 mi".
func fmtDist(m float64, units string) string {
	if m <= 0 {
		return ""
	}
	if units == "imperial" {
		mi := m / 1609.344
		if mi < 10 {
			return fmt.Sprintf("%.1f mi", mi)
		}
		return fmt.Sprintf("%.0f mi", mi)
	}
	switch km := m / 1000; {
	case km < 1:
		return fmt.Sprintf("%.0f m", m)
	case km < 10:
		return fmt.Sprintf("%.1f km", km)
	default:
		return fmt.Sprintf("%.0f km", km)
	}
}

// excerpt is a short piece of a longer text around the words looked for.
func excerpt(text, q string) string {
	const width = 140
	text = strings.Join(strings.Fields(text), " ")
	rs := []rune(text)
	if len(rs) <= width {
		return text
	}
	from := 0
	low := strings.ToLower(text)
	if i := strings.Index(low, strings.ToLower(q)); i > 0 {
		from = utf8.RuneCountInString(low[:i]) - 40
	}
	from = max(0, min(from, len(rs)-width))
	out := strings.TrimSpace(string(rs[from : from+width]))
	if from > 0 {
		out = "…" + out
	}
	if from+width < len(rs) {
		out += "…"
	}
	return out
}

// pocketSearch answers Pocket Search: the spots and lines /search finds by
// their name, notes, list (and a spot's address), and the saved views by
// name. What has the words in its name comes first, then the rest; inside
// each, a spot, a line and a view take turns, so many spots do not push the
// lines off a short list. Words without a letter or a digit find nothing.
func (s *Server) pocketSearch(r *http.Request, q string, limit int) ([]core.SearchItem, error) {
	if !hasWord(q) {
		return nil, nil
	}
	ctx := r.Context()
	uid := actorID(ctx)
	st := s.settingsOf(ctx, uid)
	spots, err := s.store.ListSpots(ctx, uid, store.SpotFilter{Q: q})
	if err != nil {
		return nil, err
	}
	lines, err := s.store.ListLines(ctx, uid, store.SpotFilter{Q: q})
	if err != nil {
		return nil, err
	}
	views, err := s.store.ListViews(ctx, uid)
	if err != nil {
		return nil, err
	}
	lq := strings.ToLower(q)
	has := func(v ...string) bool { return strings.Contains(strings.ToLower(strings.Join(v, " ")), lq) }
	score := func(title string) float64 {
		if has(title) {
			return 2
		}
		return 1
	}
	// where the words were found when the line does not show it
	foundIn := func(it *core.SearchItem, label, text string) {
		if !has(it.Title, it.Snippet) && has(text) {
			it.Snippet = joinNonEmpty(" · ", it.Snippet, label+": "+excerpt(text, q))
		}
	}
	out := []core.SearchItem{}
	for _, p := range spots {
		what := "Spot"
		if w := spotWords[p.Kind]; w != "" && p.Kind != "pin" {
			what = w + " spot"
		}
		it := core.SearchItem{ID: "spot:" + itoa(p.ID), Title: p.Name, Kind: "spot", Date: firstNonEmpty(p.Date, p.UpdatedAt),
			URL: "/?period=all&f=spots:" + itoa(p.ID), Score: score(p.Name), Snippet: joinNonEmpty(" · ", what, excerpt(p.Note, q))}
		foundIn(&it, "List", p.List)
		foundIn(&it, "Address", p.Address)
		out = append(out, it)
	}
	for _, l := range lines {
		it := core.SearchItem{ID: "line:" + itoa(l.ID), Title: l.Name, Kind: "line", Date: firstNonEmpty(l.Date, l.UpdatedAt),
			URL: "/?period=all&f=lines:" + itoa(l.ID), Score: score(l.Name), Snippet: joinNonEmpty(" · ", "Line", fmtDist(l.DistanceM, st.Units), excerpt(l.Note, q))}
		foundIn(&it, "List", l.List)
		out = append(out, it)
	}
	for _, v := range views {
		if !has(v.Name) {
			continue
		}
		out = append(out, core.SearchItem{ID: "view:" + itoa(v.ID), Title: v.Name, Kind: "view", Date: v.UpdatedAt, URL: "/?view=" + itoa(v.ID), Score: 2,
			Snippet: joinNonEmpty(" · ", "Saved view", periodWords[v.Period])})
	}
	out = inTurn(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// inTurn orders matches for a short list: the ones with the words in their
// name before the rest, and inside each a spot, a line and a view in turn.
func inTurn(items []core.SearchItem) []core.SearchItem {
	sort.SliceStable(items, func(i, j int) bool { return items[i].Score > items[j].Score })
	out := make([]core.SearchItem, 0, len(items))
	for from := 0; from < len(items); {
		to := from
		for to < len(items) && items[to].Score == items[from].Score {
			to++
		}
		var kinds []string
		by := map[string][]core.SearchItem{}
		for _, it := range items[from:to] {
			if _, ok := by[it.Kind]; !ok {
				kinds = append(kinds, it.Kind)
			}
			by[it.Kind] = append(by[it.Kind], it)
		}
		for left := to - from; left > 0; {
			for _, k := range kinds {
				if len(by[k]) > 0 {
					out, by[k] = append(out, by[k][0]), by[k][1:]
					left--
				}
			}
		}
		from = to
	}
	return out
}
