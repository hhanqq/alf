package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // The production image has no system zoneinfo.

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// HTMLCard describes fields within one publisher's listing item. Dates are taken
// only from the designated date element, never from the page header or article title.
type HTMLCard struct {
	Item   string `json:"item"`
	Link   string `json:"link"`
	Title  string `json:"title,omitempty"`
	Date   string `json:"date"`
	Layout string `json:"date_layout"`
	Zone   string `json:"timezone"`
}

type cardSelectors struct {
	item, link, title, date cascadia.Selector
	zone                    *time.Location
}

func (card HTMLCard) compile() (cardSelectors, error) {
	var c cardSelectors
	if card.Layout == "" || card.Zone == "" {
		return c, errors.New("missing publication date layout or timezone")
	}
	zone, err := time.LoadLocation(card.Zone)
	if err != nil {
		return c, err
	}
	c.zone = zone
	if c.item, err = cascadia.Compile(card.Item); err != nil {
		return c, fmt.Errorf("item selector: %w", err)
	}
	if c.link, err = cascadia.Compile(card.Link); err != nil {
		return c, fmt.Errorf("link selector: %w", err)
	}
	if c.date, err = cascadia.Compile(card.Date); err != nil {
		return c, fmt.Errorf("date selector: %w", err)
	}
	if card.Title != "" {
		c.title, err = cascadia.Compile(card.Title)
	}
	return c, err
}

type publisherEntry struct {
	title, link, summary string
	date                 time.Time
}

func (c *Collector) collectPublisher(ctx context.Context, s source) (int, error) {
	entries, readErr := c.publisherEntries(ctx, s)

	added := 0
	now := time.Now()
	if c.now != nil {
		now = c.now()
	}
	for _, entry := range entries {
		if entry.date.Before(now.Add(-c.maxAge)) || entry.date.After(now) {
			continue
		}
		meta := rssContent{origin: s.kind, scope: "unknown", status: "not_requested", reason: "publisher_headline"}
		if s.headlineOnly {
			meta.reason = "publisher_headline_only"
		}
		if entry.summary != "" && !s.headlineOnly {
			meta.scope = "snippet"
			meta.status = "available"
			meta.reason = "publisher_description"
			meta.body = entry.summary
		}
		ok, err := c.insert(ctx, s.id, "", entry.link, entry.title, meta.body, "", entry.date, meta)
		if err != nil {
			return added, err
		}
		if ok {
			added++
		}
	}
	return added, readErr
}

func (c *Collector) publisherEntries(ctx context.Context, s source) ([]publisherEntry, error) {
	accept := "text/html"
	if s.kind == "govuk" {
		accept = "application/json"
	}
	raw, base, typ, err := c.publisherResource(ctx, s.url, accept)
	if err != nil {
		return nil, err
	}
	if s.kind == "govuk" {
		return c.govUKPublications(ctx, base, raw)
	}
	if s.card == nil {
		return nil, errors.New("missing HTML card settings")
	}
	reader, err := charset.NewReader(bytes.NewReader(raw), typ)
	if err != nil {
		return nil, err
	}
	return s.card.entries(base, reader)
}

func (c *Collector) publisherResource(ctx context.Context, rawURL, accept string) ([]byte, *url.URL, string, error) {
	resp, err := c.public.Open(ctx, rawURL, accept)
	if err != nil {
		return nil, nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, "", fmt.Errorf("publisher HTTP %d", resp.StatusCode)
	}
	configured, err := url.Parse(rawURL)
	if err != nil {
		return nil, nil, "", err
	}
	if !strings.EqualFold(strings.TrimPrefix(configured.Host, "www."), strings.TrimPrefix(resp.Request.URL.Host, "www.")) {
		return nil, nil, "", errors.New("publisher redirected to another host")
	}
	typ := resp.Header.Get("Content-Type")
	media, _, err := mime.ParseMediaType(typ)
	if err != nil || (media != accept && !(accept == "text/html" && media == "application/xhtml+xml")) {
		return nil, nil, "", fmt.Errorf("unexpected publisher content type %q", typ)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, probeBodyLimit+1))
	if err != nil {
		return nil, nil, "", err
	}
	if len(raw) > probeBodyLimit {
		return nil, nil, "", errors.New("publisher response exceeds 16 MiB")
	}
	return raw, resp.Request.URL, typ, nil
}

func attribute(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func cardField(n *html.Node, sel cascadia.Selector) *html.Node {
	if sel.Match(n) {
		return n
	}
	return cascadia.Query(n, sel)
}

func publisherLink(base *url.URL, href string) (*url.URL, bool) {
	u, err := base.Parse(href)
	if err != nil || href == "" || u.Host != base.Host || u.User != nil || u.Scheme != base.Scheme || (u.Path == base.Path && u.RawQuery == base.RawQuery) {
		return nil, false
	}
	u.Fragment = ""
	return u, true
}

var russianMonths = strings.NewReplacer("января", "January", "февраля", "February", "марта", "March", "апреля", "April", "мая", "May", "июня", "June", "июля", "July", "августа", "August", "сентября", "September", "октября", "October", "ноября", "November", "декабря", "December")

func (card HTMLCard) publicationDate(n *html.Node, zone *time.Location) (time.Time, error) {
	if machine := attribute(n, "datetime"); machine != "" {
		if value, err := time.ParseInLocation(card.Layout, machine, zone); err == nil {
			return value, nil
		}
	}
	// Some date labels include separate category links after the date.
	var direct []string
	for child := range n.ChildNodes() {
		if child.Type == html.TextNode {
			direct = append(direct, child.Data)
		}
	}
	text := strings.TrimSpace(strings.Join(direct, " "))
	if text == "" {
		text, _, _ = visibleNodeText(n)
	}
	if strings.Contains(card.Layout, "January") {
		text = russianMonths.Replace(strings.ToLower(text))
	}
	return time.ParseInLocation(card.Layout, text, zone)
}

func (card HTMLCard) entries(base *url.URL, r io.Reader) ([]publisherEntry, error) {
	selectors, err := card.compile()
	if err != nil {
		return nil, err
	}
	root, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	var out []publisherEntry
	seen := map[string]bool{}
	for _, item := range cascadia.QueryAll(root, selectors.item) {
		link := cardField(item, selectors.link)
		dateNode := cardField(item, selectors.date)
		if link == nil || dateNode == nil {
			continue
		}
		titleNode := link
		if selectors.title != nil {
			titleNode = cardField(item, selectors.title)
			if titleNode == nil {
				continue
			}
		}
		u, ok := publisherLink(base, attribute(link, "href"))
		if !ok {
			continue
		}
		published, err := card.publicationDate(dateNode, selectors.zone)
		if err != nil {
			continue
		}
		title, _, _ := visibleNodeText(titleNode)
		if title == "" || seen[u.String()] {
			continue
		}
		seen[u.String()] = true
		out = append(out, publisherEntry{title: title, link: u.String(), date: published})
	}
	if len(out) == 0 {
		return nil, errors.New("no dated article cards matched publisher markup")
	}
	return out, nil
}

type govUKSearchPage struct {
	Results []struct {
		Title, Description, Link string
		Updated                  time.Time `json:"public_timestamp"`
	}
	Total int
}

// Search orders by the last public update. Read first_published_at from the
// Content API; editing an old licence must not create a new publication.
func (c *Collector) govUKPublications(ctx context.Context, base *url.URL, raw []byte) ([]publisherEntry, error) {
	now := time.Now()
	if c.now != nil {
		now = c.now()
	}
	cutoff := now.Add(-c.maxAge)
	var out []publisherEntry
	var problems []error
	for start := 0; ; {
		var page govUKSearchPage
		if err := json.Unmarshal(raw, &page); err != nil {
			return out, errors.Join(append(problems, err)...)
		}
		if page.Results == nil {
			return out, errors.Join(append(problems, errors.New("GOV.UK response missing results"))...)
		}
		for _, doc := range page.Results {
			if doc.Updated.IsZero() {
				continue
			}
			if doc.Updated.Before(cutoff) {
				return out, errors.Join(problems...)
			}
			u, ok := publisherLink(base, doc.Link)
			if !ok || !strings.HasPrefix(u.Path, "/government/") || doc.Title == "" || doc.Updated.After(now) {
				continue
			}
			first, err := c.govUKPublicationDate(ctx, u)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s: %w", u.Path, err))
				continue
			}
			out = append(out, publisherEntry{title: doc.Title, link: u.String(), summary: doc.Description, date: first})
		}
		start += len(page.Results)
		if len(page.Results) == 0 || start >= page.Total {
			return out, errors.Join(problems...)
		}
		next := *base
		params := next.Query()
		params.Set("start", strconv.Itoa(start))
		next.RawQuery = params.Encode()
		var err error
		raw, _, _, err = c.publisherResource(ctx, next.String(), "application/json")
		if err != nil {
			return out, errors.Join(append(problems, err)...)
		}
	}
}

func (c *Collector) govUKPublicationDate(ctx context.Context, publication *url.URL) (time.Time, error) {
	endpoint := *publication
	endpoint.Path = "/api/content" + publication.Path
	endpoint.RawPath = ""
	endpoint.RawQuery = ""
	endpoint.Fragment = ""
	raw, _, _, err := c.publisherResource(ctx, endpoint.String(), "application/json")
	if err != nil {
		return time.Time{}, err
	}
	var item struct {
		First time.Time `json:"first_published_at"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		return time.Time{}, err
	}
	if item.First.IsZero() {
		return time.Time{}, errors.New("missing first_published_at")
	}
	return item.First, nil
}
