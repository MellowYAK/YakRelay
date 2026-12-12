package desktop

import (
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	release "github.com/MellowYAK/YakRelay"
	"github.com/MellowYAK/YakRelay/internal/buildinfo"
)

type releaseNote struct {
	Heading string
	Lines   []string
}

func releaseNotes(raw string) []releaseNote {
	var entries []releaseNote
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			entries = append(entries, releaseNote{Heading: strings.TrimPrefix(line, "## ")})
			continue
		}
		if strings.HasPrefix(line, "- ") && len(entries) > 0 {
			entries[len(entries)-1].Lines = append(entries[len(entries)-1].Lines, strings.TrimPrefix(line, "- "))
		}
	}
	return entries
}
func installedAt(dir string) string {
	f, e := os.Open(filepath.Join(dir, "installed-at.txt"))
	if e != nil {
		return "Not recorded (portable build)"
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 129))
	if e != nil || len(b) > 128 {
		return "Not recorded"
	}
	t, e := time.Parse(time.RFC3339Nano, strings.TrimSpace(string(b)))
	if e != nil {
		return "Not recorded"
	}
	return t.Local().Format("2006-01-02 15:04:05 MST (UTC-07:00)")
}
func (s *Session) about(w http.ResponseWriter) {
	dir := ""
	if exe, e := os.Executable(); e == nil {
		dir = filepath.Dir(exe)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = aboutPage.Execute(w, struct {
		Path, Version, Installed string
		Notes                    []releaseNote
	}{s.Path(), buildinfo.Version, installedAt(dir), releaseNotes(release.Changelog)})
}

var aboutPage = template.Must(template.New("about").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>About YakRelay</title><style>
:root{font-family:Segoe UI,system-ui,sans-serif;color:#e7edf5;background:#101827;color-scheme:dark}body{max-width:860px;margin:48px auto;padding:0 24px}a{color:#72e3c2}section{background:#1a2639;border:1px solid #324259;border-radius:14px;padding:24px;margin:22px 0}p,li{line-height:1.65;color:#c4d1e1}h1,h2{margin-top:0}h2{font-size:20px}.label{color:#9eafc4;font-size:13px}.version{font-size:30px;font-weight:700;color:#72e3c2}</style>
<a href="{{.Path}}">Back to dashboard</a><h1>About YakRelay</h1><section><div class="label">Installed client version</div><div class="version">{{.Version}}</div><p>Installed at: {{.Installed}}</p><p>Development preview. Version history is bundled with this release, not a live update check.</p></section><h2>What's new &amp; release history</h2>{{range .Notes}}<section><h2>{{.Heading}}</h2><ul>{{range .Lines}}<li>{{.}}</li>{{end}}</ul></section>{{end}}</html>`))
