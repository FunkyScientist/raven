package admin

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"github.com/FunkyScientist/raven/internal/events"
)

// Every admin route that isn't explicitly public must return 401 without a session.
func TestRouteAuthSweep(t *testing.T) {
	s := New(Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Bus: events.New()})
	r := chi.NewRouter()
	s.Mount(r)

	params := regexp.MustCompile(`\{[^}]+\}`)
	checked := 0
	for path, item := range s.api.OpenAPI().Paths {
		ops := map[string]*huma.Operation{"GET": item.Get, "POST": item.Post, "PUT": item.Put, "PATCH": item.Patch, "DELETE": item.Delete}
		for method, op := range ops {
			if op == nil || op.Metadata[metaPublic] == true {
				continue
			}
			url := "/admin/api" + params.ReplaceAllString(path, "0190a8d0-0000-7000-8000-000000000000")
			req := httptest.NewRequest(method, url, strings.NewReader("{}"))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Errorf("%s %s: got %d, want 401", method, path, w.Code)
			}
			checked++
		}
	}
	for _, p := range []string{"/admin/api/openapi.json", "/admin/api/events", "/admin/api/does-not-exist"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("GET %s: got %d, want 401", p, w.Code)
		}
	}
	if checked < 10 {
		t.Fatalf("only %d routes checked; is the sweep finding routes?", checked)
	}
}

func TestCrossOriginRejected(t *testing.T) {
	s := New(Deps{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	r := chi.NewRouter()
	s.Mount(r)
	req := httptest.NewRequest("POST", "/admin/api/auth/login", strings.NewReader(`{}`))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST: got %d, want 403", w.Code)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Shop Portal": "shop-portal", "  Hello__World!! ": "hello-world", "Ünïcode 2": "n-code-2"} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every {param} in a path must be declared, or Huma silently leaves it zero.
func TestPathParamsDeclared(t *testing.T) {
	re := regexp.MustCompile(`\{(\w+)\}`)
	for path, item := range OpenAPI().Paths {
		ops := map[string]*huma.Operation{"GET": item.Get, "POST": item.Post, "PUT": item.Put, "PATCH": item.Patch, "DELETE": item.Delete}
		for method, op := range ops {
			if op == nil {
				continue
			}
			declared := map[string]bool{}
			for _, p := range op.Parameters {
				if p.In == "path" {
					declared[p.Name] = true
				}
			}
			for _, m := range re.FindAllStringSubmatch(path, -1) {
				if !declared[m[1]] {
					t.Errorf("%s %s: path param %q not declared (embedded unexported struct?)", method, path, m[1])
				}
			}
		}
	}
}
