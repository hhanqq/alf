package websearch

import (
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Document — читаемое содержимое HTML-страницы.
type Document struct {
	Title       string
	Text        string
	PublishedAt time.Time
	Restricted  bool // страница сама помечает материал платным (isAccessibleForFree: false)
}

// skipped — разметка, не относящаяся к тексту публикации: скрипты, меню, формы, колонтитулы.
var skipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Nav: true, atom.Header: true, atom.Footer: true,
	atom.Aside: true, atom.Form: true, atom.Svg: true, atom.Iframe: true, atom.Template: true, atom.Button: true,
	atom.Select: true, atom.Menu: true, atom.Object: true, atom.Canvas: true, atom.Dialog: true,
}

// blocks — элементы, после которых начинается новый абзац.
var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Br: true, atom.Li: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true,
	atom.H5: true, atom.H6: true, atom.Tr: true, atom.Section: true, atom.Article: true, atom.Blockquote: true, atom.Pre: true,
	atom.Table: true, atom.Ul: true, atom.Ol: true, atom.Dd: true, atom.Dt: true, atom.Figcaption: true, atom.Main: true,
}

// dateMeta — метатеги с датой публикации (property, name или itemprop).
var dateMeta = map[string]bool{
	"article:published_time": true, "og:published_time": true, "datepublished": true, "pubdate": true, "publishdate": true,
	"publish-date": true, "publication_date": true, "date": true, "dc.date": true, "dc.date.issued": true,
	"dcterms.created": true, "sailthru.date": true, "parsely-pub-date": true, "mediator_published_time": true,
}

var (
	ldDateRe = regexp.MustCompile(`"datePublished"\s*:\s*"([^"]+)"`)
	ldPaidRe = regexp.MustCompile(`"isAccessibleForFree"\s*:\s*"?(?i:false)`)
)

// Extract извлекает заголовок, дату и текст публикации. Если на странице есть <article> или <main>
// с достаточным текстом, берётся он, иначе весь <body> без меню и скриптов.
func Extract(r io.Reader) (Document, error) {
	var (
		doc               Document
		all, content      text
		title, ogTitle    string
		h1                strings.Builder
		skip              []atom.Atom
		inTitle, inLD     bool
		contentDepth, inH int
	)
	z := html.NewTokenizer(r)
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if err := z.Err(); !errors.Is(err, io.EOF) {
				return doc, err
			}
			doc.Title = strings.TrimSpace(collapse(firstNonBlank(ogTitle, title, h1.String())))
			doc.Text = all.String()
			if body := content.String(); utf8.RuneCountInString(body) >= minFullText {
				doc.Text = body
			}
			return doc, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			attrs := map[string]string{}
			for _, a := range tok.Attr {
				attrs[strings.ToLower(a.Key)] = a.Val
			}
			switch tok.DataAtom {
			case atom.Title:
				inTitle = tt == html.StartTagToken
			case atom.Meta:
				key := strings.ToLower(firstNonBlank(attrs["property"], attrs["name"], attrs["itemprop"]))
				if key == "og:title" {
					ogTitle = attrs["content"]
				}
				if dateMeta[key] && doc.PublishedAt.IsZero() {
					doc.PublishedAt = parseDate(strings.TrimSpace(attrs["content"]))
				}
			case atom.Time:
				if strings.EqualFold(attrs["itemprop"], "datePublished") && doc.PublishedAt.IsZero() {
					doc.PublishedAt = parseDate(strings.TrimSpace(attrs["datetime"]))
				}
			case atom.Script:
				inLD = tt == html.StartTagToken && strings.Contains(strings.ToLower(attrs["type"]), "ld+json")
			case atom.Article, atom.Main:
				if tt == html.StartTagToken && len(skip) == 0 {
					contentDepth++
				}
			case atom.H1:
				inH++
			}
			if skipped[tok.DataAtom] && tt == html.StartTagToken {
				skip = append(skip, tok.DataAtom)
			}
			if blocks[tok.DataAtom] {
				all.Break()
				content.Break()
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			a := atom.Lookup(name)
			switch a {
			case atom.Title:
				inTitle = false
			case atom.Script:
				inLD = false
			case atom.Article, atom.Main:
				if len(skip) == 0 && contentDepth > 0 {
					contentDepth--
				}
			case atom.H1:
				inH = max(inH-1, 0)
			}
			if len(skip) > 0 && skip[len(skip)-1] == a {
				skip = skip[:len(skip)-1]
			}
			if blocks[a] {
				all.Break()
				content.Break()
			}
		case html.TextToken:
			s := string(z.Text())
			switch {
			case inTitle:
				title += s
			case inLD:
				if m := ldDateRe.FindStringSubmatch(s); m != nil && doc.PublishedAt.IsZero() {
					doc.PublishedAt = parseDate(m[1])
				}
				doc.Restricted = doc.Restricted || ldPaidRe.MatchString(s)
			case len(skip) == 0:
				if inH > 0 && h1.Len() < 500 {
					h1.WriteString(s)
				}
				all.Write(s)
				if contentDepth > 0 {
					content.Write(s)
				}
			}
		}
	}
}

// text собирает абзацы: пробелы внутри абзаца схлопываются, пустые абзацы пропускаются.
type text struct {
	paras []string
	cur   strings.Builder
	n     int
}

func (t *text) Write(s string) {
	if t.n > maxText*4 {
		return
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

func (t *text) String() string {
	t.Break()
	return strings.Join(t.paras, "\n")
}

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
