package render

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/FunkyScientist/raven/internal/core"
)

func TestWhatsAppMarkup(t *testing.T) {
	cases := map[string]string{
		"**bold** and *it*":     "*bold* and _it_",
		"# Heading":             "*Heading*",
		"~~gone~~":              "~gone~",
		"[docs](https://x.y/z)": "docs (https://x.y/z)",
		"- one\n- two":          "• one\n• two",
		"```\n**keep**\n```":    "```\n**keep**\n```",
		"a *b* c **d** e":       "a _b_ c *d* e",
	}
	for in, want := range cases {
		if got := WhatsAppMarkup(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestTextsIncludeFooter(t *testing.T) {
	m := &core.Message{AlertID: uuid.MustParse("01938a3b-0000-7000-8000-00000000a1b2"), Project: "shop", Level: core.Critical,
		Subject: "Down", Body: "x", CreatedAt: time.Date(2026, 11, 25, 14, 2, 0, 0, time.UTC), Metadata: map[string]any{"env": "prod"}}
	wa := WhatsAppText(m)
	if !strings.HasPrefix(wa, "🔴 *Down*") || !strings.Contains(wa, "• env: prod") || !strings.Contains(wa, "shop · 2026-11-25 14:02 UTC · #00a1b2") {
		t.Fatalf("whatsapp text:\n%s", wa)
	}
	if !strings.Contains(EmailHTML(m), "Down") || EmailSubject(m) != "[CRITICAL] Down · shop" {
		t.Fatal("email render")
	}
	m.Format, m.Body = core.HTML, `<script>alert(1)</script><b>ok</b>`
	if h := string(BodyHTML(m)); strings.Contains(h, "script") || !strings.Contains(h, "<b>ok</b>") {
		t.Fatalf("html not sanitized: %s", h)
	}
}
