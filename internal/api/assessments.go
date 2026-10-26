package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
	"alf/internal/profile"
)

const assessmentVersion = "impact-v2"
const assessmentNewsHashSQL = `md5(concat_ws(chr(31),n.title,n.summary,n.body))`

type assessmentView struct {
	Tone          string             `json:"tone"`
	Reason        string             `json:"reason"`
	Risks         []mlapi.QuickClaim `json:"risks"`
	Opportunities []mlapi.QuickClaim `json:"opportunities"`
	Sources       map[string]Source  `json:"sources"`
	Model         string             `json:"model"`
	PromptVersion string             `json:"prompt_version"`
}

func assessmentRefs(a mlapi.QuickAssessment) []string {
	refs := []string{}
	for _, claim := range slices.Concat(a.Risks, a.Opportunities) {
		refs = append(refs, claim.Sources...)
	}
	return refs
}

func normalizedQuote(s string) string { return strings.Join(strings.Fields(s), " ") }

// Check every claim, including its news excerpt and actual company feature. A partially
// grounded answer is rejected as a whole, so it cannot become a falsely confident colour.
func validateAssessment(a mlapi.QuickAssessment, news mlapi.ToolNews, known map[string]Source) error {
	if a.StoryID <= 0 || a.PromptVersion != assessmentVersion || strings.TrimSpace(a.Reason) == "" ||
		strings.TrimSpace(a.Model) == "" || templateModel.MatchString(a.Model) {
		return errors.New("invalid assessment metadata")
	}
	wantTone := "unknown"
	switch {
	case len(a.Risks) > 0 && len(a.Opportunities) > 0:
		wantTone = "mixed"
	case len(a.Risks) > 0:
		wantTone = "risk"
	case len(a.Opportunities) > 0:
		wantTone = "opportunity"
	}
	if a.Tone != wantTone {
		return errors.New("assessment tone does not match grounded claims")
	}
	for _, claim := range slices.Concat(a.Risks, a.Opportunities) {
		if strings.TrimSpace(claim.Text) == "" || claim.Kind != mlapi.KindModel {
			return errors.New("quick assessment must contain a model inference")
		}
		quote := normalizedQuote(claim.NewsQuote)
		quoted := quote != "" && (strings.Contains(normalizedQuote(news.Title), quote) ||
			strings.Contains(normalizedQuote(news.Summary), quote) || strings.Contains(normalizedQuote(news.Body), quote))
		if !quoted {
			return errors.New("assessment news quote is not in the current publication")
		}
		hasNews, hasFeature := false, false
		for _, ref := range claim.Sources {
			source, ok := known[ref]
			if !ok {
				return fmt.Errorf("unresolved assessment source %q", ref)
			}
			switch {
			case ref == news.Ref && source.Kind == "news":
				hasNews = true
			case strings.HasPrefix(ref, "feature:") && source.Kind == "feature" && strings.TrimSpace(source.Text) != "":
				hasFeature = true
			default:
				return fmt.Errorf("source %q is outside the preliminary assessment evidence", ref)
			}
		}
		if !hasNews || !hasFeature {
			return errors.New("assessment needs current news and a real company feature")
		}
	}
	return nil
}

func makeAssessmentView(a mlapi.QuickAssessment, known map[string]Source) *assessmentView {
	sources := map[string]Source{}
	for _, ref := range assessmentRefs(a) {
		sources[ref] = known[ref]
	}
	return &assessmentView{Tone: a.Tone, Reason: a.Reason, Risks: append([]mlapi.QuickClaim{}, a.Risks...),
		Opportunities: append([]mlapi.QuickClaim{}, a.Opportunities...), Sources: sources,
		Model: a.Model, PromptVersion: a.PromptVersion}
}

// assessmentViews loads the whole requested set at once. Cache freshness is checked against
// the current feed representative, company profile and exact publication contents, also on read.
func (s *Server) assessmentViews(ctx context.Context, u User, storyIDs []int64) (map[int64]*assessmentView, error) {
	out := map[int64]*assessmentView{}
	if len(storyIDs) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx, `SELECT q.story_id,q.model,q.payload,n.id,n.title,coalesce(n.summary,''),coalesce(n.body,''),n.url,coalesce(n.published_at,n.fetched_at)
		FROM impact_assessments q
		JOIN feed_items f ON f.company_id=q.company_id AND f.user_role=q.user_role AND f.story_id=q.story_id AND f.news_id=q.news_id
		JOIN company_profiles p ON p.company_id=q.company_id AND p.profile_hash=q.profile_hash
		JOIN news n ON n.id=q.news_id
		WHERE q.company_id=$1 AND q.user_role=$2 AND q.story_id=ANY($3::bigint[]) AND q.prompt_version=$4
		 AND q.news_hash=`+assessmentNewsHashSQL+` AND q.model !~* 'stub|mock|demo|fallback'
		 AND n.source_id<>'demo' AND coalesce(n.published_at,n.fetched_at)<=now()
		 AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.story_id=q.story_id)`, u.CompanyID, u.Role, storyIDs, assessmentVersion)
	if err != nil {
		return nil, err
	}
	type cached struct {
		story int64
		model string
		raw   []byte
		news  mlapi.ToolNews
		a     mlapi.QuickAssessment
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (cached, error) {
		var c cached
		err := row.Scan(&c.story, &c.model, &c.raw, &c.news.ID, &c.news.Title, &c.news.Summary, &c.news.Body, &c.news.URL, &c.news.PublishedAt)
		c.news.Ref = fmt.Sprintf("news:%d", c.news.ID)
		return c, err
	})
	if err != nil || len(all) == 0 {
		return out, err
	}
	features, _, err := s.companyFeatures(ctx, u.CompanyID)
	if err != nil {
		return nil, err
	}
	refs := []string{}
	for i := range all {
		c := &all[i]
		if json.Unmarshal(c.raw, &c.a) == nil {
			refs = append(refs, assessmentRefs(c.a)...)
		}
	}
	slices.Sort(refs)
	known, err := s.resolve(ctx, slices.Compact(refs), features, u.Role)
	if err != nil {
		return nil, err
	}
	for _, c := range all {
		if c.a.StoryID == c.story && c.a.Model == c.model && validateAssessment(c.a, c.news, known) == nil {
			view := makeAssessmentView(c.a, known)
			view.Sources[c.news.Ref] = Source{Ref: c.news.Ref, Kind: "news", Title: c.news.Title, Text: c.news.Summary, URL: c.news.URL, Date: c.news.PublishedAt.Format("2006-01-02")}
			if title, text, ok := featureSource("profile", features); ok && strings.TrimSpace(text) != "" {
				view.Sources["feature:profile"] = Source{Ref: "feature:profile", Kind: "feature", Title: title, Text: text}
			}
			out[c.story] = view
		}
	}
	return out, nil
}

func (s *Server) hydrateFeedAssessments(ctx context.Context, u User, items []feedItem) error {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.StoryID)
	}
	views, err := s.assessmentViews(ctx, u, ids)
	if err != nil {
		return err
	}
	for i := range items {
		items[i].Assessment = views[items[i].StoryID]
	}
	return nil
}

// One ML request, one run, one atomic cache write. Missing, duplicate or foreign story IDs
// invalidate the entire response. A genuine unknown answer is cached; a transport failure is not.
func (s *Server) prepareAssessmentBatch(ctx context.Context, key preparationKey, u User, candidates []preparationCandidate) (ready map[int64]bool, retErr error) {
	ready = map[int64]bool{}
	if key.company != u.CompanyID || key.role != u.Role || key.hash == "" || len(candidates) == 0 || len(candidates) > 12 {
		return ready, errors.New("invalid assessment batch context")
	}
	ids := make([]int64, 0, len(candidates))
	wanted := map[int64]int64{}
	for _, c := range candidates {
		if c.storyID <= 0 || c.newsID <= 0 || wanted[c.storyID] != 0 {
			return ready, errors.New("invalid or duplicate assessment candidate")
		}
		ids = append(ids, c.storyID)
		wanted[c.storyID] = c.newsID
	}
	var p mlapi.ToolProfile
	err := s.db.QueryRow(ctx, `SELECT company_id,profile_text,features FROM company_profiles WHERE company_id=$1 AND profile_hash=$2`, key.company, key.hash).
		Scan(&p.CompanyID, &p.Text, &p.Features)
	if err != nil {
		return ready, err
	}
	p.Ref = "feature:profile"
	var features profile.Features
	if err := json.Unmarshal(p.Features, &features); err != nil {
		return ready, err
	}
	// Recheck scope before incurring model cost; do not trust a caller-provided news ID.
	type snapshot struct {
		story, news int64
		hash        string
		relevance   []byte
	}
	rows, err := s.db.Query(ctx, `SELECT f.story_id,f.news_id,`+assessmentNewsHashSQL+`,f.score_breakdown
		FROM feed_items f JOIN news n ON n.id=f.news_id
		WHERE f.company_id=$1 AND f.user_role=$2 AND f.story_id=ANY($3::bigint[])
		 AND n.source_id<>'demo' AND coalesce(n.published_at,n.fetched_at)<=now()
		 AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.story_id=f.story_id)`, u.CompanyID, u.Role, ids)
	if err != nil {
		return ready, err
	}
	snapshots, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (snapshot, error) {
		var x snapshot
		err := row.Scan(&x.story, &x.news, &x.hash, &x.relevance)
		return x, err
	})
	if err != nil {
		return ready, err
	}
	if len(snapshots) != len(candidates) {
		return ready, errors.New("assessment candidate is outside the feed")
	}
	for _, x := range snapshots {
		if wanted[x.story] != x.news {
			return ready, errors.New("assessment news representative changed")
		}
	}
	// Joining an already cached batch must not trigger another paid request.
	cached, err := s.assessmentViews(ctx, u, ids)
	if err != nil {
		return ready, err
	}
	// An interactive full analysis can finish while this batch waits for its worker slot.
	fullRows, err := s.db.Query(ctx, `SELECT i.story_id FROM insights i
	 JOIN company_profiles p ON p.company_id=i.company_id AND p.profile_hash=i.profile_hash
	 WHERE i.company_id=$1 AND i.user_role=$2 AND i.profile_hash=$3 AND i.story_id=ANY($4::bigint[])
	 AND i.model !~* 'stub|mock|demo|fallback' AND trim(i.model)<>'' AND `+insightVersionSQL("5"), u.CompanyID, u.Role, key.hash, ids,
		s.insightVersions(ctx))
	if err != nil {
		return ready, err
	}
	fullIDs, err := pgx.CollectRows(fullRows, pgx.RowTo[int64])
	if err != nil {
		return ready, err
	}
	todo := snapshots[:0]
	for _, x := range snapshots {
		if cached[x.story] != nil || slices.Contains(fullIDs, x.story) {
			ready[x.story] = true
		} else {
			todo = append(todo, x)
		}
	}
	if len(todo) == 0 {
		return ready, nil
	}
	var runID int64
	err = s.db.QueryRow(ctx, `INSERT INTO agent_runs(company_id,user_id,user_role,kind) VALUES($1,$2,$3,'assessment') RETURNING id`, u.CompanyID, u.ID, u.Role).Scan(&runID)
	if err != nil {
		return ready, err
	}
	defer func() { s.finishRun(runID, retErr) }()
	req := mlapi.AssessmentRequest{RunID: runID, CompanyID: u.CompanyID, UserRole: u.Role, Profile: p,
		Items: []mlapi.AssessmentItem{}, Tools: mlapi.ToolsAccess{BaseURL: s.cfg.ToolsBaseURL, Token: s.runToken(runID)}}
	newsByStory := map[int64]mlapi.ToolNews{}
	for _, x := range todo {
		news, err := s.toolNews(ctx, x.news, run{ID: runID, CompanyID: u.CompanyID, Role: u.Role, StoryID: x.story, NewsID: x.news})
		if err != nil {
			return ready, err
		}
		var relevance mlapi.ToolRelevance
		if err = json.Unmarshal(x.relevance, &relevance); err != nil {
			return ready, err
		}
		req.Items = append(req.Items, mlapi.AssessmentItem{StoryID: x.story, News: news, Relevance: relevance})
		newsByStory[x.story] = news
	}
	if s.ml == nil {
		return ready, errors.New("assessment ML client is unavailable")
	}
	resp, err := s.ml.Assess(ctx, req)
	if err != nil {
		return ready, err
	}
	if len(resp.Results) != len(todo) {
		return ready, errors.New("assessment response has missing or extra results")
	}
	// Paid result: finish verification and saving within a bounded independent context.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	results := map[int64]mlapi.QuickAssessment{}
	refs := []string{}
	for _, a := range resp.Results {
		if _, ok := newsByStory[a.StoryID]; !ok {
			return ready, errors.New("assessment returned a foreign story")
		}
		if _, ok := results[a.StoryID]; ok {
			return ready, errors.New("assessment returned duplicate stories")
		}
		results[a.StoryID] = a
		refs = append(refs, assessmentRefs(a)...)
	}
	slices.Sort(refs)
	known, err := s.resolve(saveCtx, slices.Compact(refs), features, u.Role)
	if err != nil {
		return ready, err
	}
	for id, a := range results {
		if err := validateAssessment(a, newsByStory[id], known); err != nil {
			return ready, err
		}
	}
	tx, err := s.db.Begin(saveCtx)
	if err != nil {
		return ready, err
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck
	var currentHash string
	err = tx.QueryRow(saveCtx, `SELECT profile_hash FROM company_profiles WHERE company_id=$1 FOR SHARE`, u.CompanyID).Scan(&currentHash)
	if err != nil {
		return ready, err
	}
	if currentHash != key.hash {
		return ready, errors.New("assessment company profile changed during generation")
	}
	for _, x := range todo {
		var currentNews int64
		var currentNewsHash string
		err = tx.QueryRow(saveCtx, `SELECT f.news_id,`+assessmentNewsHashSQL+` FROM feed_items f JOIN news n ON n.id=f.news_id
		 WHERE f.company_id=$1 AND f.user_role=$2 AND f.story_id=$3 AND n.source_id<>'demo'
		 AND coalesce(n.published_at,n.fetched_at)<=now()
		 AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.story_id=f.story_id) FOR SHARE OF f,n`, u.CompanyID, u.Role, x.story).Scan(&currentNews, &currentNewsHash)
		if err != nil {
			return ready, err
		}
		if currentNews != x.news || currentNewsHash != x.hash {
			return ready, errors.New("assessment publication changed during generation")
		}
		a := results[x.story]
		if a.Risks == nil {
			a.Risks = []mlapi.QuickClaim{}
		}
		if a.Opportunities == nil {
			a.Opportunities = []mlapi.QuickClaim{}
		}
		raw, err := json.Marshal(a)
		if err != nil {
			return ready, err
		}
		_, err = tx.Exec(saveCtx, `INSERT INTO impact_assessments(company_id,user_role,profile_hash,story_id,news_id,news_hash,prompt_version,model,payload)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT(company_id,user_role,profile_hash,story_id,prompt_version) DO UPDATE SET news_id=EXCLUDED.news_id,
		 news_hash=EXCLUDED.news_hash,model=EXCLUDED.model,payload=EXCLUDED.payload,created_at=now()`, u.CompanyID, u.Role, key.hash, x.story, x.news, x.hash, assessmentVersion, a.Model, raw)
		if err != nil {
			return ready, err
		}
	}
	if err = tx.Commit(saveCtx); err != nil {
		return ready, err
	}
	for _, x := range todo {
		ready[x.story] = true
	}
	return ready, nil
}
