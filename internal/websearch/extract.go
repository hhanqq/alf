package websearch

import (
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Document contains visible publisher text, never scripts or hidden instructions.
// Article is positive structural evidence, not a conclusion drawn from text length.
type Document struct {
	Title         string
	Text          string
	PublishedAt   time.Time
	Restricted    bool
	Article       bool
	Truncated     bool
	ContentReason string
}

var skipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Nav: true, atom.Header: true, atom.Footer: true,
	atom.Aside: true, atom.Form: true, atom.Svg: true, atom.Iframe: true, atom.Template: true, atom.Button: true,
	atom.Select: true, atom.Menu: true, atom.Object: true, atom.Canvas: true, atom.Dialog: true,
}
var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Br: true, atom.Li: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true,
	atom.H5: true, atom.H6: true, atom.Tr: true, atom.Section: true, atom.Article: true, atom.Blockquote: true, atom.Pre: true,
	atom.Table: true, atom.Ul: true, atom.Ol: true, atom.Dd: true, atom.Dt: true, atom.Figcaption: true, atom.Main: true,
}
var dateMeta = map[string]bool{
	"article:published_time": true, "og:published_time": true, "datepublished": true, "pubdate": true, "publishdate": true,
	"publish-date": true, "publication_date": true, "date": true, "dc.date": true, "dc.date.issued": true,
	"dcterms.created": true, "sailthru.date": true, "parsely-pub-date": true, "mediator_published_time": true,
}
var (
	ldDateRe = regexp.MustCompile(`"datePublished"\s*:\s*"([^"]+)"`)
	ldPaidRe = regexp.MustCompile(`(?i)"isAccessibleForFree"\s*:\s*"?false`)
)
var articleClasses = map[string]bool{
	"article__text": true, "article-text": true, "article_body": true, "article-body": true, "article__body": true,
	"entry-content": true, "post-content": true, "post__text": true, "news-content": true, "news__text": true,
	"story-body": true, "story__text": true, "article-content": true, "article__content": true,
}

// Extract prefers articleBody and known CMS article containers over a broad main.
// A body fallback remains useful as a snippet, but cannot prove a complete article.
func Extract(r io.Reader) (Document, error) {
	root, err := html.Parse(r)
	if err != nil {
		return Document{}, err
	}
	var doc Document
	var title, ogTitle, h1 string
	type candidate struct {
		node     *html.Node
		priority int
	}
	var candidates []candidate
	var scan func(*html.Node, bool)
	scan = func(n *html.Node, hidden bool) {
		hidden = hidden || hiddenNode(n)
		if n.Type == html.ElementNode {
			attrs := attributes(n)
			if n.DataAtom == atom.Meta {
				key := strings.ToLower(firstNonBlank(attrs["property"], attrs["name"], attrs["itemprop"]))
				if key == "og:title" {
					ogTitle = attrs["content"]
				}
				if dateMeta[key] && doc.PublishedAt.IsZero() {
					doc.PublishedAt = parseDate(strings.TrimSpace(attrs["content"]))
				}
			}
			if n.DataAtom == atom.Script && strings.Contains(strings.ToLower(attrs["type"]), "ld+json") {
				// Only negative availability/date metadata is read. Script text is never evidence or article text.
				s := nodeText(n)
				if m := ldDateRe.FindStringSubmatch(s); m != nil && doc.PublishedAt.IsZero() {
					doc.PublishedAt = parseDate(m[1])
				}
				doc.Restricted = doc.Restricted || ldPaidRe.MatchString(s)
			}
			marker := strings.ToLower(attrs["id"] + " " + attrs["class"])
			for _, s := range []string{"paywall", "regwall", "captcha", "cf-challenge", "challenge-form", "login-wall", "subscription-required"} {
				if strings.Contains(marker, s) {
					doc.Restricted = true
				}
			}
			if !hidden {
				if n.DataAtom == atom.Title {
					title = nodeText(n)
				}
				if n.DataAtom == atom.H1 && h1 == "" {
					h1 = visibleText(n).value
				}
				if n.DataAtom == atom.Time && strings.EqualFold(attrs["itemprop"], "datePublished") && doc.PublishedAt.IsZero() {
					doc.PublishedAt = parseDate(attrs["datetime"])
				}
				priority := 0
				if n.DataAtom == atom.Main {
					priority = 1
				}
				if n.DataAtom == atom.Article {
					priority = 2
				}
				for _, s := range strings.Fields(strings.ToLower(attrs["class"] + " " + attrs["id"])) {
					if articleClasses[s] {
						priority = 3
					}
				}
				if strings.EqualFold(attrs["itemprop"], "articleBody") {
					priority = 4
				}
				if priority > 0 && len(candidates) < 64 {
					candidates = append(candidates, candidate{n, priority})
				}
			}
		}
		if skipped[n.DataAtom] {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			scan(c, hidden)
		}
	}
	scan(root, false)
	doc.Title = strings.TrimSpace(collapse(firstNonBlank(ogTitle, title, h1)))
	all := visibleText(root)
	doc.Text, doc.Truncated = all.value, all.truncated
	bestPriority, bestLength := 0, 0
	for _, candidate := range candidates {
		content := visibleText(candidate.node)
		n := utf8.RuneCountInString(content.value)
		// Structural evidence plus prose and low link density rejects category menus in <main>.
		prose := content.paragraphs > 0 || strings.Count(content.value, ".")+strings.Count(content.value, "。") >= 3
		if candidate.priority == 1 && (content.paragraphs < 2 || content.headings == 0) {
			continue
		}
		if n < minFullText || !prose || content.linkRunes*2 > n {
			continue
		}
		if candidate.priority > bestPriority || (candidate.priority == bestPriority && n > bestLength) {
			bestPriority, bestLength = candidate.priority, n
			doc.Text, doc.Truncated, doc.Article = content.value, content.truncated, true
		}
	}
	gateText := strings.ToLower(doc.Title + " " + all.value)
	for _, s := range []string{"verify you are human", "checking your browser", "just a moment", "access denied", "подтвердите, что вы человек", "доступ к материалу ограничен", "subscribe to continue", "sign in to continue", "войдите, чтобы прочитать", "подпишитесь, чтобы прочитать", "купите подписку"} {
		if strings.Contains(gateText, s) {
			doc.Restricted = true
		}
	}
	doc.ContentReason = "article_not_identified"
	if doc.Article {
		doc.ContentReason = "article_container"
	}
	if excerptMarker(doc.Text) {
		doc.Article = false
		doc.ContentReason = "excerpt_marker"
	}
	if doc.Restricted {
		doc.ContentReason = "access_restricted"
	}
	if doc.Truncated {
		doc.ContentReason = "text_limit"
	}
	return doc, nil
}

func attributes(n *html.Node) map[string]string {
	m := map[string]string{}
	for _, a := range n.Attr {
		m[strings.ToLower(a.Key)] = a.Val
	}
	return m
}
func hiddenNode(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	a := attributes(n)
	if _, ok := a["hidden"]; ok {
		return true
	}
	if strings.EqualFold(a["aria-hidden"], "true") {
		return true
	}
	style := strings.ReplaceAll(strings.ToLower(a["style"]), " ", "")
	return strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden")
}
func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

type visible struct {
	value                           string
	truncated                       bool
	paragraphs, linkRunes, headings int
}

func visibleText(root *html.Node) visible {
	var out visible
	var b text
	var walk func(*html.Node, bool)
	walk = func(n *html.Node, inLink bool) {
		if hiddenNode(n) || skipped[n.DataAtom] || n.DataAtom == atom.Head || n.DataAtom == atom.Title {
			return
		}
		if n.Type == html.TextNode {
			b.Write(n.Data)
			if inLink {
				out.linkRunes += utf8.RuneCountInString(n.Data)
			}
			return
		}
		if n.DataAtom == atom.P {
			out.paragraphs++
		}
		if n.DataAtom == atom.H1 || n.DataAtom == atom.H2 {
			out.headings++
		}
		if blocks[n.DataAtom] {
			b.Break()
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inLink || n.DataAtom == atom.A)
		}
		if blocks[n.DataAtom] {
			b.Break()
		}
	}
	walk(root, false)
	out.value = b.String()
	out.truncated = b.truncated
	if utf8.RuneCountInString(out.value) > maxText {
		out.value = string([]rune(out.value)[:maxText])
		out.truncated = true
	}
	return out
}
func excerptMarker(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	for _, v := range []string{"читать далее", "read more", "продолжение доступно", "полный текст доступен", "continue reading"} {
		if strings.Contains(s, v) {
			return true
		}
	}
	return strings.HasSuffix(s, "…") || strings.HasSuffix(s, "...")
}

// text bounds memory in addition to the caller's response size limit.
type text struct {
	paras     []string
	cur       strings.Builder
	n         int
	truncated bool
}

func (t *text) Write(s string) {
	left := maxText*4 - t.n
	if left <= 0 {
		t.truncated = true
		return
	}
	if len(s) > left {
		s = s[:left]
		for !utf8.ValidString(s) && len(s) > 0 {
			s = s[:len(s)-1]
		}
		t.truncated = true
	}
	t.cur.WriteString(s)
	t.n += len(s)
}
func (t *text) Break() {
	if p := collapse(t.cur.String()); p != "" {
		t.paras = append(t.paras, p)
	}
	t.cur.Reset()
}
func (t *text) String() string { t.Break(); return strings.Join(t.paras, "\n") }
func collapse(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, " ", " ")), " ")
}
func firstNonBlank(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
