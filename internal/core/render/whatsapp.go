package render

import (
	"regexp"
	"strings"

	"github.com/FunkyScientist/raven/internal/core"
)

var (
	mdBold     = regexp.MustCompile(`\*\*(.+?)\*\*|__(.+?)__`)
	mdItalic   = regexp.MustCompile(`(^|[^*\w])\*([^*\n]+?)\*([^*\w]|$)`)
	mdStrike   = regexp.MustCompile(`~~(.+?)~~`)
	mdHeading  = regexp.MustCompile(`(?m)^#{1,6}\s+(.+)$`)
	mdLink     = regexp.MustCompile(`\[([^\]]+)\]\((\S+?)\)`)
	mdBullet   = regexp.MustCompile(`(?m)^\s*[-*+]\s+`)
	boldMarker = "\x00B\x00"
)

// WhatsAppMarkup converts common Markdown to WhatsApp formatting.
func WhatsAppMarkup(s string) string {
	// protect fenced code blocks (``` works as-is in WhatsApp)
	parts := strings.Split(s, "```")
	for i := 0; i < len(parts); i += 2 {
		p := parts[i]
		p = mdHeading.ReplaceAllString(p, boldMarker+"$1"+boldMarker)
		p = mdBold.ReplaceAllStringFunc(p, func(m string) string {
			sub := mdBold.FindStringSubmatch(m)
			inner := sub[1]
			if inner == "" {
				inner = sub[2]
			}
			return boldMarker + inner + boldMarker
		})
		p = mdItalic.ReplaceAllString(p, "${1}_${2}_${3}")
		p = mdStrike.ReplaceAllString(p, "~$1~")
		p = mdLink.ReplaceAllString(p, "$1 ($2)")
		p = mdBullet.ReplaceAllString(p, "• ")
		parts[i] = strings.ReplaceAll(p, boldMarker, "*")
	}
	return strings.Join(parts, "```")
}

// WhatsAppText renders the full WhatsApp message.
func WhatsAppText(m *core.Message, notes ...string) string {
	var b strings.Builder
	title := Title(m)
	if m.IsTest {
		title = "[test] " + title
	}
	if m.IsDigest {
		b.WriteString("*" + title + "*\n\n")
	} else {
		b.WriteString(Emoji(m.Level) + " *" + title + "*\n\n")
	}
	body := m.Body
	switch m.Format {
	case core.Markdown:
		body = WhatsAppMarkup(body)
	case core.HTML:
		body = BodyText(m)
	}
	if m.IsDigest {
		body = WhatsAppMarkup(body)
	}
	if !(strings.TrimSpace(m.Subject) == "" && strings.HasPrefix(strings.TrimSpace(m.Body), title)) {
		b.WriteString(strings.TrimSpace(body) + "\n")
	}
	if f := Fields(m); len(f) > 0 {
		b.WriteString("\n")
		for _, kv := range f {
			b.WriteString("• " + kv.Key + ": " + kv.Value + "\n")
		}
	}
	for _, n := range notes {
		b.WriteString("\n" + n)
	}
	b.WriteString("\n_" + Footer(m) + "_")
	return strings.TrimSpace(b.String())
}
