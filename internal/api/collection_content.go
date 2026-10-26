package api

import (
	"context"
	"sync"

	"alf/internal/mlapi"
)

// Downloads belong to a reply, outside the creation transaction. Old collection and
// historical turn snapshots are immutable; only this turn gets the refreshed evidence.
func (s *Server) hydrateCollection(ctx context.Context, u User, snap *collectionSnapshot) error {
	if s.cfg.ContentFetch == nil && s.cfg.Web.Fetch == nil {
		return nil
	}
	type result struct {
		ref string
		n   mlapi.ToolNews
		err error
	}
	results := make(chan result, len(snap.Sources))
	slots := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for ref, src := range snap.Sources {
		if src.Kind != "news" || src.NewsID == 0 || (src.ContentScope == "full" && !src.ContentTruncated && src.ContentStatus == "available") {
			continue
		}
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				results <- result{ref: ref, err: ctx.Err()}
				return
			}
			defer func() { <-slots }()
			n, err := s.fulltextNews(ctx, src.NewsID, run{CompanyID: u.CompanyID, Role: u.Role})
			results <- result{ref, n, err}
		})
	}
	wg.Wait()
	close(results)
	for r := range results {
		if r.err != nil {
			return r.err
		}
		src := snap.Sources[r.ref]
		src.NewsContent = r.n.NewsContent
		if r.n.ContentScope == "full" || (r.n.ContentOrigin == "web" && r.n.ContentStatus == "available") {
			src.Text = newsSourceText(r.n)
		}
		src.Title, src.URL = r.n.Title, r.n.URL
		snap.Sources[r.ref] = src
	}
	return nil
}
