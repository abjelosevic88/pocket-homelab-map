package server

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// ---- Pocket AI (or the person's own OpenAI key) ----
//
// recap: a few plain sentences about a period on the map — where you went,
// stayed, hiked and paid — from what the layers that are on show. Only
// when the person presses the button; nothing leaves for the AI otherwise.

func (s *Server) handleAI(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	st := s.settingsOf(ctx, uid)
	if !st.AIHelp {
		writeErr(w, http.StatusBadRequest, "AI help is switched off (Settings → AI)")
		return
	}
	var in struct {
		Want   string   `json:"want"` // recap
		Period string   `json:"period"`
		From   string   `json:"from"`
		To     string   `json:"to"`
		Layers []string `json:"layers"`
		Hint   string   `json:"hint"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if in.Want != "recap" {
		writeErr(w, http.StatusBadRequest, "unknown AI help")
		return
	}
	win, err := windowFor(firstNonEmpty(in.Period, st.Period), in.From, in.To)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cl, _, why := s.aiFor(ctx, uid, st)
	if cl == nil {
		writeErr(w, http.StatusBadRequest, firstNonEmpty(why, "AI is not set up (Settings → AI)"))
		return
	}
	select {
	case s.aiSem <- struct{}{}:
		defer func() { <-s.aiSem }()
	default:
		writeErr(w, http.StatusTooManyRequests, "the AI is busy; try again in a moment")
		return
	}
	want := map[string]bool{}
	for _, k := range in.Layers {
		want[k] = true
	}
	feats, _ := s.readLayers(ctx, uid, win, want)
	text := recapBrief(win, feats)
	if text == "" {
		writeErr(w, http.StatusBadRequest, "there is nothing on the map for this time")
		return
	}
	sys := "You write a short, warm recap of a period from someone's map: where they went and stayed, trips, hikes, places and payments. " +
		"Plain everyday language, 3 to 6 sentences, no lists, no headings, no invented details: only what the notes say. Mention a few concrete names and days. " +
		"Write in the same language as the names when they are clearly in one language, else English."
	out, err := cl.Complete(ctx, sys, text+"\n"+clip(strings.TrimSpace(in.Hint), 600), false)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "AI: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": strings.TrimSpace(out)})
}

// recapBrief is the period in short lines for the AI (a few hundred at most).
func recapBrief(win window, feats []Feature) string {
	if len(feats) == 0 {
		return ""
	}
	var b strings.Builder
	switch {
	case win.From == "":
		b.WriteString("Period: everything on the map.\n")
	case win.From == win.To:
		fmt.Fprintf(&b, "Period: %s.\n", win.From)
	default:
		fmt.Fprintf(&b, "Period: %s to %s.\n", win.From, win.To)
	}
	byLayer := map[string][]Feature{}
	for _, f := range feats {
		byLayer[f.Layer] = append(byLayer[f.Layer], f)
	}
	keys := make([]string, 0, len(byLayer))
	for k := range byLayer {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		l, _ := layerByKey(k)
		list := byLayer[k]
		fmt.Fprintf(&b, "\n%s (%d):\n", l.Name, len(list))
		if k == "movement.tracks" {
			// journeys add up per day and kind; one line each
			type agg struct{ n, km float64 }
			days := map[string]map[string]*agg{}
			for _, f := range list {
				if days[f.Date] == nil {
					days[f.Date] = map[string]*agg{}
				}
				a := days[f.Date][f.Title]
				if a == nil {
					a = &agg{}
					days[f.Date][f.Title] = a
				}
				a.n++
				a.km += lineLength(f.Line) / 1000
			}
			ds := make([]string, 0, len(days))
			for d := range days {
				ds = append(ds, d)
			}
			sort.Strings(ds)
			for i, d := range ds {
				if i >= 60 {
					break
				}
				var parts []string
				for kind, a := range days[d] {
					parts = append(parts, fmt.Sprintf("%s %.0f km", strings.ToLower(kind), a.km))
				}
				sort.Strings(parts)
				fmt.Fprintf(&b, "- %s: %s\n", d, strings.Join(parts, ", "))
			}
			continue
		}
		for i, f := range list {
			if i >= 60 {
				fmt.Fprintf(&b, "- … and %d more\n", len(list)-i)
				break
			}
			fmt.Fprintf(&b, "- %s%s%s%s\n", joinNonEmpty(" ", f.Date, f.Time)+": ", f.Title, prefixIf(", ", f.Sub), prefixIf(" — ", strings.Join(f.Facts, ", ")))
		}
	}
	return clip(b.String(), 12000)
}

func prefixIf(p, s string) string {
	if s == "" {
		return ""
	}
	return p + s
}
