package store

import (
	"encoding/json"
	"math"
	"strings"
)

// User is an account on this box.
type User struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"` // admin | member
	CreatedAt    string `json:"created_at"`
}

// APIToken is a personal access token (hash stored, plaintext shown once).
type APIToken struct {
	ID         int64   `json:"id"`
	UserID     int64   `json:"user_id"`
	Name       string  `json:"name"`
	Prefix     string  `json:"prefix"`
	LastUsedAt *string `json:"last_used_at"`
	CreatedAt  string  `json:"created_at"`
}

// SpotKinds are the pins a spot can wear (the API checks against these).
var SpotKinds = []string{"pin", "home", "work", "food", "coffee", "view", "nature", "camp", "parking", "shop", "culture", "sport", "star"}

// Periods a view can show.
var Periods = []string{"today", "7d", "30d", "90d", "year", "all", "custom"}

// Pt is one point of a track: latitude, longitude, height (nil when the
// file had none) and, for a recorded track, the time (unix seconds).
type Pt struct {
	Lat float64
	Lng float64
	Ele *float64
	T   int64
}

// MarshalJSON writes a point as [lat, lng, ele] or [lat, lng, ele, t].
func (p Pt) MarshalJSON() ([]byte, error) {
	var ele any
	if p.Ele != nil {
		ele = math.Round(*p.Ele*10) / 10
	}
	if p.T != 0 {
		return json.Marshal([]any{round6(p.Lat), round6(p.Lng), ele, p.T})
	}
	return json.Marshal([]any{round6(p.Lat), round6(p.Lng), ele})
}

// UnmarshalJSON reads [lat, lng], [lat, lng, ele] or [lat, lng, ele, t].
func (p *Pt) UnmarshalJSON(b []byte) error {
	var a []*float64
	if err := json.Unmarshal(b, &a); err != nil {
		return err
	}
	if len(a) < 2 || a[0] == nil || a[1] == nil {
		return nil
	}
	p.Lat, p.Lng = *a[0], *a[1]
	if len(a) > 2 && a[2] != nil {
		v := *a[2]
		p.Ele = &v
	}
	if len(a) > 3 && a[3] != nil {
		p.T = int64(*a[3])
	}
	return nil
}

func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// Spot is a pin of your own.
type Spot struct {
	ID        int64   `json:"id"`
	UserID    int64   `json:"-"`
	Name      string  `json:"name"`
	Note      string  `json:"note"`
	Kind      string  `json:"kind"`
	List      string  `json:"list"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	Address   string  `json:"address"`
	Date      string  `json:"date"`
	LinkURL   string  `json:"link_url"`
	Source    string  `json:"source"`
	SourceRef string  `json:"source_ref"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

// Line is a line of your own, drawn or from a file.
type Line struct {
	ID        int64        `json:"id"`
	UserID    int64        `json:"-"`
	Name      string       `json:"name"`
	Note      string       `json:"note"`
	Color     string       `json:"color"`
	List      string       `json:"list"`
	Line      [][2]float64 `json:"line"`
	DistanceM float64      `json:"distance_m"`
	Date      string       `json:"date"`
	Source    string       `json:"source"`
	SourceRef string       `json:"source_ref"`
	CreatedAt string       `json:"created_at"`
	UpdatedAt string       `json:"updated_at"`
}

// View is a saved way of looking at the map.
type View struct {
	ID        int64    `json:"id"`
	UserID    int64    `json:"-"`
	Name      string   `json:"name"`
	Layers    []string `json:"layers"`
	Period    string   `json:"period"`
	DateFrom  string   `json:"date_from"`
	DateTo    string   `json:"date_to"`
	Lat       *float64 `json:"lat"`
	Lng       *float64 `json:"lng"`
	Zoom      int      `json:"zoom"`
	Position  int      `json:"position"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// Conn is one person's connection to a sibling Pocket app.
type Conn struct {
	Mode      string `json:"mode,omitempty"`
	URL       string `json:"url,omitempty"`
	Token     string `json:"token,omitempty"`
	PublicURL string `json:"public_url,omitempty"`
}

// Settings are the box-wide values plus one person's preferences and their
// own connections.
type Settings struct {
	Title         string `json:"title"`
	SetupComplete bool   `json:"setup_complete"`

	DateFormat string `json:"date_format"`
	TimeFormat string `json:"time_format"`
	WeekStart  int    `json:"week_start"` // 1 = Monday, 7 = Sunday

	// The map.
	Units       string          `json:"units"`     // metric | imperial
	MapStyle    string          `json:"map_style"` // streets | topo | satellite
	Period      string          `json:"period"`    // what the map opens with: today | 7d | 30d | 90d | year | all
	Layers      map[string]bool `json:"layers"`    // which layers are on (missing = the layer's default)
	HomeLat     *float64        `json:"home_lat"`  // where an empty map opens
	HomeLng     *float64        `json:"home_lng"`
	HomeZoom    int             `json:"home_zoom"`
	Cluster     bool            `json:"cluster"`      // many pins close together become one number
	Online      bool            `json:"online"`       // place search from OpenStreetMap (Nominatim)
	PhotoThumbs bool            `json:"photo_thumbs"` // photos show as small pictures, not dots
	AIHelp      bool            `json:"ai_help"`

	// Each sibling Pocket app, by slug.
	Conns map[string]Conn `json:"conns"`

	// AI: Pocket AI through Core, or an OpenAI-compatible API with the
	// person's own key.
	AIProvider    string `json:"ai_provider"` // auto | pocket | openai
	AIPocketModel string `json:"ai_pocket_model"`
	OpenAIKey     string `json:"openai_api_key"`
	OpenAIModel   string `json:"openai_model"`
	OpenAIBaseURL string `json:"openai_base_url"`
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// CleanTags trims, de-duplicates and caps a list of tags.
func CleanTags(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.TrimSpace(strings.TrimPrefix(t, "#"))
		k := strings.ToLower(t)
		if t == "" || seen[k] || len(out) >= 20 {
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	return out
}
