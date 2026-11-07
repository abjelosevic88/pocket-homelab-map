package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-map/internal/immich"
	"github.com/abjelosevic88/pocket-homelab-map/internal/store"
)

// ---- Immich: the photos that know where they were taken ----
//
// Immich is not a Pocket app: Pocket Core keeps the person's Immich address
// and key (Core → Services) and hands them to Map for that person only.
// Without Pocket Core the photo layer is greyed with what to do. The
// browser never sees the key: thumbnails come through Map.

// serviceUses is the manifest's Services.
var serviceUses = []core.ServiceUse{
	{Type: "immich", Reason: "Show your photos on the map where they were taken"},
}

var serviceNames = map[string]string{"immich": "Immich"}

// immichFor is the person's Immich and the address a browser opens.
func (s *Server) immichFor(ctx context.Context, uid int64) (*immich.Client, string, error) {
	if !s.core.Configured() {
		return nil, "", &notConnected{"Immich comes through Pocket Core, and there is none on this box"}
	}
	u, err := s.store.GetUser(ctx, uid)
	if err != nil {
		return nil, "", err
	}
	cred, err := s.core.ServiceFor(ctx, u.Email, "immich")
	if err != nil {
		return nil, "", err
	}
	if cred == nil || cred.URL == "" || cred.Key == "" {
		return nil, "", &notConnected{"Immich is not set up in Pocket Core (Services)"}
	}
	return immich.New(cred.URL, cred.Key, 30*time.Second), firstNonEmpty(cred.PublicURL, cred.URL), nil
}

// serviceState says whether a service works for a person, in the same
// words as an app's state.
func (s *Server) serviceState(ctx context.Context, u *store.User, typ string) appState {
	name := serviceNames[typ]
	out := appState{Slug: typ, Name: name, Reason: "Photos with a place, from your Immich", Mode: modeCore, On: []string{}}
	if !s.core.Configured() || u == nil {
		out.State, out.Detail, out.Fix = "no_core", "needs Pocket Core", "Connect Map to Pocket Core and add your Immich there (Services)"
		return out
	}
	on, reason := s.core.LinkOn(ctx, u.Email, "service:"+typ, "account")
	if on {
		out.Via, out.State, out.On = modeCore, "on", []string{"account"}
		return out
	}
	switch reason {
	case "off_person", "off_admin":
		out.State, out.Fix = "link_off", "Switch on Map → Immich in Pocket Core (Links)"
	case "target_missing", "no_credential", "not_configured":
		out.State, out.Fix = "not_set_up", "Add your Immich address and API key in Pocket Core → Services"
	default:
		out.State, out.Fix = stateOf(reason)
	}
	out.Detail = firstNonEmpty(linkReason(name, reason), reason)
	return out
}

// handlePhotoThumb sends a photo's small picture (the key stays here).
func (s *Server) handlePhotoThumb(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if s.cfg.DemoData {
		demoThumb(w, chiParam(r, "id"))
		return
	}
	ic, _, err := s.immichFor(ctx, actorID(ctx))
	if err != nil {
		var nc *notConnected
		if errors.As(err, &nc) {
			writeErr(w, http.StatusNotFound, nc.msg)
			return
		}
		writeErr(w, http.StatusBadGateway, "Immich: "+err.Error())
		return
	}
	size := "thumbnail"
	if r.URL.Query().Get("size") == "preview" {
		size = "preview"
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	if err := ic.Thumbnail(ctx, w, chiParam(r, "id"), size); err != nil {
		writeErr(w, http.StatusBadGateway, "Immich: "+err.Error())
	}
}
