package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// ---- spots ----

const spotCols = `id, user_id, name, note, kind, list, lat, lng, address, date, link_url, source, source_ref, created_at, updated_at`

func scanSpot(sc interface{ Scan(...any) error }) (*Spot, error) {
	var p Spot
	if err := sc.Scan(&p.ID, &p.UserID, &p.Name, &p.Note, &p.Kind, &p.List, &p.Lat, &p.Lng, &p.Address, &p.Date, &p.LinkURL, &p.Source, &p.SourceRef, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	return &p, nil
}

// SpotFilter narrows a list of spots.
type SpotFilter struct {
	Q    string
	List string // "" = every list
}

// ListSpots lists one person's spots by list and name.
func (s *Store) ListSpots(ctx context.Context, uid int64, f SpotFilter) ([]*Spot, error) {
	q := `SELECT ` + spotCols + ` FROM spots WHERE user_id = ?`
	args := []any{uid}
	if f.List != "" {
		q += ` AND list = ?`
		args = append(args, f.List)
	}
	if t := strings.TrimSpace(f.Q); t != "" {
		q += ` AND (name LIKE ? OR note LIKE ? OR address LIKE ? OR list LIKE ?)`
		like := "%" + t + "%"
		args = append(args, like, like, like, like)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY list COLLATE NOCASE, name COLLATE NOCASE, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Spot{}
	for rows.Next() {
		p, err := scanSpot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetSpot is one of a person's spots.
func (s *Store) GetSpot(ctx context.Context, uid, id int64) (*Spot, error) {
	return scanSpot(s.DB.QueryRowContext(ctx, `SELECT `+spotCols+` FROM spots WHERE user_id = ? AND id = ?`, uid, id))
}

// SpotBySource finds the spot an app added under its own reference.
func (s *Store) SpotBySource(ctx context.Context, uid int64, source, ref string) (*Spot, error) {
	return scanSpot(s.DB.QueryRowContext(ctx, `SELECT `+spotCols+` FROM spots WHERE user_id = ? AND source = ? AND source_ref = ?`, uid, source, ref))
}

// CreateSpot adds a spot.
func (s *Store) CreateSpot(ctx context.Context, uid int64, p *Spot) error {
	p.UserID = uid
	now := Now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO spots (user_id, name, note, kind, list, lat, lng, address, date, link_url, source, source_ref, created_at, updated_at)
	  VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, uid, p.Name, p.Note, p.Kind, p.List, p.Lat, p.Lng, p.Address, p.Date, p.LinkURL, p.Source, p.SourceRef, now, now)
	if err != nil {
		return conflict(err)
	}
	p.ID, _ = res.LastInsertId()
	p.CreatedAt, p.UpdatedAt = now, now
	return nil
}

// UpdateSpot saves a spot (never its owner or where it came from).
func (s *Store) UpdateSpot(ctx context.Context, uid int64, p *Spot) error {
	p.UpdatedAt = Now()
	res, err := s.DB.ExecContext(ctx, `UPDATE spots SET name = ?, note = ?, kind = ?, list = ?, lat = ?, lng = ?, address = ?, date = ?, link_url = ?, updated_at = ?
	  WHERE user_id = ? AND id = ?`, p.Name, p.Note, p.Kind, p.List, p.Lat, p.Lng, p.Address, p.Date, p.LinkURL, p.UpdatedAt, uid, p.ID)
	return affected(res, err)
}

// DeleteSpot removes a spot.
func (s *Store) DeleteSpot(ctx context.Context, uid, id int64) error {
	return affected(s.DB.ExecContext(ctx, `DELETE FROM spots WHERE user_id = ? AND id = ?`, uid, id))
}

// Lists are the names of a person's lists with how many spots and lines each has.
func (s *Store) Lists(ctx context.Context, uid int64) ([]ListCount, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT list, SUM(s), SUM(l) FROM (
	    SELECT list, 1 AS s, 0 AS l FROM spots WHERE user_id = ? AND list <> ''
	    UNION ALL SELECT list, 0, 1 FROM lines WHERE user_id = ? AND list <> '')
	  GROUP BY list ORDER BY list COLLATE NOCASE`, uid, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ListCount{}
	for rows.Next() {
		var c ListCount
		if err := rows.Scan(&c.Name, &c.Spots, &c.Lines); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListCount is one list and what is in it.
type ListCount struct {
	Name  string `json:"name"`
	Spots int    `json:"spots"`
	Lines int    `json:"lines"`
}

// ---- lines ----

const lineCols = `id, user_id, name, note, color, list, line, distance_m, date, source, source_ref, created_at, updated_at`

func scanLine(sc interface{ Scan(...any) error }) (*Line, error) {
	var l Line
	var line string
	if err := sc.Scan(&l.ID, &l.UserID, &l.Name, &l.Note, &l.Color, &l.List, &line, &l.DistanceM, &l.Date, &l.Source, &l.SourceRef, &l.CreatedAt, &l.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	_ = json.Unmarshal([]byte(line), &l.Line)
	if l.Line == nil {
		l.Line = [][2]float64{}
	}
	return &l, nil
}

// ListLines lists one person's lines.
func (s *Store) ListLines(ctx context.Context, uid int64, f SpotFilter) ([]*Line, error) {
	q := `SELECT ` + lineCols + ` FROM lines WHERE user_id = ?`
	args := []any{uid}
	if f.List != "" {
		q += ` AND list = ?`
		args = append(args, f.List)
	}
	if t := strings.TrimSpace(f.Q); t != "" {
		q += ` AND (name LIKE ? OR note LIKE ? OR list LIKE ?)`
		like := "%" + t + "%"
		args = append(args, like, like, like)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY list COLLATE NOCASE, name COLLATE NOCASE, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Line{}
	for rows.Next() {
		l, err := scanLine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetLine is one of a person's lines.
func (s *Store) GetLine(ctx context.Context, uid, id int64) (*Line, error) {
	return scanLine(s.DB.QueryRowContext(ctx, `SELECT `+lineCols+` FROM lines WHERE user_id = ? AND id = ?`, uid, id))
}

// LineBySource finds the line an app added under its own reference.
func (s *Store) LineBySource(ctx context.Context, uid int64, source, ref string) (*Line, error) {
	return scanLine(s.DB.QueryRowContext(ctx, `SELECT `+lineCols+` FROM lines WHERE user_id = ? AND source = ? AND source_ref = ?`, uid, source, ref))
}

// CreateLine adds a line.
func (s *Store) CreateLine(ctx context.Context, uid int64, l *Line) error {
	l.UserID = uid
	now := Now()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO lines (user_id, name, note, color, list, line, distance_m, date, source, source_ref, created_at, updated_at)
	  VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, uid, l.Name, l.Note, l.Color, l.List, toJSON(nonNilLine(l.Line)), l.DistanceM, l.Date, l.Source, l.SourceRef, now, now)
	if err != nil {
		return conflict(err)
	}
	l.ID, _ = res.LastInsertId()
	l.CreatedAt, l.UpdatedAt = now, now
	return nil
}

// UpdateLine saves a line.
func (s *Store) UpdateLine(ctx context.Context, uid int64, l *Line) error {
	l.UpdatedAt = Now()
	res, err := s.DB.ExecContext(ctx, `UPDATE lines SET name = ?, note = ?, color = ?, list = ?, line = ?, distance_m = ?, date = ?, updated_at = ? WHERE user_id = ? AND id = ?`,
		l.Name, l.Note, l.Color, l.List, toJSON(nonNilLine(l.Line)), l.DistanceM, l.Date, l.UpdatedAt, uid, l.ID)
	return affected(res, err)
}

// DeleteLine removes a line.
func (s *Store) DeleteLine(ctx context.Context, uid, id int64) error {
	return affected(s.DB.ExecContext(ctx, `DELETE FROM lines WHERE user_id = ? AND id = ?`, uid, id))
}

func nonNilLine(l [][2]float64) [][2]float64 {
	if l == nil {
		return [][2]float64{}
	}
	return l
}

// ---- views ----

const viewCols = `id, user_id, name, layers, period, date_from, date_to, lat, lng, zoom, position, created_at, updated_at`

func scanView(sc interface{ Scan(...any) error }) (*View, error) {
	var v View
	var layers string
	var lat, lng sql.NullFloat64
	if err := sc.Scan(&v.ID, &v.UserID, &v.Name, &layers, &v.Period, &v.DateFrom, &v.DateTo, &lat, &lng, &v.Zoom, &v.Position, &v.CreatedAt, &v.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	_ = json.Unmarshal([]byte(layers), &v.Layers)
	if v.Layers == nil {
		v.Layers = []string{}
	}
	if lat.Valid && lng.Valid {
		v.Lat, v.Lng = &lat.Float64, &lng.Float64
	}
	return &v, nil
}

// ListViews lists one person's saved views in their order.
func (s *Store) ListViews(ctx context.Context, uid int64) ([]*View, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+viewCols+` FROM views WHERE user_id = ? ORDER BY position, id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*View{}
	for rows.Next() {
		v, err := scanView(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetView is one saved view.
func (s *Store) GetView(ctx context.Context, uid, id int64) (*View, error) {
	return scanView(s.DB.QueryRowContext(ctx, `SELECT `+viewCols+` FROM views WHERE user_id = ? AND id = ?`, uid, id))
}

// CreateView saves a new view at the end of the list.
func (s *Store) CreateView(ctx context.Context, uid int64, v *View) error {
	v.UserID = uid
	now := Now()
	if v.Layers == nil {
		v.Layers = []string{}
	}
	var pos int
	_ = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), 0) + 1 FROM views WHERE user_id = ?`, uid).Scan(&pos)
	v.Position = pos
	res, err := s.DB.ExecContext(ctx, `INSERT INTO views (user_id, name, layers, period, date_from, date_to, lat, lng, zoom, position, created_at, updated_at)
	  VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, uid, v.Name, toJSON(v.Layers), v.Period, v.DateFrom, v.DateTo, nullF(v.Lat), nullF(v.Lng), v.Zoom, v.Position, now, now)
	if err != nil {
		return err
	}
	v.ID, _ = res.LastInsertId()
	v.CreatedAt, v.UpdatedAt = now, now
	return nil
}

// UpdateView saves a view.
func (s *Store) UpdateView(ctx context.Context, uid int64, v *View) error {
	v.UpdatedAt = Now()
	if v.Layers == nil {
		v.Layers = []string{}
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE views SET name = ?, layers = ?, period = ?, date_from = ?, date_to = ?, lat = ?, lng = ?, zoom = ?, position = ?, updated_at = ?
	  WHERE user_id = ? AND id = ?`, v.Name, toJSON(v.Layers), v.Period, v.DateFrom, v.DateTo, nullF(v.Lat), nullF(v.Lng), v.Zoom, v.Position, v.UpdatedAt, uid, v.ID)
	return affected(res, err)
}

// DeleteView removes a saved view.
func (s *Store) DeleteView(ctx context.Context, uid, id int64) error {
	return affected(s.DB.ExecContext(ctx, `DELETE FROM views WHERE user_id = ? AND id = ?`, uid, id))
}

func nullF(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return conflict(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
