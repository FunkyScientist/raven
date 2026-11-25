// Package render turns an alert into per-platform pieces.
package render

import (
	"fmt"
	"sort"
	"strings"

	"github.com/FunkyScientist/raven/internal/core"
)

func ShortID(m *core.Message) string {
	s := strings.ReplaceAll(m.AlertID.String(), "-", "")
	return s[len(s)-6:]
}

// Footer: "shop-portal · 2026-11-25 14:02 UTC · #a1b2c3"
func Footer(m *core.Message) string {
	return fmt.Sprintf("%s · %s · #%s", m.Project, m.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"), ShortID(m))
}

func LevelLabel(l core.Level) string { return strings.ToUpper(string(l)) }

func Emoji(l core.Level) string {
	switch l {
	case core.Critical:
		return "🔴"
	case core.Warning:
		return "🟠"
	}
	return "🔵"
}

// Color returns an RGB int for embeds/headers.
func Color(l core.Level) int {
	switch l {
	case core.Critical:
		return 0xEF4444
	case core.Warning:
		return 0xF59E0B
	}
	return 0x3B82F6
}

func HexColor(l core.Level) string { return fmt.Sprintf("#%06X", Color(l)) }

// Title returns the subject or a fallback based on the first line of the body.
func Title(m *core.Message) string {
	if s := strings.TrimSpace(m.Subject); s != "" {
		return s
	}
	first, _, _ := strings.Cut(strings.TrimSpace(m.Body), "\n")
	if len([]rune(first)) > 80 {
		first = string([]rune(first)[:79]) + "…"
	}
	if first == "" {
		return "Alert"
	}
	return first
}

// EmailSubject: "[CRITICAL] Payment sync failed · shop-portal"
func EmailSubject(m *core.Message) string {
	prefix := "[" + LevelLabel(m.Level) + "] "
	if m.IsTest {
		prefix = "[TEST] " + prefix
	}
	return prefix + Title(m) + " · " + m.Project
}

type KV struct{ Key, Value string }

// Fields returns metadata as sorted key/value pairs.
func Fields(m *core.Message) []KV {
	keys := make([]string, 0, len(m.Metadata))
	for k := range m.Metadata {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]KV, 0, len(keys))
	for _, k := range keys {
		out = append(out, KV{k, Stringify(m.Metadata[k])})
	}
	return out
}

func Stringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return "null"
	case float64:
		if t == float64(int64(t)) {
			return fmt.Sprintf("%d", int64(t))
		}
		return fmt.Sprintf("%g", t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
