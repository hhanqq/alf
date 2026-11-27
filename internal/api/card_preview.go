package api

import (
	"alf/internal/production"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"alf/internal/mlapi"
	"github.com/jackc/pgx/v5"
)

const previewTokenPurpose = "preview-tool"

type cardPreviewView struct {
	Status  string `json:"status"`
	Summary string `json:"summary,omitempty"`
	NewsID  int64  `json:"news_id"`
	Version string `json:"version,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Origin  string `json:"origin,omitempty"`
}

// cardPreviewNews applies feed scope before reading public source text. A guessed story ID
// must not grant access, including private manual events inserted into another feed.
func (s *Server) cardPreviewNews(ctx context.Context, u User, storyID int64) (mlapi.ToolNews, error) {
	var newsID int64
	err := s.db.QueryRow(ctx, `SELECT f.news_id FROM feed_items f JOIN news n ON n.id=f.news_id
 WHERE f.company_id=$1 AND f.user_role=$2 AND f.story_id=$3 `+savedNewsSQL("n", u)+savedCreatedSQL("f", u), u.CompanyID, u.Role, storyID).Scan(&newsID)
	if err != nil {
		return mlapi.ToolNews{}, err
	}
	n, err := s.toolNews(ctx, newsID, actorForUser(u))
	n.Enrichment = nil // A fact recap has no company/profile/relevance context.
	return n, err
}

// Native RSS is immediate and takes precedence over every generated cache version.
func immediateCardPreview(n mlapi.ToolNews) (cardPreviewView, bool) {
	v := cardPreviewView{Status: "missing", NewsID: n.ID, Version: mlapi.CardPreviewPromptVersion, Origin: "ai"}
	if n.ContentOrigin == "user" || n.ContentReason == "user_unverified" {
		v.Status = "insufficient"
		v.Reason = "insufficient_evidence"
		return v, true
	}
	if description := usefulRSSDescription(n.Title, n.Summary); description != "" {
		v.Status = "ready"
		v.Summary = description
		v.Version = "rss-description-v1"
		v.Origin = "rss"
		return v, true
	}
	return v, false
}

func (s *Server) readCardPreview(ctx context.Context, n mlapi.ToolNews) (cardPreviewView, error) {
	v, immediate := immediateCardPreview(n)
	if immediate {
		return v, nil
	}
	var expires *time.Time
	var output []byte
	err := s.db.QueryRow(ctx, `SELECT status,summary,lease_until,output FROM news_card_previews
 WHERE news_id=$1 AND content_hash=$2 AND max_chars=140 AND prompt_version=$3`, n.ID, n.ContentHash, mlapi.CardPreviewPromptVersion).Scan(&v.Status, &v.Summary, &expires, &output)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	if v.Status == "ready" {
		var audit mlapi.CardPreviewResponse
		_ = json.Unmarshal(output, &audit)
		if !production.ModelAllowed(audit.Model) || unsafeStoredPayload(output) {
			v.Status = "error"
			v.Summary = ""
		}
	}
	// An interrupted process cannot leave the card spinning forever, even before startup recovery.
	if v.Status == "pending" && (expires == nil || !expires.After(time.Now())) {
		v.Status = "error"
	}
	if v.Status == "insufficient" {
		v.Reason = "insufficient_evidence"
		if !hasCardPreviewSourceText(n) {
			v.Reason = "title_only"
		}
	}
	if v.Status != "ready" {
		v.Summary = ""
	}
	return v, nil
}

func (s *Server) cardPreview(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, 400, "неверный id")
		return
	}
	n, err := s.cardPreviewNews(r.Context(), u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v, err := s.readCardPreview(r.Context(), n)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, v)
}

func (s *Server) generateCardPreview(w http.ResponseWriter, r *http.Request, u User) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	var input struct {
		Retry bool `json:"retry"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input); err != nil {
			httpError(w, 400, "неверный запрос")
			return
		}
	}
	id, ok := pathID(r)
	if !ok {
		httpError(w, 400, "неверный id")
		return
	}
	n, err := s.cardPreviewNews(r.Context(), u, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if v, immediate := immediateCardPreview(n); immediate {
		writeJSON(w, v)
		return
	}
	// Source retrieval is limited to title-only feeds, after authorization. GET stays read-only.
	n, err = s.hydrateCardPreviewSource(r.Context(), u, n)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if n.ContentOrigin != "user" && n.ContentReason != "user_unverified" && !hasCardPreviewSourceText(n) {
		snapshot, _ := json.Marshal(n)
		_, err = s.db.Exec(r.Context(), `INSERT INTO news_card_previews(news_id,content_hash,max_chars,prompt_version,status,source_snapshot,attempt,error_reason)
  VALUES($1,$2,140,$3,'insufficient',$4,$5,'title_only')
  ON CONFLICT(news_id,content_hash,max_chars,prompt_version) DO UPDATE SET status='insufficient',summary='',output='{}',
  source_snapshot=excluded.source_snapshot,attempt=excluded.attempt,error_reason='title_only',lease_until=NULL,updated_at=now()`,
			n.ID, n.ContentHash, mlapi.CardPreviewPromptVersion, snapshot, rand.Text())
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		writeJSON(w, cardPreviewView{Status: "insufficient", NewsID: n.ID, Version: mlapi.CardPreviewPromptVersion, Reason: "title_only", Origin: "ai"})
		return
	}
	v, err := s.readCardPreview(r.Context(), n)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// An explicit retry never authorizes a private/manual source for the shared recap model.
	if n.ContentOrigin == "user" || n.ContentReason == "user_unverified" {
		writeJSON(w, v)
		return
	}
	if v.Status != "missing" && !(input.Retry && (v.Status == "error" || v.Status == "insufficient")) {
		if v.Status == "pending" {
			w.WriteHeader(http.StatusAccepted)
		}
		writeJSON(w, v)
		return
	}
	snapshot, err := json.Marshal(n)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	attempt := rand.Text()
	var claimed string
	// A database claim deduplicates across companies, roles and simultaneous requests.
	err = s.db.QueryRow(r.Context(), `INSERT INTO news_card_previews
 (news_id,content_hash,max_chars,prompt_version,status,source_snapshot,attempt,lease_until)
 VALUES($1,$2,140,$3,'pending',$4,$5,now()+interval '3 minutes')
 ON CONFLICT(news_id,content_hash,max_chars,prompt_version) DO UPDATE
 SET status='pending',summary='',output='{}',source_snapshot=excluded.source_snapshot,attempt=excluded.attempt,
 lease_until=excluded.lease_until,error_reason='',updated_at=now()
 WHERE $6 AND (news_card_previews.status IN ('error','insufficient') OR (news_card_previews.status='ready' AND NOT `+production.ModelSQL("news_card_previews.output->>'model'")+`) OR (news_card_previews.status='pending' AND (news_card_previews.lease_until IS NULL OR news_card_previews.lease_until<=now())))
 RETURNING attempt`, n.ID, n.ContentHash, mlapi.CardPreviewPromptVersion, snapshot, attempt, input.Retry).Scan(&claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		v, err = s.readCardPreview(r.Context(), n)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if v.Status == "pending" {
			w.WriteHeader(http.StatusAccepted)
		}
		writeJSON(w, v)
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !s.runs.spawn(func() { s.runCardPreview(u, id, n, attempt) }) {
		s.finishCardPreview(n, attempt, mlapi.CardPreviewResponse{}, errors.New("shutdown"))
		v.Status = "error"
		writeJSON(w, v)
		return
	}
	v.Status = "pending"
	v.Reason = ""
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusAccepted)
	writeJSON(w, v)
}

func (s *Server) runCardPreview(u User, storyID int64, n mlapi.ToolNews, attempt string) {
	ctx, cancel := context.WithTimeout(s.bg, 2*time.Minute)
	defer cancel()
	var runID int64
	err := s.db.QueryRow(ctx, `INSERT INTO agent_runs(company_id,user_id,user_role,story_id,news_id,kind,news_content_hash)
 VALUES($1,$2,$3,$4,$5,'preview',$6) RETURNING id`, u.CompanyID, u.ID, u.Role, storyID, n.ID, n.ContentHash).Scan(&runID)
	if err != nil {
		s.finishCardPreview(n, attempt, mlapi.CardPreviewResponse{}, err)
		return
	}
	_, err = s.db.Exec(ctx, `UPDATE news_card_previews SET run_id=$1 WHERE news_id=$2 AND content_hash=$3 AND attempt=$4`, runID, n.ID, n.ContentHash, attempt)
	if err != nil {
		s.finishRun(runID, err)
		s.finishCardPreview(n, attempt, mlapi.CardPreviewResponse{}, err)
		return
	}
	token := s.seal(previewTokenPurpose, strconv.FormatInt(runID, 10))
	out, err := s.ml.Preview(ctx, mlapi.CardPreviewRequest{RunID: runID, News: n, MaxChars: mlapi.CardPreviewMaxChars,
		Tools: mlapi.ToolsAccess{BaseURL: strings.TrimSuffix(s.cfg.ToolsBaseURL, "/") + "/preview", Token: token}})
	if err == nil {
		err = validateCardPreview(out, n)
	}
	s.finishCardPreview(n, attempt, out, err)
	s.finishRun(runID, err)
}

func (s *Server) finishCardPreview(n mlapi.ToolNews, attempt string, out mlapi.CardPreviewResponse, runErr error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.bg), 5*time.Second)
	defer cancel()
	status, summary, reason := out.Status, out.Summary, ""
	if runErr != nil {
		status, summary, reason = "error", "", "generation_failed"
		s.log.Warn("card preview failed", "news", n.ID, "err", runErr)
	}
	output, _ := json.Marshal(out)
	_, err := s.db.Exec(ctx, `UPDATE news_card_previews SET status=$1,summary=$2,output=$3,error_reason=$4,
 lease_until=NULL,updated_at=now() WHERE news_id=$5 AND content_hash=$6 AND max_chars=140 AND prompt_version=$7 AND attempt=$8`,
		status, summary, output, reason, n.ID, n.ContentHash, mlapi.CardPreviewPromptVersion, attempt)
	if err != nil {
		s.log.Error("save card preview", "news", n.ID, "err", err)
	}
}

var previewNumber = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)
var previewSentences = regexp.MustCompile(`[.!?]+(?:\s|$)`)
var previewURL = regexp.MustCompile(`(?i)(https?://|www\.|\]\(|[a-z0-9-]+\.(?:ru|com|org|net|рф)(?:[/.\s]|$))`)

func validateCardPreview(out mlapi.CardPreviewResponse, n mlapi.ToolNews) error {
	if !production.ModelAllowed(out.Model) || out.PromptVersion != mlapi.CardPreviewPromptVersion || out.Model == "" {
		return errors.New("invalid preview provenance")
	}
	if out.Status == "insufficient" {
		if out.Summary != "" || len(out.Quotes) != 0 {
			return errors.New("insufficient preview has content")
		}
		return nil
	}
	text := out.Summary
	if out.Status != "ready" || text != strings.TrimSpace(text) || utf8.RuneCountInString(text) < 1 || utf8.RuneCountInString(text) > 140 {
		return errors.New("invalid preview size/status")
	}
	if strings.ContainsAny(text, "\n\r…") || strings.Contains(text, "..") || previewURL.MatchString(text) || !strings.ContainsAny(text[len(text)-1:], ".!?") {
		return errors.New("preview must be complete prose without ellipsis or URL")
	}
	if n.ContentScope != "full" || n.ContentTruncated {
		if !strings.HasPrefix(text, "По фрагменту: ") {
			return errors.New("partial source requires visible scope")
		}
	}
	if len(previewSentences.FindAllString(text, -1)) > 2 {
		return errors.New("preview exceeds two sentences")
	}
	source := n.Title + "\n" + n.Summary + "\n" + n.Body
	numbers := map[string]bool{}
	for _, v := range previewNumber.FindAllString(source, -1) {
		numbers[v] = true
	}
	for _, v := range previewNumber.FindAllString(text, -1) {
		if !numbers[v] {
			return fmt.Errorf("unsupported number %s", v)
		}
	}
	if len(out.Quotes) < 1 || len(out.Quotes) > 3 {
		return errors.New("missing literal evidence")
	}
	for _, q := range out.Quotes {
		if strings.TrimSpace(q) == "" || !strings.Contains(source, q) {
			return errors.New("quote not in source")
		}
	}
	return nil
}

// The recap token is purpose-separated: it can write usage, never read company tools or web/fulltext.
func (s *Server) logCardPreviewStep(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	value, valid := s.verify(previewTokenPurpose, token)
	id, err := strconv.ParseInt(value, 10, 64)
	if !ok || !valid || err != nil {
		httpError(w, 401, "неверный токен")
		return
	}
	var allowed bool
	err = s.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM agent_runs WHERE id=$1 AND kind='preview'
 AND status='running' AND started_at>now()-interval '3 minutes')`, id).Scan(&allowed)
	if err != nil || !allowed {
		httpError(w, 401, "запуск недоступен")
		return
	}
	var st mlapi.LogStep
	if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&st); err != nil {
		httpError(w, 400, "неверный шаг")
		return
	}
	if msg := checkStep(st); msg != "" {
		httpError(w, 400, msg)
		return
	}
	if err = s.logStep(r.Context(), id, st); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
