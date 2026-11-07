package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// ---- the free online services ----
//
// Place search and naming a point (OpenStreetMap's Nominatim, one request
// a second, cached a month). No key needed; each person can switch it off
// (Settings → General), and DEMO_DATA never calls out.

var errOffline = &userErr{"looking things up online is switched off (Settings → General)"}

func (s *Server) online(st store.Settings) bool { return st.Online && !s.cfg.DemoData }

func (s *Server) getOnline(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", s.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")
	res, err := s.httpc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return fmt.Errorf("HTTP %d %s", res.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(v)
}

// ---- place search ----

type foundPlace struct {
	Name   string    `json:"name"`
	Detail string    `json:"detail"`
	Lat    float64   `json:"lat"`
	Lng    float64   `json:"lng"`
	Kind   string    `json:"kind"`
	Ele    *int      `json:"ele,omitempty"`
	BBox   []float64 `json:"bbox,omitempty"`
}

func (s *Server) searchPlaces(ctx context.Context, q string) ([]foundPlace, error) {
	key := "nominatim:" + strings.ToLower(q)
	if v, at, ok := s.store.CacheGet(ctx, key); ok {
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil && time.Since(t) < 30*24*time.Hour {
			var out []foundPlace
			if json.Unmarshal([]byte(v), &out) == nil {
				return out, nil
			}
		}
	}
	s.lookMu.Lock()
	if wait := time.Second - time.Since(s.lookAt); wait > 0 {
		time.Sleep(wait)
	}
	s.lookAt = time.Now()
	s.lookMu.Unlock()
	var raw []struct {
		Name        string            `json:"name"`
		DisplayName string            `json:"display_name"`
		Lat         string            `json:"lat"`
		Lon         string            `json:"lon"`
		Category    string            `json:"category"`
		Type        string            `json:"type"`
		BBox        []string          `json:"boundingbox"`
		Extra       map[string]string `json:"extratags"`
	}
	u := "https://nominatim.openstreetmap.org/search?format=jsonv2&extratags=1&limit=8&q=" + url.QueryEscape(q)
	if err := s.getOnline(ctx, u, &raw); err != nil {
		return nil, err
	}
	out := []foundPlace{}
	for _, x := range raw {
		lat, _ := strconv.ParseFloat(x.Lat, 64)
		lng, _ := strconv.ParseFloat(x.Lon, 64)
		p := foundPlace{Name: firstNonEmpty(x.Name, strings.SplitN(x.DisplayName, ",", 2)[0]), Detail: x.DisplayName, Lat: lat, Lng: lng, Kind: x.Type}
		if e, err := strconv.Atoi(strings.TrimSuffix(x.Extra["ele"], " m")); err == nil {
			p.Ele = &e
		}
		if len(x.BBox) == 4 {
			for _, b := range x.BBox {
				f, _ := strconv.ParseFloat(b, 64)
				p.BBox = append(p.BBox, f)
			}
		}
		out = append(out, p)
	}
	_ = s.store.CachePut(ctx, key, toJSONs(out))
	return out, nil
}

// ---- naming a point ----

// reverse names a point and gives its address (Nominatim, cached a month).
func (s *Server) reverse(ctx context.Context, lat, lng float64) (string, string, error) {
	key := fmt.Sprintf("nominatim:rev:%.5f,%.5f", lat, lng)
	if v, at, ok := s.store.CacheGet(ctx, key); ok {
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil && time.Since(t) < 30*24*time.Hour {
			var out [2]string
			if json.Unmarshal([]byte(v), &out) == nil {
				return out[0], out[1], nil
			}
		}
	}
	s.lookMu.Lock()
	if wait := time.Second - time.Since(s.lookAt); wait > 0 {
		time.Sleep(wait)
	}
	s.lookAt = time.Now()
	s.lookMu.Unlock()
	var raw struct {
		Name        string            `json:"name"`
		DisplayName string            `json:"display_name"`
		Address     map[string]string `json:"address"`
	}
	u := fmt.Sprintf("https://nominatim.openstreetmap.org/reverse?format=jsonv2&zoom=18&lat=%.6f&lon=%.6f", lat, lng)
	if err := s.getOnline(ctx, u, &raw); err != nil {
		return "", "", err
	}
	a := raw.Address
	street := joinNonEmpty(" ", a["road"], a["house_number"])
	town := firstNonEmpty(a["city"], a["town"], a["village"], a["suburb"])
	addr := joinNonEmpty(", ", street, town, a["country"])
	out := [2]string{raw.Name, addr}
	_ = s.store.CachePut(ctx, key, toJSONs(out))
	return out[0], out[1], nil
}

func toJSONs(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
