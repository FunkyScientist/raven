// Package docs serves the public API documentation: an HTML page for people, and
// Markdown, llms.txt and an OpenAPI spec for tools and AI agents.
package docs

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"math"
	"net/http"
	"strconv"
	"strings"
	ttemplate "text/template"
)

//go:embed docs.html docs.md llms.txt openapi.json static
var files embed.FS

var page = template.Must(template.New("docs.html").Funcs(template.FuncMap{
	"trim": strings.TrimSpace,
}).ParseFS(files, "docs.html"))

var text = ttemplate.Must(ttemplate.ParseFS(files, "docs.md", "llms.txt"))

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

// wantsMarkdown reports whether the client prefers Markdown or plain text over HTML,
// which is how most AI agents and CLI fetchers ask.
func wantsMarkdown(r *http.Request) bool {
	if f := r.URL.Query().Get("format"); f == "md" || f == "markdown" {
		return true
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	if strings.Contains(accept, "text/markdown") || strings.Contains(accept, "text/x-markdown") {
		return true
	}
	return strings.Contains(accept, "text/plain") && !strings.Contains(accept, "text/html")
}

// Paths the handler answers; mount each of them on the router.
var Paths = []string{"/docs", "/docs/", "/docs.md", "/llms.txt", "/llms-full.txt", "/openapi.json", "/docs/static/*"}

// Handler serves the docs. accent returns the configured accent colour ("" for the default).
func Handler(baseURL, version string, accent func(context.Context) string) http.Handler {
	d := data{BaseURL: strings.TrimRight(baseURL, "/"), Version: version}
	var buf bytes.Buffer
	if err := page.Execute(&buf, d); err != nil {
		panic(err)
	}
	html := buf.Bytes()

	exec := func(name string) []byte {
		var b bytes.Buffer
		if err := text.ExecuteTemplate(&b, name, d); err != nil {
			panic(err)
		}
		return b.Bytes()
	}
	md, llms := exec("docs.md"), exec("llms.txt")

	spec, _ := files.ReadFile("openapi.json")
	esc, _ := json.Marshal(d.BaseURL)
	spec = bytes.ReplaceAll(spec, []byte("__BASE_URL__"), esc[1:len(esc)-1])

	static, _ := fs.Sub(files, "static")
	assets := http.StripPrefix("/docs/static/", http.FileServerFS(static))

	plain := func(w http.ResponseWriter, ctype string, body []byte) {
		h := w.Header()
		h.Set("Content-Type", ctype)
		h.Set("Cache-Control", "no-cache")
		h.Set("Access-Control-Allow-Origin", "*") // public docs; lets browser-based tools read them
		_, _ = w.Write(body)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		switch p := r.URL.Path; {
		case strings.HasPrefix(p, "/docs/static/"):
			h.Set("Cache-Control", "public, max-age=604800")
			assets.ServeHTTP(w, r)
		case p == "/docs.md" || p == "/llms-full.txt":
			plain(w, "text/markdown; charset=utf-8", md)
		case p == "/llms.txt":
			plain(w, "text/markdown; charset=utf-8", llms)
		case p == "/openapi.json":
			plain(w, "application/json", spec)
		default:
			h.Set("Vary", "Accept")
			if wantsMarkdown(r) {
				plain(w, "text/markdown; charset=utf-8", md)
				return
			}
			h.Set("Link", `</docs.md>; rel="alternate"; type="text/markdown", </openapi.json>; rel="service-desc"; type="application/json", </llms.txt>; rel="describedby"; type="text/markdown"`)
			h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			h.Set("Content-Type", "text/html; charset=utf-8")
			h.Set("Cache-Control", "no-cache")
			_, _ = w.Write(themed(html, accent(r.Context())))
		}
	})
}
