package render

import (
	"html"
	"regexp"
	"strings"
)

var (
	htmlPre   = regexp.MustCompile(`(?is)<pre[^>]*>\s*(?:<code[^>]*>)?(.*?)(?:</code>)?\s*</pre>`)
	htmlQuote = regexp.MustCompile(`(?is)<blockquote[^>]*>(.*?)</blockquote>`)
	htmlLink  = regexp.MustCompile(`(?is)<a\s[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	htmlPairs = []struct {
		re  *regexp.Regexp
		rep string
	}{
		{regexp.MustCompile(`(?is)<(?:b|strong)>(.*?)</(?:b|strong)>`), "**$1**"},
		{regexp.MustCompile(`(?is)<(?:i|em)>(.*?)</(?:i|em)>`), "*$1*"},
		{regexp.MustCompile(`(?is)<(?:s|del|strike)>(.*?)</(?:s|del|strike)>`), "~~$1~~"},
		{regexp.MustCompile(`(?is)<code[^>]*>(.*?)</code>`), "`$1`"},
		{regexp.MustCompile(`(?is)<h[1-6][^>]*>(.*?)</h[1-6]>`), "\n**$1**\n"},
		{regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`), "- $1\n"},
		{regexp.MustCompile(`(?i)<br\s*/?>`), "\n"},
		{regexp.MustCompile(`(?i)</p>`), "\n\n"},
	}
	blankLines = regexp.MustCompile(`\n{3,}`)
)

// HTMLToMarkdown turns simple alert HTML into Markdown for chat platforms.
func HTMLToMarkdown(s string) string {
	s = htmlPre.ReplaceAllString(s, "\n```\n$1\n```\n")
	s = htmlQuote.ReplaceAllStringFunc(s, func(m string) string {
		inner := strings.TrimSpace(tagRE.ReplaceAllString(htmlQuote.FindStringSubmatch(m)[1], ""))
		lines := strings.Split(inner, "\n")
		for i, l := range lines {
			lines[i] = "> " + strings.TrimSpace(l)
		}
		return "\n" + strings.Join(lines, "\n") + "\n"
	})
	s = htmlLink.ReplaceAllString(s, "[$2]($1)")
	for _, p := range htmlPairs {
		s = p.re.ReplaceAllString(s, p.rep)
	}
	s = html.UnescapeString(tagRE.ReplaceAllString(s, ""))
	return strings.TrimSpace(blankLines.ReplaceAllString(s, "\n\n"))
}
