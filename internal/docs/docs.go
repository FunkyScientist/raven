// Package docs serves the public API documentation page.
package docs

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"math"
	"net/http"
	"strconv"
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

const (
	defaultVars = "--accent: #c4f04d; --accent-fg: #1f2a07; --accent-soft: rgba(196,240,77,.1); --accent-half: rgba(196,240,77,.5);"
	defaultIcon = "fill='%23c4f04d'"
)

// themed swaps the default lime for the configured accent (#rrggbb).
func themed(html []byte, accent string) []byte {
	if len(accent) != 7 || accent[0] != '#' || strings.EqualFold(accent, "#c4f04d") {
		return html
	}
	n, err := strconv.ParseUint(accent[1:], 16, 32)
	if err != nil {
		return html
	}
	r, g, b := float64(n>>16&0xff), float64(n>>8&0xff), float64(n&0xff)
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	// dark text on light accents, white on dark ones
	fg := "#ffffff"
	if 0.2126*lin(r)+0.7152*lin(g)+0.0722*lin(b) > 0.35 {
		fg = fmt.Sprintf("#%02x%02x%02x", int(r*0.16), int(g*0.16), int(b*0.16))
	}
	vars := fmt.Sprintf("--accent: %s; --accent-fg: %s; --accent-soft: rgba(%d,%d,%d,.1); --accent-half: rgba(%d,%d,%d,.5);",
		accent, fg, int(r), int(g), int(b), int(r), int(g), int(b))
	out := bytes.Replace(html, []byte(defaultVars), []byte(vars), 1)
	return bytes.Replace(out, []byte(defaultIcon), []byte("fill='%23"+accent[1:]+"'"), 1)
}

// Handler serves GET /docs and its static files under /docs/static/.
// accent returns the configured accent colour ("" for the default).
func Handler(baseURL, version string, accent func(context.Context) string) http.Handler {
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
		_, _ = w.Write(themed(html, accent(r.Context())))
	})
}
