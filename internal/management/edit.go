package management

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MellowYAK/YakRelay/internal/origin"
)

// A revision is an opaque, server-issued reservation generation. A route
// approval is bound to it, not merely to a reusable project name or URL.
func ValidRevision(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
func ValidName(s string) bool {
	if s == "" || strings.TrimSpace(s) != s || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 80 {
		return false
	}
	for _, c := range s {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return false
		}
	}
	return true
}

type EditableStore interface {
	Store
	Edit(context.Context, string, string, string, Project) (Project, error)
	Delete(context.Context, string, string, string) error
}
type EditInput struct {
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	LocalURL string `json:"local_url"`
	Revision string `json:"revision"`
}

func (a API) registerEdits(m *http.ServeMux) {
	m.HandleFunc("PUT /api/v1/projects/{slug}", a.withUser(func(w http.ResponseWriter, r *http.Request, u User, sub string) {
		store, ok := a.Store.(EditableStore)
		if !ok {
			send(w, 503, map[string]string{"error": "editing unavailable"})
			return
		}
		old := r.PathValue("slug")
		var in EditInput
		if !ValidSlug(old) || !readEdit(w, r, &in) || !ValidName(in.Name) || !ValidSlug(in.Slug) || !ValidRevision(in.Revision) {
			send(w, 400, map[string]string{"error": "invalid project edit"})
			return
		}
		o, e := origin.Parse(in.LocalURL)
		if e != nil || !strings.HasPrefix(o.URL, "http://") {
			send(w, 400, map[string]string{"error": "invalid loopback HTTP URL"})
			return
		}
		p, e := store.Edit(r.Context(), sub, old, in.Revision, Project{Name: in.Name, Slug: in.Slug, LocalURL: o.URL})
		if e != nil {
			editError(w, e)
			return
		}
		if a.Dynamic != nil && (old != p.Slug || in.Revision != p.Revision) {
			a.Dynamic.Revoke(reverseKey(sub, old))
		}
		a.decorate(u, &p)
		send(w, 200, p)
	}))
	m.HandleFunc("DELETE /api/v1/projects/{slug}", a.withUser(func(w http.ResponseWriter, r *http.Request, u User, sub string) {
		store, ok := a.Store.(EditableStore)
		if !ok {
			send(w, 503, map[string]string{"error": "editing unavailable"})
			return
		}
		var in struct {
			Revision string `json:"revision"`
		}
		old := r.PathValue("slug")
		if !ValidSlug(old) || !readEdit(w, r, &in) || !ValidRevision(in.Revision) {
			send(w, 400, map[string]string{"error": "invalid deletion"})
			return
		}
		if e := store.Delete(r.Context(), sub, old, in.Revision); e != nil {
			editError(w, e)
			return
		}
		if a.Dynamic != nil {
			a.Dynamic.Revoke(reverseKey(sub, old))
		}
		send(w, 200, map[string]bool{"deleted": true})
	}))
}
func readEdit(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Header.Get("Content-Type") != "application/json" {
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil {
		return false
	}
	var extra any
	return d.Decode(&extra) == io.EOF
}
func editError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, ErrMissing):
		send(w, 404, map[string]string{"error": "project not found"})
	case errors.Is(e, ErrConflict):
		send(w, 409, map[string]string{"error": "project changed or address already exists; refresh"})
	default:
		send(w, 503, map[string]string{"error": "storage unavailable"})
	}
}
