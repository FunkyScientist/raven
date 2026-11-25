// Package docs serves the public API documentation page.
package docs

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed docs.html static
var files embed.FS

var page = template.Must(template.New("docs.html").Funcs(template.FuncMap{
	"trim": strings.TrimSpace,
}).ParseFS(files, "docs.html"))

type data struct {
	BaseURL string
	Version string
}

// Handler serves GET /docs and its static files under /docs/static/.
func Handler(baseURL, version string) http.Handler {
	var buf bytes.Buffer
	if err := page.Execute(&buf, data{BaseURL: strings.TrimRight(baseURL, "/"), Version: version}); err != nil {
		panic(err)
	}
	html := buf.Bytes()
	static, _ := fs.Sub(files, "static")
	assets := http.StripPrefix("/docs/static/", http.FileServerFS(static))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/docs/static/") {
			h.Set("Cache-Control", "public, max-age=604800")
			assets.ServeHTTP(w, r)
			return
		}
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		_, _ = w.Write(html)
	})
}
