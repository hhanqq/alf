package api

import (
	"context"
	"strings"
	"unicode"

	"alf/internal/news"

	"alf/internal/mlapi"
)

// usefulRSSDescription preserves the native description, removing only a repeated headline.
// HTML/spacing are normalized without a length limit; the UI controls disclosure of long RSS text.
func usefulRSSDescription(title, summary string) string {
	title = strings.Join(strings.Fields(news.StripHTML(title, 0)), " ")
	text := strings.Join(strings.Fields(news.StripHTML(summary, 0)), " ")
	headline, description := []rune(title), []rune(text)
	if len(headline) > 0 && len(description) >= len(headline) && strings.EqualFold(string(description[:len(headline)]), title) {
		boundary := len(description) == len(headline)
		if !boundary {
			next := description[len(headline)]
			boundary = unicode.IsSpace(next) || unicode.IsPunct(next)
		}
		if boundary {
			text = strings.TrimLeft(string(description[len(headline):]), " :;,.!?—–-")
		}
	}
	normalized := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	if normalized(text) == "" || normalized(text) == normalized(title) {
		return ""
	}
	return text
}

func hasCardPreviewSourceText(n mlapi.ToolNews) bool {
	return usefulRSSDescription(n.Title, n.Summary) != "" || usefulRSSDescription(n.Title, n.Body) != ""
}

// hydrateCardPreviewSource is called only for the selected lead card, after feed
// authorization and before its cache key/snapshot is captured. Source retrieval
// reuses the fulltext cache, singleflight, cooldown and URL restrictions; it does
// not start an insight or provide company context to the factual recap model.
func (s *Server) hydrateCardPreviewSource(ctx context.Context, u User, n mlapi.ToolNews) (mlapi.ToolNews, error) {
	if hasCardPreviewSourceText(n) || n.ContentOrigin == "user" || n.ContentReason == "user_unverified" {
		n.Enrichment = nil
		return n, nil
	}
	n, err := s.fulltextNews(ctx, n.ID, actorForUser(u))
	n.Enrichment = nil
	return n, err
}
