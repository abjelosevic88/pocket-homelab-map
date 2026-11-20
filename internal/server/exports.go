package server

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// exportDoc is everything of one person, to keep or to bring to another
// box. What the other apps show is theirs and stays out of it.
type exportDoc struct {
	App        string        `json:"app"`
	Version    string        `json:"version"`
	ExportedAt string        `json:"exported_at"`
	Spots      []*store.Spot `json:"spots"`
	Lines      []*store.Line `json:"lines"`
	Views      []*store.View `json:"views"`
}

func (s *Server) export(ctx context.Context, uid int64) (exportDoc, error) {
	doc := exportDoc{App: "pocket-map", Version: Version, ExportedAt: time.Now().UTC().Format(time.RFC3339)}
	var err error
	if doc.Spots, err = s.store.ListSpots(ctx, uid, store.SpotFilter{}); err != nil {
		return doc, err
	}
	if doc.Lines, err = s.store.ListLines(ctx, uid, store.SpotFilter{}); err != nil {
		return doc, err
	}
	doc.Views, err = s.store.ListViews(ctx, uid)
	return doc, err
}

func (s *Server) handleExportJSON(w http.ResponseWriter, r *http.Request) {
	doc, err := s.export(r.Context(), actorID(r.Context()))
	if err != nil {
		s.fail(w, err, "export")
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="pocket-map-export.json"`)
	writeJSON(w, http.StatusOK, doc)
}

// handleExportCSV is every spot in one table (a spreadsheet opens it).
func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	spots, err := s.store.ListSpots(ctx, actorID(ctx), store.SpotFilter{})
	if err != nil {
		s.fail(w, err, "export")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="pocket-map-spots.csv"`)
	_, _ = w.Write([]byte("\ufeff"))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Name", "List", "Kind", "Latitude", "Longitude", "Address", "Day", "Link", "Note"})
	for _, p := range spots {
		_ = cw.Write([]string{p.Name, p.List, p.Kind, fmt.Sprintf("%.6f", p.Lat), fmt.Sprintf("%.6f", p.Lng), p.Address, p.Date, p.LinkURL, p.Note})
	}
	cw.Flush()
}

// handleImport takes a Pocket Map export (again and again: nothing is
// doubled). Map files (GPX…) go through /import/file.
func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	var data []byte
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, "the file is too big")
			return
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			writeErr(w, http.StatusBadRequest, "no file")
			return
		}
		defer f.Close()
		if data, err = io.ReadAll(f); err != nil {
			writeErr(w, http.StatusBadRequest, "could not read the file")
			return
		}
	} else {
		b, err := s.readBody(r)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "the file is too big")
			return
		}
		data = b
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	var doc exportDoc
	if err := json.Unmarshal(data, &doc); err != nil || doc.App != "pocket-map" {
		writeErr(w, http.StatusBadRequest, "that is not a Pocket Map export (for GPX, KML, TCX or GeoJSON files use Add → From a file)")
		return
	}
	res, err := s.importPocket(ctx, uid, doc)
	if err != nil {
		s.fail(w, err, "import")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// importPocket brings back an export. Each spot and line remembers where
// it came from (source + ref; else its old id), so a second import finds
// it instead of doubling it; views are matched by name.
func (s *Server) importPocket(ctx context.Context, uid int64, doc exportDoc) (map[string]any, error) {
	added := map[string]int{}
	same := 0
	for _, p := range doc.Spots {
		if p == nil || !validLatLng(p.Lat, p.Lng) {
			continue
		}
		if p.SourceRef == "" {
			p.SourceRef = fmt.Sprintf("export:%d", p.ID)
		}
		if _, err := s.store.SpotBySource(ctx, uid, p.Source, p.SourceRef); err == nil {
			same++
			continue
		}
		if !oneOf(p.Kind, store.SpotKinds) {
			p.Kind = "pin"
		}
		if err := s.store.CreateSpot(ctx, uid, p); err != nil {
			return nil, err
		}
		added["spots"]++
	}
	for _, l := range doc.Lines {
		if l == nil || len(l.Line) < 2 {
			continue
		}
		if l.SourceRef == "" {
			l.SourceRef = fmt.Sprintf("export:%d", l.ID)
		}
		if _, err := s.store.LineBySource(ctx, uid, l.Source, l.SourceRef); err == nil {
			same++
			continue
		}
		l.Line = thinLine(l.Line, 3000)
		l.DistanceM = lineLength(l.Line)
		if err := s.store.CreateLine(ctx, uid, l); err != nil {
			return nil, err
		}
		added["lines"]++
	}
	have, err := s.store.ListViews(ctx, uid)
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for _, v := range have {
		names[strings.ToLower(v.Name)] = true
	}
	for _, v := range doc.Views {
		if v == nil || v.Name == "" || names[strings.ToLower(v.Name)] {
			same++
			continue
		}
		if !oneOf(v.Period, store.Periods) {
			v.Period = "30d"
		}
		if err := s.store.CreateView(ctx, uid, v); err != nil {
			return nil, err
		}
		names[strings.ToLower(v.Name)] = true
		added["views"]++
	}
	// the counts at the top level too: what Pocket Move shows
	return map[string]any{"added": added, "same": same, "spots": added["spots"], "lines": added["lines"], "views": added["views"], "skipped": same}, nil
}
