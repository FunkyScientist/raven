package render

import (
	"bytes"
	"html"
	"html/template"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	gmhtml "github.com/yuin/goldmark/renderer/html"

	"github.com/FunkyScientist/raven/internal/core"
)

var (
	// hard wraps: a single newline is a line break, matching Discord and WhatsApp
	md       = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(gmhtml.WithHardWraps()))
	sanitize = bluemonday.UGCPolicy()
)

// BodyHTML converts the alert body to sanitized HTML.
func BodyHTML(m *core.Message) template.HTML {
	switch m.Format {
	case core.Markdown:
		var buf bytes.Buffer
		if err := md.Convert([]byte(m.Body), &buf); err == nil {
			return template.HTML(styleEmail(sanitize.Sanitize(buf.String())))
		}
	case core.HTML:
		return template.HTML(styleEmail(sanitize.Sanitize(m.Body)))
	}
	return template.HTML(strings.ReplaceAll(html.EscapeString(m.Body), "\n", "<br>"))
}

var tagRE = regexp.MustCompile(`<[^>]+>`)

// Email clients ignore most <style> blocks, so formatting gets inline styles.
// This runs after sanitizing, so user input can't inject styles of its own.
var (
	preCodeRE   = regexp.MustCompile(`<pre><code[^>]*>`)
	mono        = `font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:12.5px;`
	emailStyles = strings.NewReplacer(
		"<blockquote>", `<blockquote style="margin:12px 0;padding:2px 0 2px 14px;border-left:3px solid #d4d4d8;color:#52525b;">`,
		"<code>", `<code style="padding:1px 5px;border-radius:4px;background:#f4f4f5;color:#18181b;`+mono+`">`,
		"<a ", `<a style="color:#4d7c0f;" `,
		"<ul>", `<ul style="margin:8px 0;padding-left:22px;">`,
		"<ol>", `<ol style="margin:8px 0;padding-left:22px;">`,
		"<p>", `<p style="margin:0 0 10px;">`,
		"<hr>", `<hr style="border:0;border-top:1px solid #e4e4e7;margin:16px 0;">`,
	)
)

func styleEmail(h string) string {
	// fenced blocks first: their <code> gets its own style, so the inline-code rule below won't match it
	h = preCodeRE.ReplaceAllString(h, `<pre style="margin:12px 0;padding:12px 14px;border-radius:8px;background:#18181b;color:#e4e4e7;overflow-x:auto;line-height:1.5;"><code style="`+mono+`">`)
	return emailStyles.Replace(h)
}

// BodyText converts the alert body to plain text.
func BodyText(m *core.Message) string {
	if m.Format == core.HTML {
		s := strings.NewReplacer("<br>", "\n", "<br/>", "\n", "<br />", "\n", "</p>", "\n\n", "</li>", "\n").Replace(m.Body)
		return strings.TrimSpace(html.UnescapeString(tagRE.ReplaceAllString(s, "")))
	}
	return m.Body
}

type emailData struct {
	Title, Level, Color, Footer, Project string
	Body                                 template.HTML
	Fields                               []KV
	Tags                                 []string
	IsTest                               bool
	Notes                                []string
}

var emailTmpl = template.Must(template.New("email").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta name="color-scheme" content="light dark"></head>
<body style="margin:0;padding:24px 12px;background:#f4f4f5;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#18181b;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:600px;background:#ffffff;border-radius:10px;overflow:hidden;border:1px solid #e4e4e7;">
<tr><td style="height:4px;background:{{.Color}};font-size:0;line-height:0;">&nbsp;</td></tr>
<tr><td style="padding:24px 28px 8px;">
<div style="font-size:11px;font-weight:600;letter-spacing:.06em;text-transform:uppercase;color:{{.Color}};">{{if .IsTest}}Test · {{end}}{{.Level}} · {{.Project}}</div>
<h1 style="margin:8px 0 0;font-size:20px;line-height:1.35;font-weight:600;color:#09090b;">{{.Title}}</h1>
</td></tr>
<tr><td style="padding:12px 28px 4px;font-size:14px;line-height:1.6;color:#27272a;">{{.Body}}</td></tr>
{{range .Notes}}<tr><td style="padding:4px 28px;font-size:13px;color:#71717a;">{{.}}</td></tr>{{end}}
{{if .Fields}}<tr><td style="padding:16px 28px 4px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="border:1px solid #e4e4e7;border-radius:8px;border-collapse:separate;font-size:13px;">
{{range $i, $f := .Fields}}<tr><td style="padding:8px 12px;color:#71717a;width:35%;{{if $i}}border-top:1px solid #f4f4f5;{{end}}font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px;">{{$f.Key}}</td><td style="padding:8px 12px;color:#18181b;{{if $i}}border-top:1px solid #f4f4f5;{{end}}word-break:break-word;">{{$f.Value}}</td></tr>{{end}}
</table></td></tr>{{end}}
{{if .Tags}}<tr><td style="padding:12px 28px 0;">{{range .Tags}}<span style="display:inline-block;margin:0 4px 4px 0;padding:2px 8px;border-radius:6px;background:#f4f4f5;color:#52525b;font-size:12px;">{{.}}</span>{{end}}</td></tr>{{end}}
<tr><td style="padding:20px 28px 24px;"><div style="border-top:1px solid #f4f4f5;padding-top:14px;font-size:12px;color:#a1a1aa;">Sent by Raven · {{.Footer}}</div></td></tr>
</table></td></tr></table></body></html>`))

// EmailHTML renders the HTML email body. notes are extra lines (e.g. omitted attachments).
func EmailHTML(m *core.Message, notes ...string) string {
	var buf bytes.Buffer
	_ = emailTmpl.Execute(&buf, emailData{
		Title: Title(m), Level: LevelLabel(m.Level), Color: HexColor(m.Level), Footer: Footer(m), Project: m.Project,
		Body: BodyHTML(m), Fields: Fields(m), Tags: m.Tags, IsTest: m.IsTest, Notes: notes,
	})
	return buf.String()
}

// EmailText renders the plain-text alternative.
func EmailText(m *core.Message, notes ...string) string {
	var b strings.Builder
	b.WriteString("[" + LevelLabel(m.Level) + "] " + Title(m) + "\n\n")
	b.WriteString(BodyText(m) + "\n")
	for _, n := range notes {
		b.WriteString("\n" + n)
	}
	if f := Fields(m); len(f) > 0 {
		b.WriteString("\n")
		for _, kv := range f {
			b.WriteString("• " + kv.Key + ": " + kv.Value + "\n")
		}
	}
	if len(m.Tags) > 0 {
		b.WriteString("\nTags: " + strings.Join(m.Tags, ", ") + "\n")
	}
	b.WriteString("\n— " + Footer(m) + "\n")
	return b.String()
}
