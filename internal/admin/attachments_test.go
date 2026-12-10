package admin

import "testing"

func TestInlineType(t *testing.T) {
	cases := []struct {
		in, ct string
		inline bool
	}{
		{"image/png", "image/png", true},
		{"application/pdf", "application/pdf", true},
		{"text/plain; charset=latin1", "text/plain; charset=utf-8", true},
		{"application/json", "text/plain; charset=utf-8", true},
		{"image/svg+xml", "image/svg+xml", false},
		{"text/html", "text/html", false},
		{"application/zip", "application/zip", false},
		{"garbage;;", "application/octet-stream", false},
	}
	for _, c := range cases {
		ct, inline := inlineType(c.in)
		if ct != c.ct || inline != c.inline {
			t.Errorf("inlineType(%q) = %q, %v; want %q, %v", c.in, ct, inline, c.ct, c.inline)
		}
	}
}
