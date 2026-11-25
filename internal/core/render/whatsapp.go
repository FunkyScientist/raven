package render

import (
	"fmt"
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
	fenceLang  = regexp.MustCompile(`^[\w+-]+\n`)
	inlineCode = regexp.MustCompile("`[^`\n]+`")
	boldMarker = "\x00B\x00"
)

func codeMarker(n int) string { return fmt.Sprintf("\x00C%d\x00", n) }

// WhatsAppMarkup converts common Markdown to WhatsApp formatting.
// WhatsApp natively supports *bold*, _italic_, ~strike~, `code`, ```blocks```,
// "> " quotes and "- " / "1. " lists.
func WhatsAppMarkup(s string) string {
	parts := strings.Split(s, "```")
	for i := 1; i < len(parts); i += 2 {
		parts[i] = fenceLang.ReplaceAllString(parts[i], "\n") // WhatsApp would print the language name
	}
	for i := 0; i < len(parts); i += 2 {
		var codes []string
		p := inlineCode.ReplaceAllStringFunc(parts[i], func(c string) string {
			codes = append(codes, c)
			return codeMarker(len(codes) - 1)
		})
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
		p = strings.ReplaceAll(p, boldMarker, "*")
		for n, c := range codes {
			p = strings.Replace(p, codeMarker(n), c, 1)
		}
		parts[i] = p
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
	switch {
	case m.Format == core.Markdown || m.IsDigest:
		body = WhatsAppMarkup(body)
	case m.Format == core.HTML:
		body = WhatsAppMarkup(HTMLToMarkdown(body))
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
