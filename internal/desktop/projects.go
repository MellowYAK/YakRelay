package desktop

import (
	"encoding/json"
	"github.com/MellowYAK/YakRelay/internal/management"
	"github.com/MellowYAK/YakRelay/internal/origin"
	"net/http"
	"strings"
)

func (s *Session) editProject(w http.ResponseWriter, r *http.Request) {
	old := r.PostForm.Get("old_slug")
	in := management.EditInput{Name: strings.TrimSpace(r.PostForm.Get("name")), Slug: strings.TrimSpace(r.PostForm.Get("slug")), LocalURL: strings.TrimSpace(r.PostForm.Get("local_url")), Revision: r.PostForm.Get("revision")}
	o, e := origin.Parse(in.LocalURL)
	if !management.ValidSlug(old) || !management.ValidName(in.Name) || !management.ValidSlug(in.Slug) || !management.ValidRevision(in.Revision) || e != nil || !strings.HasPrefix(o.URL, "http://") {
		s.page(w, r, "Invalid project details. Refresh and check the fields.")
		return
	}
	in.LocalURL = o.URL
	delete(s.nativeCredentials, s.transportKey(old)+"|"+in.Revision)
	if !s.transports.stop(s.transportKey(old)) {
		s.page(w, r, "Owned connection still stopping; retry edit.")
		return
	}
	b, _ := json.Marshal(in)
	var p management.Project
	if e = s.api(r.Context(), "PUT", "/api/v1/projects/"+old, strings.NewReader(string(b)), &p); e != nil {
		s.page(w, r, "Could not save project: "+e.Error()+". Refresh or update the server.")
		return
	}
	http.Redirect(w, r, s.Path(), 303)
}
func (s *Session) deleteProject(w http.ResponseWriter, r *http.Request) {
	slug := r.PostForm.Get("slug")
	rev := r.PostForm.Get("revision")
	if !management.ValidSlug(slug) || !management.ValidRevision(rev) || r.PostForm.Get("confirm") != slug {
		s.page(w, r, "Deletion not confirmed. Type the exact project URL name.")
		return
	}
	delete(s.nativeCredentials, s.transportKey(slug)+"|"+rev)
	if !s.transports.stop(s.transportKey(slug)) {
		s.page(w, r, "Owned connection still stopping; retry deletion.")
		return
	}
	b, _ := json.Marshal(map[string]string{"revision": rev})
	var result struct {
		Deleted bool `json:"deleted"`
	}
	if e := s.api(r.Context(), "DELETE", "/api/v1/projects/"+slug, strings.NewReader(string(b)), &result); e != nil {
		s.page(w, r, "Could not delete project: "+e.Error())
		return
	}
	if !result.Deleted {
		s.page(w, r, "Server did not confirm deletion.")
		return
	}
	http.Redirect(w, r, s.Path(), 303)
}
