package collector

import (
	"strings"
	"unicode/utf8"

	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// RSS export is the publisher's actual supplied text. Its presence or length
// alone never establishes completeness; no article HTML is fetched by collector.
type rssContent struct {
	body, scope, status, reason, origin string
	truncated                           bool
}

func exportedContent(item *gofeed.Item) rssContent {
	raw := itemBody(item)
	explicit := false
	if ext, ok := item.Extensions["rbc_news"]; ok {
		explicit = len(ext["full-text"]) > 0 && strings.TrimSpace(ext["full-text"][0].Value) != ""
	}
	hasContent := strings.TrimSpace(raw) != ""
	if !hasContent {
		raw = item.Description
	}
	body, paragraphs, article := rssVisibleText(raw)
	out := rssContent{body: body, scope: "snippet", status: "available", reason: "rss_description_only"}
	if body == "" {
		out.scope, out.status, out.reason = "unknown", "unavailable", "rss_no_text"
		return out
	}
	if hasContent {
		out.scope, out.reason = "partial", "rss_export_completeness_unverified"
		if explicit {
			out.scope, out.reason = "full", "rss_rbc_full_text"
		} else if (paragraphs >= 2 || article) && utf8.RuneCountInString(body) >= 500 {
			out.scope, out.reason = "full", "rss_content_article_structure"
		}
	}
	lower := strings.ToLower(strings.TrimSpace(body))
	for _, marker := range []string{"читать далее", "read more", "continue reading", "полный текст доступен", "продолжение доступно"} {
		if strings.Contains(lower, marker) {
			out.scope, out.reason = "partial", "rss_excerpt_marker"
		}
	}
	if strings.HasSuffix(lower, "…") || strings.HasSuffix(lower, "...") {
		out.scope, out.reason = "partial", "rss_excerpt_marker"
	}
	for _, marker := range []string{"подпишитесь, чтобы", "войдите, чтобы", "купите подписку", "subscribe to continue", "sign in to continue"} {
		if strings.Contains(lower, marker) {
			out.scope, out.status, out.reason = "partial", "restricted", "rss_access_restricted"
		}
	}
	if out.scope == "partial" && utf8.RuneCountInString(body) < 500 {
		out.scope = "snippet"
	}
	if utf8.RuneCountInString(body) > bodyLimit {
		out.body = string([]rune(body)[:bodyLimit])
		out.truncated = true
		out.scope, out.reason = "partial", "rss_text_limit"
	}
	return out
}

// Use an HTML parser rather than stripping tags: script/hidden content is not news text.
func rssVisibleText(raw string) (string, int, bool) {
	root, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return "", 0, false
	}
	return visibleNodeText(root)
}

func visibleNodeText(root *html.Node) (string, int, bool) {
	var b strings.Builder
	paragraphs := 0
	article := false
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Nav, atom.Form, atom.Iframe, atom.Svg, atom.Head, atom.Header, atom.Footer, atom.Aside:
				return
			}
			for _, a := range n.Attr {
				if a.Key == "hidden" || (a.Key == "aria-hidden" && a.Val == "true") || (a.Key == "style" && strings.Contains(strings.ReplaceAll(strings.ToLower(a.Val), " ", ""), "display:none")) {
					return
				}
			}
			if n.DataAtom == atom.P {
				paragraphs++
			}
			if n.DataAtom == atom.Article {
				article = true
			}
		}
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return strings.Join(strings.Fields(b.String()), " "), paragraphs, article
}
