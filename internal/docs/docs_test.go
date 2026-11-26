package docs

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestThemed(t *testing.T) {
	page := []byte("<link href=\"x " + defaultIcon + "\"><style>:root{" + defaultVars + "}</style>")

	if got := themed(page, ""); string(got) != string(page) {
		t.Fatal("empty accent should leave the page alone")
	}
	if got := themed(page, "#C4F04D"); string(got) != string(page) {
		t.Fatal("the default accent should leave the page alone")
	}

	dark := string(themed(page, "#1d4ed8"))
	if !strings.Contains(dark, "--accent: #1d4ed8; --accent-fg: #ffffff;") || !strings.Contains(dark, "fill='%231d4ed8'") {
		t.Fatalf("dark accent not applied: %s", dark)
	}
	light := string(themed(page, "#fbbf24"))
	if strings.Contains(light, "--accent-fg: #ffffff") || !strings.Contains(light, "rgba(251,191,36,.1)") {
		t.Fatalf("light accent should get dark text: %s", light)
	}
	if got := themed(page, "#zzzzzz"); string(got) != string(page) {
		t.Fatal("invalid accent should leave the page alone")
	}
}

func TestAgentFormats(t *testing.T) {
	h := Handler("https://alerts.example.com/", "dev", func(context.Context) string { return "" })
	get := func(path, accept string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	if w := get("/docs", "text/html,application/xhtml+xml,*/*;q=0.8"); !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("browsers should get HTML, got %q", w.Header().Get("Content-Type"))
	}
	for _, c := range []struct{ path, accept string }{
		{"/docs", "text/markdown"}, {"/docs", "text/plain"}, {"/docs?format=md", ""}, {"/docs.md", ""}, {"/llms-full.txt", ""},
	} {
		w := get(c.path, c.accept)
		body := w.Body.String()
		if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/markdown") || !strings.HasPrefix(body, "# Raven API") ||
			!strings.Contains(body, "https://alerts.example.com/v1/alerts") || strings.Contains(body, "{{") {
			t.Fatalf("%s (Accept %q) should be the Markdown reference: %.200s", c.path, c.accept, body)
		}
	}
	if body := get("/llms.txt", "").Body.String(); !strings.Contains(body, "https://alerts.example.com/docs.md") {
		t.Fatalf("llms.txt should link the Markdown: %s", body)
	}

	var spec struct {
		OpenAPI string                 `json:"openapi"`
		Servers []struct{ URL string } `json:"servers"`
		Paths   map[string]any         `json:"paths"`
	}
	if err := json.Unmarshal(get("/openapi.json", "").Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	if spec.Servers[0].URL != "https://alerts.example.com" || len(spec.Paths) != 4 {
		t.Fatalf("bad spec: %+v", spec)
	}
}
