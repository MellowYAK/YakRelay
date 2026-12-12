// Package pilot is the loopback-only, manually provisioned development registry.
// It is not the production identity or enrollment service.
package pilot

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/MellowYAK/YakRelay/internal/origin"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const Schema = 1

var slugPattern = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,47}$")

type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Route struct {
	User              string `json:"user"`
	Project           string `json:"project"`
	Device            string `json:"device"`
	Origin            string `json:"origin"`
	RelayPort         int    `json:"relay_port"`
	TokenSHA256       string `json:"token_sha256"`
	AdapterCertSHA256 string `json:"adapter_cert_sha256"`
}

func (r Route) Path() string { return "/" + r.User + "/" + r.Project + "/mcp" }

type Registry struct {
	Schema int     `json:"schema"`
	Users  []User  `json:"users"`
	Routes []Route `json:"routes"`
}

func (r Registry) Validate() error {
	if r.Schema != Schema {
		return errors.New("unsupported pilot registry schema")
	}
	if len(r.Users) == 0 || len(r.Users) > 32 || len(r.Routes) > 128 {
		return errors.New("invalid pilot registry size")
	}
	users := map[string]bool{}
	paths := map[string]bool{}
	ports := map[int]bool{}
	hashes := map[string]bool{}
	pins := map[string]bool{}
	for _, u := range r.Users {
		if !slugPattern.MatchString(u.ID) || strings.ToLower(u.Name) != u.ID || users[u.ID] {
			return errors.New("invalid or duplicate user")
		}
		users[u.ID] = true
	}
	for _, v := range r.Routes {
		if !users[v.User] || !slugPattern.MatchString(v.Project) || !slugPattern.MatchString(v.Device) {
			return errors.New("invalid route identity")
		}
		o, e := validateOrigin(v.Origin)
		if e != nil || o != v.Origin {
			return errors.New("pilot requires canonical loopback HTTP origin")
		}
		if v.RelayPort < 20000 || v.RelayPort > 29999 || ports[v.RelayPort] || paths[v.Path()] {
			return errors.New("invalid or duplicate route or private port")
		}
		b, e := hex.DecodeString(v.TokenSHA256)
		if e != nil || len(b) != 32 || strings.ToLower(v.TokenSHA256) != v.TokenSHA256 || hashes[v.TokenSHA256] {
			return errors.New("invalid or reused token digest")
		}
		if !validDigest(v.AdapterCertSHA256) || pins[v.AdapterCertSHA256] {
			return errors.New("invalid or reused adapter certificate pin")
		}
		pins[v.AdapterCertSHA256] = true
		paths[v.Path()] = true
		ports[v.RelayPort] = true
		hashes[v.TokenSHA256] = true
	}
	return nil
}
func Load(path string) (Registry, error) {
	var r Registry
	f, e := os.Open(path)
	if e != nil {
		return r, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if e != nil {
		return r, e
	}
	if len(b) > 1<<20 {
		return r, errors.New("registry too large")
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if e = d.Decode(&r); e != nil {
		return r, e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return r, errors.New("trailing registry data")
	}
	return r, r.Validate()
}
func Init(path, name string) error {
	r := Registry{Schema: Schema, Users: []User{{ID: strings.ToLower(name), Name: name}}, Routes: []Route{}}
	if e := r.Validate(); e != nil {
		return e
	}
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(append(b, '\n'))
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	return closeErr
}
func Add(path string, v Route) error {
	lock, e := os.OpenFile(path+".lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("registry locked or unavailable; inspect before retrying")
	}
	lock.Close()
	defer os.Remove(path + ".lock")
	r, e := Load(path)
	if e != nil {
		return e
	}
	r.Routes = append(r.Routes, v)
	if e = r.Validate(); e != nil {
		return e
	}
	b, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".pilot-registry-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(append(b, '\n'))
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func Print(r Registry, out io.Writer) error {
	fmt.Fprintf(out, "Pilot users: %d; routes: %d (configuration only, not live connections)\n", len(r.Users), len(r.Routes))
	for _, u := range r.Users {
		fmt.Fprintf(out, "USER %s (%s)\n", u.ID, u.Name)
	}
	for _, v := range r.Routes {
		fmt.Fprintf(out, "ROUTE %s device=%s origin=%s private_port=%d\n", v.Path(), v.Device, v.Origin, v.RelayPort)
	}
	return nil
}

func validateOrigin(raw string) (string, error) {
	o, e := origin.Parse(raw)
	if e != nil || !strings.HasPrefix(o.URL, "http://") || o.URL != raw {
		return "", errors.New("pilot requires canonical loopback HTTP origin")
	}
	return o.URL, nil
}
func validDigest(raw string) bool {
	b, e := hex.DecodeString(raw)
	return e == nil && len(b) == 32 && strings.ToLower(raw) == raw
}
