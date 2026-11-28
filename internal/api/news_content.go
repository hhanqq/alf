package api

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"alf/internal/mlapi"
	"alf/internal/websearch"
)

// publicationURLSQL отдаёт ссылку на источник материала; n.url служит ключом
// дедупликации и запасным адресом для записей без метаданных содержимого.
const publicationURLSQL = `coalesce(n.publisher_url,n.url)`

// fulltextPromptVersion — версия, которой тесты помечают разбор по полному тексту. Продукт версию не фиксирует:
// актуальные версии отдаёт ML (/v1/versions, insightVersions).
const fulltextPromptVersion = "insight-v3-fulltext"

// fulltextNews never accepts a URL from the caller or model. The selected news ID and
// company scope come from the authenticated run. A disconnected caller does not cancel
// the shared bounded download; the next question reuses the persisted result.
func (s *Server) fulltextNews(ctx context.Context, id int64, actor run) (mlapi.ToolNews, error) {
	n, err := s.toolNews(ctx, id, actor)
	if err != nil {
		return n, err
	}
	if actor.Mode == modeSaved || ctx.Value(requestModeKey{}) == modeSaved {
		if n.ContentReason == "" && n.ContentScope != "full" {
			n.ContentReason = "saved_mode_no_fetch"
		}
		return s.recordNewsRead(ctx, n, actor)
	}
	if n.ContentOrigin == "user" || n.ContentScope == "full" || n.ContentReason == "publisher_headline_only" {
		return s.recordNewsRead(ctx, n, actor)
	}
	const sourceFetchPolicy = `SELECT n.content_retry_after,s.headline_only FROM news n JOIN sources s ON s.id=n.source_id WHERE n.id=$1`
	var headlineOnly bool
	var retry *time.Time
	if err = s.db.QueryRow(ctx, sourceFetchPolicy, id).Scan(&retry, &headlineOnly); err != nil {
		return n, err
	}
	if headlineOnly || (retry != nil && retry.After(time.Now())) {
		return s.recordNewsRead(ctx, n, actor)
	}
	fetcher := s.cfg.ContentFetch
	if fetcher == nil {
		fetcher = s.cfg.Web.Fetch
	}
	if fetcher == nil {
		n.ContentReason = "source_fetch_not_configured"
		return s.recordNewsRead(ctx, n, actor)
	}
	ch := s.contentLoads.DoChan(strconv.FormatInt(id, 10), func() (any, error) {
		loadCtx, cancel := context.WithTimeout(s.bg, 18*time.Second)
		defer cancel()
		// Recheck after joining: a previous concurrent run may already have saved it.
		current, err := s.toolNews(loadCtx, id, actor)
		if err != nil {
			return nil, err
		}
		var next *time.Time
		var headlineOnly bool
		if err = s.db.QueryRow(loadCtx, sourceFetchPolicy, id).Scan(&next, &headlineOnly); err != nil {
			return nil, err
		}
		if headlineOnly || current.ContentScope == "full" || current.ContentReason == "publisher_headline_only" || (next != nil && next.After(time.Now())) {
			return nil, nil
		}
		page, fetchErr := fetcher.Fetch(loadCtx, current.URL)
		saveCtx, saveCancel := context.WithTimeout(context.WithoutCancel(s.bg), 5*time.Second)
		defer saveCancel()
		status, reason, scope := "available", page.ContentReason, page.ContentScope
		cooldown := time.Now().Add(30 * time.Minute)
		if fetchErr != nil {
			status, reason = "unavailable", "source_unavailable"
			if errors.Is(fetchErr, websearch.ErrRestricted) {
				status, reason = "restricted", "access_restricted"
			}
			if errors.Is(fetchErr, websearch.ErrBlocked) {
				status, reason = "restricted", "unsafe_url"
			}
			_, err = s.db.Exec(saveCtx, `UPDATE news SET content_status=$2,content_reason=$3,
    content_fetched_at=now(),content_retry_after=$4 WHERE id=$1 AND content_scope<>'full' AND NOT EXISTS (SELECT 1 FROM sources s WHERE s.id=news.source_id AND s.headline_only)`, id, status, reason, cooldown)
			return nil, err
		}
		body := strings.TrimSpace(page.Text)
		if scope != "full" || page.Truncated || page.Restricted {
			scope = "partial"
			if page.Restricted {
				status = "restricted"
			}
		}
		// A menu, CAPTCHA or short login page must not replace useful RSS evidence.
		replace := body != "" && (scope == "full" || (len([]rune(body)) > len([]rune(current.Body)) && reason != "article_not_identified" && !page.Restricted))
		truncated := page.Truncated
		if !replace {
			truncated = current.ContentTruncated
			body = current.Body
			scope = current.ContentScope
		}
		origin := current.ContentOrigin
		if replace {
			origin = "web"
		}
		var retryAfter *time.Time
		if scope != "full" {
			retryAfter = &cooldown
		}
		_, err = s.db.Exec(saveCtx, `UPDATE news SET body=$2,content_scope=$3,content_origin=$4,
   content_status=$5,content_reason=$6,content_url=$7,content_fetched_at=now(),
   content_retry_after=$8,content_truncated=$9 WHERE id=$1 AND content_scope<>'full' AND NOT EXISTS (SELECT 1 FROM sources s WHERE s.id=news.source_id AND s.headline_only)`,
			id, body, scope, origin, status, reason, page.URL, retryAfter, truncated)
		return nil, err
	})
	select {
	case <-ctx.Done():
		return n, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return n, res.Err
		}
		n, err = s.toolNews(ctx, id, actor)
		if err != nil {
			return n, err
		}
		return s.recordNewsRead(ctx, n, actor)
	}
}

// PostgreSQL's built-in md5 is a change fingerprint, not an authentication primitive.
func newsHashSQL(alias string) string {
	return "md5(concat_ws(chr(31)," + alias + ".id::text," + alias + ".title,coalesce(" + alias + ".summary,''),coalesce(" + alias + ".body,'')," + alias + ".content_scope," + alias + ".content_origin," + alias + ".content_status," + alias + ".content_reason," + alias + ".content_truncated::text))"
}
func (s *Server) insightContentSQL(alias string) string {
	if s.cfg.ContentFetch == nil && s.cfg.Web.Fetch == nil {
		return ""
	}
	// Версию промпта проверяет insightVersionSQL (версии из ML /v1/versions); здесь — только полнота текста.
	return " AND i.news_content_hash=" + newsHashSQL(alias) + " AND (" + alias + ".content_retry_after IS NULL OR " + alias + ".content_retry_after>now() OR " + alias + ".content_scope='full') "
}
func (s *Server) currentNewsHash(ctx context.Context, id int64, actor run) (string, error) {
	if _, err := s.toolNews(ctx, id, actor); err != nil {
		return "", err
	}
	var hash string
	err := s.db.QueryRow(ctx, `SELECT `+newsHashSQL("n")+` FROM news n WHERE n.id=$1`, id).Scan(&hash)
	return hash, err
}

func actorForUser(u User) run { return run{CompanyID: u.CompanyID, Role: u.Role, Mode: u.Mode} }

func contentPageStatus(p websearch.Page) string {
	if p.Restricted {
		return "restricted"
	}
	if p.Text == "" {
		return "unavailable"
	}
	return "available"
}
func contentPageRetry(p websearch.Page) *time.Time {
	if p.ContentScope == "full" && !p.Truncated && !p.Restricted {
		return nil
	}
	t := time.Now().Add(30 * time.Minute)
	return &t
}

func (s *Server) recordNewsRead(ctx context.Context, n mlapi.ToolNews, actor run) (mlapi.ToolNews, error) {
	if actor.ID == 0 {
		return n, nil
	}
	_, err := s.db.Exec(ctx, `UPDATE agent_runs SET news_content_hash=$2 WHERE id=$1 AND news_id=$3`, actor.ID, n.ContentHash, n.ID)
	return n, err
}

const insightCapacityMessage = "Материал слишком объёмный для одного разбора. Выберите более короткую публикацию."

// Only recognized capacity errors are shown; arbitrary upstream responses stay in logs.
func contextCapacityMessage(err error) string {
	if err == nil {
		return ""
	}
	// Старые версии ML отправляют только сообщение.
	message := err.Error()
	if errors.Is(err, mlapi.ErrContextExceeded) || strings.Contains(message, "контекст запроса превышает") ||
		strings.Contains(message, "превышает предел контекста") || strings.Contains(message, "контекст превышает") {
		return insightCapacityMessage
	}
	return ""
}

func newsSourceText(n mlapi.ToolNews) string {
	if body := strings.TrimSpace(n.Body); body != "" {
		return body
	}
	if summary := strings.TrimSpace(n.Summary); summary != "" {
		return summary
	}
	return n.Title
}
