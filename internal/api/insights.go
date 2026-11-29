package api

import (
	"alf/contracts"
	"alf/internal/production"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
	"alf/internal/profile"
	"alf/internal/taxonomy"
)

// generateInsight отдаёт разбор сюжета из ленты пользователя: готовый из кэша или поток шагов агента ML (SSE).
// Готовый разбор кэшируется по (сюжет, хэш профиля, роль); ?refresh=1 — пересчитать.
//
// Запуск агента не привязан к запросу: на ключ кэша идёт не больше одного запуска, повторное открытие
// во время работы подключается к нему, а ушедший пользователь только отписывается — разбор доводится до
// конца и попадает в кэш. Прерывает запуск только таймаут ML или остановка api (статус cancelled).
func (s *Server) generateInsight(w http.ResponseWriter, r *http.Request, u User) {
	storyID, ok := pathID(r)
	if !ok {
		httpError(w, http.StatusBadRequest, "неверный id")
		return
	}
	ctx := r.Context()
	var (
		newsID      int64
		profileHash string
	)
	err := s.db.QueryRow(ctx, `
		SELECT f.news_id, p.profile_hash FROM feed_items f JOIN company_profiles p ON p.company_id = f.company_id
		WHERE f.company_id = $1 AND f.user_role = $2 AND f.story_id = $3`, u.CompanyID, u.Role, storyID).
		Scan(&newsID, &profileHash)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	if err = s.requireProductionNews(ctx, newsID, u); err != nil {
		s.serverError(w, r, err)
		return
	}
	facts, err := currentClarifications(ctx, s.db, u, storyID, newsID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)
	send := func(event string, data any) {
		raw, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
		if flusher != nil {
			flusher.Flush()
		}
	}

	key := runKey{companyID: u.CompanyID, contextKey: facts.Key, storyID: storyID, profileHash: profileHash, role: u.Role}
	if r.URL.Query().Get("refresh") != "1" {
		var cached int64
		hash, hashErr := s.currentNewsHash(ctx, newsID, run{CompanyID: u.CompanyID, Role: u.Role})
		if hashErr != nil {
			s.serverError(w, r, hashErr)
			return
		}
		requireContent := s.cfg.ContentFetch != nil || s.cfg.Web.Fetch != nil
		err := s.db.QueryRow(ctx, `SELECT id FROM insights WHERE story_id = $1 AND coalesce(base_profile_hash,profile_hash) = $2 AND user_role = $3
			AND context_key=$10 AND company_id = $5 AND ($4::boolean AND `+production.ModelSQL("model")+`)
			AND (coalesce(cardinality($8::text[]), 0) = 0 OR prompt_version = ANY($8::text[]))
			AND (NOT $7::boolean OR (news_content_hash=$6 AND NOT EXISTS(SELECT 1 FROM news WHERE id=$9 AND content_scope<>'full' AND content_retry_after<=now())))
			ORDER BY id DESC LIMIT 1`, storyID, profileHash, u.Role, s.cfg.IgnoreStubCache, u.CompanyID, hash, requireContent,
			s.insightVersions(ctx), newsID, key.contextKey).Scan(&cached)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			s.serverError(w, r, err)
			return
		}
		if err == nil {
			send("done", map[string]any{"insight_id": cached, "cached": true})
			return
		}
	}
	// refresh во время идущего запуска подключается к нему: второй платный запуск того же разбора не нужен.
	run, _ := s.runs.join(key, func(run *liveRun) { s.runInsight(run, key, u, newsID, facts.Facts) })
	run.follow(ctx, send)
}

// runInsight — один запуск агента: от записи в agent_runs до сохранения разбора. Работает в фоне
// с контекстом сервера, события отдаёт подписчикам через run.
func (s *Server) runInsight(run *liveRun, key runKey, u User, newsID int64, facts []mlapi.ConfirmedFact) {
	ctx := s.bg
	fail := func(runID int64, err error, msg string) {
		s.finishRun(runID, err)
		run.finish("error", map[string]string{"message": msg})
	}

	var runID int64
	err := s.db.QueryRow(ctx, `INSERT INTO agent_runs (company_id, user_id, user_role, story_id, news_id, kind)
		VALUES ($1, $2, $3, $4, $5, 'insight') RETURNING id`, u.CompanyID, u.ID, u.Role, key.storyID, newsID).Scan(&runID)
	if err != nil {
		s.log.Error("create run", "err", err)
		run.finish("error", map[string]string{"message": "не удалось начать анализ"})
		return
	}
	run.publish("run", map[string]int64{"run_id": runID})

	ins, err := s.ml.Insight(ctx, mlapi.InsightRequest{
		ProductRules:   contracts.PaidProductRules,
		ConfirmedFacts: facts, RunID: runID, CompanyID: u.CompanyID, UserRole: u.Role, StoryID: key.storyID, NewsID: newsID,
		Tools: mlapi.ToolsAccess{BaseURL: s.cfg.ToolsBaseURL, Token: s.runToken(runID)},
	}, func(st mlapi.Step) { run.publish("step", st) }, func(section mlapi.InsightSection) {
		if err := s.publishInsightSection(ctx, run, key, u, newsID, section); err != nil {
			// Ошибка раннего блока не теряет уже оплачиваемый итоговый разбор.
			s.log.Warn("validate insight section", "run", runID, "section", section.Section, "err", err)
		}
	})
	if err != nil {
		s.log.Error("insight run", "run", runID, "err", err)
		msg := "ML-сервис не смог подготовить разбор, попробуйте позже"
		if capacity := contextCapacityMessage(err); capacity != "" {
			msg = capacity
		}
		fail(runID, err, msg)
		return
	}

	if !production.ModelAllowed(ins.Model) {
		fail(runID, errLegacyOutput, legacyUnavailable)
		return
	}
	// Разбор уже оплачен: проверку и сохранение доводим до конца, даже если api останавливается.
	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancelSave()
	f, profileText, err := s.companyFeatures(saveCtx, u.CompanyID)
	if err != nil {
		fail(runID, err, "профиль компании недоступен")
		return
	}
	validation, err := s.validate(saveCtx, &ins, f, profileText, newsID, facts, u.Role)
	if err != nil {
		s.log.Error("validate insight", "run", runID, "err", err)
		fail(runID, err, "не удалось проверить источники разбора")
		return
	}
	payload, _ := json.Marshal(ins)
	validationJSON, _ := json.Marshal(validation)

	var insightID int64
	var contentHash string
	err = s.db.QueryRow(saveCtx, `SELECT news_content_hash FROM agent_runs WHERE id=$1`, runID).Scan(&contentHash)
	if err != nil {
		fail(runID, err, "не удалось сохранить текст источника")
		return
	}
	insightID, err = s.storeInsight(saveCtx, key, u, newsID, runID, ins, facts, payload, validationJSON, contentHash)
	if err != nil {
		s.log.Error("save insight", "run", runID, "err", err)
		if errors.Is(err, errClarificationsChanged) {
			fail(runID, err, "Уточнения изменились во время анализа. Пересоберите разбор.")
		} else {
			fail(runID, err, "Не удалось сохранить разбор")
		}
		return
	}
	s.finishRun(runID, nil)
	run.finish("done", map[string]any{"insight_id": insightID, "cached": false})
}

var errClarificationsChanged = errors.New("clarifications changed during analysis")

func (s *Server) storeInsight(ctx context.Context, key runKey, u User, newsID, runID int64, ins mlapi.Insight, facts []mlapi.ConfirmedFact, payload, validationJSON []byte, contentHash string) (int64, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", u.CompanyID); err != nil {
		return 0, err
	}
	current, err := currentClarifications(ctx, tx, u, key.storyID, newsID)
	if err != nil {
		return 0, err
	}
	if current.Key != key.contextKey {
		return 0, errClarificationsChanged
	}
	if facts == nil {
		facts = []mlapi.ConfirmedFact{}
	}
	var insightID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO insights (company_id, user_role, story_id, profile_hash, payload, validation, model, prompt_version, agent_run_id,news_content_hash,context_key,applied_context,base_profile_hash)
		VALUES ($1, $2, $3, CASE WHEN $11='' THEN $4 ELSE $4 || ':context:' || $11 END,
			$5, $6, $7, $8, $9,$10,$11,$12,CASE WHEN $11<>'' THEN $4 END)
		ON CONFLICT (story_id, profile_hash, user_role) DO UPDATE SET payload = EXCLUDED.payload,
			validation = EXCLUDED.validation, model = EXCLUDED.model, prompt_version = EXCLUDED.prompt_version,
			agent_run_id = EXCLUDED.agent_run_id, news_content_hash=EXCLUDED.news_content_hash,created_at = now()
		RETURNING id`, u.CompanyID, u.Role, key.storyID, key.profileHash, payload, validationJSON,
		ins.Model, ins.PromptVersion, runID, contentHash, key.contextKey, facts).Scan(&insightID)
	if err != nil {
		return 0, err
	}
	return insightID, tx.Commit(ctx)
}

// publishInsightSection пропускает только факты текущей основной опубликованной новости.
// Идентификаторы компании, роли, сюжета и новости берутся из запуска, а не из сообщения ML.
// Частичный блок существует только в replay SSE; сохранение и статус done остаются у итогового разбора.
func (s *Server) publishInsightSection(ctx context.Context, run *liveRun, key runKey, u User, newsID int64, section mlapi.InsightSection) error {
	ins := mlapi.Insight{WhatHappened: primaryNewsClaims(section, newsID)}
	if len(ins.WhatHappened) == 0 {
		return nil
	}
	var published bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM news n WHERE n.id = $1 AND n.story_id = $2
		AND NOT EXISTS (SELECT 1 FROM manual_events m WHERE m.news_id = n.id)
	)`, newsID, key.storyID).Scan(&published); err != nil {
		return err
	}
	if !published {
		return nil
	}
	f, _, err := s.companyFeatures(ctx, u.CompanyID)
	if err != nil {
		return err
	}
	ref := "news:" + strconv.FormatInt(newsID, 10)
	sources, err := s.resolve(ctx, []string{ref}, f, u.Role)
	if err != nil {
		return err
	}
	filterClaims(&ins, sources)
	if len(ins.WhatHappened) == 0 {
		return nil
	}
	run.publish("section", map[string]any{
		"story_id": key.storyID, "section": "what_happened", "claims": ins.WhatHappened, "sources": sources,
	})
	return nil
}

// primaryNewsClaims отклоняет утверждение целиком, если оно ссылается ещё на что-либо:
// удаление чужого ref могло бы выдать смешанный вывод модели за факт основной новости.
func primaryNewsClaims(section mlapi.InsightSection, newsID int64) []mlapi.Claim {
	if section.Section != "what_happened" || newsID <= 0 {
		return nil
	}
	ref := "news:" + strconv.FormatInt(newsID, 10)
	var claims []mlapi.Claim
	for _, claim := range section.Claims {
		claim.Text = strings.TrimSpace(claim.Text)
		if claim.Kind != mlapi.KindFact || claim.Text == "" || len(claim.Sources) == 0 {
			continue
		}
		if !slices.ContainsFunc(claim.Sources, func(source string) bool { return source != ref }) {
			claims = append(claims, claim)
		}
	}
	return claims
}

// finishRun записывает итог запуска. Остановка api (отмена контекста сервера) — cancelled: это не сбой
// агента и в метрику неудачных запусков не идёт.
func (s *Server) finishRun(runID int64, runErr error) {
	status, errText := "done", ""
	switch {
	case runErr != nil && s.bg.Err() != nil && errors.Is(runErr, context.Canceled):
		status, errText = "cancelled", "api остановлен во время запуска"
	case errors.Is(runErr, mlapi.ErrContextExceeded):
		status, errText = "failed", mlapi.ErrContextExceeded.Error()
	case runErr != nil:
		status, errText = "failed", runErr.Error()
	}
	_, err := s.db.Exec(context.Background(), `
		UPDATE agent_runs SET status = $2, error = nullif($3, ''), finished_at = now(),
			tokens_in = (SELECT coalesce(sum(tokens_in), 0) FROM llm_usage WHERE run_id = $1),
			tokens_out = (SELECT coalesce(sum(tokens_out), 0) FROM llm_usage WHERE run_id = $1),
			cost_rub = (SELECT coalesce(sum(cost_rub), 0) FROM llm_usage WHERE run_id = $1)
		WHERE id = $1`, runID, status, errText)
	if err != nil {
		s.log.Warn("finish run", "run", runID, "err", err)
	}
}

// Validation — проверка разбора backend: утверждения без подтверждённых источников отбрасываются.
type Validation struct {
	Claims   int      `json:"claims"`
	Dropped  int      `json:"dropped"`
	Problems []string `json:"problems"`
}

// validate оставляет только существующие источники и проверяет соответствие типа утверждения источнику:
// позиция банка — только из материалов банка, факт — из новости, рыночных данных или платежей.
func (s *Server) validate(ctx context.Context, ins *mlapi.Insight, f profile.Features, profileText string, newsID int64, facts []mlapi.ConfirmedFact, roles ...string) (Validation, error) {
	var refs []string
	for _, block := range claimBlocks(ins) {
		for _, c := range *block {
			refs = append(refs, c.Sources...)
		}
	}
	known, err := s.resolve(ctx, refs, f, roles...)
	if err != nil {
		return Validation{}, err
	}
	addClarificationSources(known, facts)
	validation := filterClaims(ins, known)
	if src, ok := known["feature:profile"]; ok {
		src.Text = profileText
		known[src.Ref] = src
	}
	filterPaidProducts(ins, fmt.Sprintf("news:%d", newsID), known)
	return validation, nil
}

// filterClaims убирает неизвестные источники и утверждения, тип которых не подтверждён источником, — те же
// правила, что у ML (ml/app/claims.py): факт без ссылки на новость или данные — вывод модели; риск и возможность —
// механизм «событие → признак компании», без обеих ссылок отбрасываются (ML-3).
// Пустые блоки становятся пустыми массивами: в сохранённом JSON не бывает null.
func filterClaims(ins *mlapi.Insight, known map[string]Source) Validation {
	v := Validation{Problems: []string{}}
	if ins.Limitations == nil {
		ins.Limitations = []string{}
	}
	for _, block := range claimBlocks(ins) {
		mechanism := block == &ins.Risks || block == &ins.Opportunities
		kept := make([]mlapi.Claim, 0, len(*block))
		for _, c := range *block {
			v.Claims++
			var valid []string
			for _, ref := range c.Sources {
				if _, ok := known[ref]; ok {
					valid = append(valid, ref)
				}
			}
			if c.Kind == mlapi.KindFact && len(valid) > 0 && !hasPrefix(valid, "news:", "market:", "counterparty:") {
				c.Kind = mlapi.KindModel // факт со ссылкой только на профиль — по сути вывод о компании
			}
			problem := ""
			switch {
			case block == &ins.BankView && !datedBankPosition(c, known):
				problem = "позиция банка требует датированных материалов банка по каждому основанию"
			case len(valid) == 0:
				problem = "нет подтверждённых источников"
			case c.Kind == mlapi.KindAnalytics && !hasPrefix(valid, "chunk:", "forecast:"):
				problem = "позиция банка без ссылки на материалы банка"
			case mechanism && !hasPrefix(valid, "feature:"):
				problem = "нет ссылки на признак компании"
			case mechanism && !hasPrefix(valid, "news:", "chunk:", "forecast:", "market:", "counterparty:"):
				problem = "нет ссылки на событие, материал банка или данные"
			case c.Kind != mlapi.KindFact && c.Kind != mlapi.KindAnalytics && c.Kind != mlapi.KindModel:
				problem = "неизвестный тип утверждения " + c.Kind
			}
			if problem != "" {
				v.Dropped++
				v.Problems = append(v.Problems, problem+": "+truncate(c.Text, 80))
				continue
			}
			c.Sources = valid
			kept = append(kept, c)
		}
		*block = kept
	}
	return v
}

func datedBankPosition(claim mlapi.Claim, sources map[string]Source) bool {
	if claim.Kind != mlapi.KindAnalytics || len(claim.Sources) == 0 {
		return false
	}
	for _, ref := range claim.Sources {
		if (!strings.HasPrefix(ref, "chunk:") && !strings.HasPrefix(ref, "forecast:")) || sources[ref].Date == "" {
			return false
		}
	}
	return true
}

func claimBlocks(ins *mlapi.Insight) []*[]mlapi.Claim {
	return []*[]mlapi.Claim{&ins.WhatHappened, &ins.WhyItMatters, &ins.Risks, &ins.Opportunities, &ins.Actions, &ins.BankView}
}

func hasPrefix(refs []string, prefixes ...string) bool {
	for _, r := range refs {
		for _, p := range prefixes {
			if strings.HasPrefix(r, p) {
				return true
			}
		}
	}
	return false
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n])) + "…"
}

type insightView struct {
	AssessmentOutcomeKinds []string `json:"assessment_outcome_kinds,omitempty"`

	ContextTopics  map[string]string     `json:"context_topics"`
	FeedbackReason string                `json:"feedback_reason,omitempty"`
	AppliedContext []mlapi.ConfirmedFact `json:"applied_context,omitempty"`
	CurrentContext []mlapi.ConfirmedFact `json:"current_context,omitempty"`
	PreviousImpact []mlapi.Claim         `json:"previous_impact"`
	ID             int64                 `json:"id"`
	StoryID        int64                 `json:"story_id"`
	CreatedAt      time.Time             `json:"created_at"`
	Insight        mlapi.Insight         `json:"insight"`
	Validation     Validation            `json:"validation"`
	Sources        map[string]Source     `json:"sources"`
	Trace          []traceStep           `json:"trace"`
	News           mlapi.ToolNews        `json:"news"`
	Feedback       *int                  `json:"feedback"`
}

type traceStep struct {
	Seq        int             `json:"seq"`
	Kind       string          `json:"kind"`
	Tool       string          `json:"tool,omitzero"`
	Args       json.RawMessage `json:"args,omitzero"`
	Result     json.RawMessage `json:"result,omitzero"`
	Error      string          `json:"error,omitzero"`
	DurationMs int             `json:"duration_ms,omitzero"`
}

func (s *Server) getInsight(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, http.StatusBadRequest, "неверный id")
		return
	}
	ctx := r.Context()
	var (
		v                   insightView
		payload, validation []byte
		currentProfile      bool
		runID               *int64
		newsID              int64
	)
	err := s.db.QueryRow(ctx, `
		SELECT i.id, i.story_id, i.created_at, i.payload,i.applied_context,
			EXISTS(SELECT 1 FROM company_profiles p WHERE p.company_id=i.company_id AND p.profile_hash=coalesce(i.base_profile_hash,i.profile_hash)),
			(SELECT coalesce(prev.payload->'risks','[]') || coalesce(prev.payload->'opportunities','[]') FROM insights prev
			 WHERE prev.company_id=i.company_id AND prev.user_role=i.user_role AND coalesce(prev.base_profile_hash,prev.profile_hash)=coalesce(i.base_profile_hash,i.profile_hash) AND prev.story_id=i.story_id
			 AND prev.id<i.id AND prev.context_key<>i.context_key ORDER BY prev.id DESC LIMIT 1), i.validation, i.agent_run_id, coalesce(ar.news_id, f.news_id),
			(SELECT rating FROM feedback fb WHERE fb.insight_id = i.id AND fb.user_id = $3 ORDER BY fb.id DESC LIMIT 1),
 coalesce((SELECT reason FROM feedback fb WHERE fb.insight_id=i.id AND fb.user_id=$3 ORDER BY fb.id DESC LIMIT 1),'')
		FROM insights i
		LEFT JOIN agent_runs ar ON ar.id = i.agent_run_id
		LEFT JOIN feed_items f ON f.company_id = i.company_id AND f.user_role = i.user_role AND f.story_id = i.story_id
		LEFT JOIN manual_events m ON m.story_id=i.story_id
		WHERE i.id = $1 AND i.company_id = $2 AND i.user_role = $4 `+savedCreatedSQL("i", u)+` AND (m.story_id IS NULL OR (m.company_id=$2 AND m.user_role=$4))`, id, u.CompanyID, u.ID, u.Role).
		Scan(&v.ID, &v.StoryID, &v.CreatedAt, &payload, &v.AppliedContext, &currentProfile, &v.PreviousImpact, &validation, &runID, &newsID, &v.Feedback, &v.FeedbackReason)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var storedModel string
	if err = s.db.QueryRow(ctx, `SELECT model FROM insights WHERE id=$1`, id).Scan(&storedModel); err != nil {
		s.serverError(w, r, err)
		return
	}
	if !production.ModelAllowed(storedModel) || unsafeStoredPayload(payload) {
		s.serverError(w, r, errLegacyOutput)
		return
	}
	if err := json.Unmarshal(payload, &v.Insight); err != nil {
		s.serverError(w, r, err)
		return
	}
	json.Unmarshal(validation, &v.Validation) //nolint:errcheck

	if v.News, err = s.toolNews(ctx, newsID, run{CompanyID: u.CompanyID, Role: u.Role}); err != nil {
		s.serverError(w, r, err)
		return
	}
	f, profileText, err := s.companyFeatures(r.Context(), u.CompanyID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var refs []string
	for _, block := range claimBlocks(&v.Insight) {
		for _, c := range *block {
			refs = append(refs, c.Sources...)
		}
	}
	if v.Sources, err = s.resolve(ctx, refs, f, u.Role); err != nil {
		s.serverError(w, r, err)
		return
	}
	addClarificationSources(v.Sources, v.AppliedContext)
	v.ContextTopics = taxonomy.FactorTitle
	current, err := currentClarifications(ctx, s.db, u, v.StoryID, newsID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v.CurrentContext = current.Facts
	if currentProfile && !v.News.IsManual && len(v.AppliedContext) == 0 && len(v.CurrentContext) == 0 &&
		(v.Feedback == nil || *v.Feedback >= 0) && (len(v.Insight.Risks) == 0 || len(v.Insight.Opportunities) == 0) {
		// The quick assessment has its own version, publication hash, company, role and snapshot checks.
		assessments, err := s.assessmentViews(ctx, u, []int64{v.StoryID})
		if err != nil {
			s.log.Warn("could not load supplementary assessment", "insight", v.ID, "err", err)
		} else {
			v.addAssessmentOutcomes(assessments[v.StoryID])
		}
	}
	if src, ok := v.Sources["feature:profile"]; ok {
		src.Text = profileText
		v.Sources[src.Ref] = src
	}
	eligibleNews := v.News.Ref
	if v.News.IsManual || v.FeedbackReason == "not_relevant" || !slices.Equal(v.AppliedContext, v.CurrentContext) {
		eligibleNews = ""
	}
	filterPaidProducts(&v.Insight, eligibleNews, v.Sources)
	for _, ref := range refs {
		if strings.HasPrefix(ref, "news:") {
			if _, ok := v.Sources[ref]; !ok {
				s.serverError(w, r, errLegacyOutput)
				return
			}
		}
	}

	// Apply the same attribution rule to archived analyses without changing the saved snapshot.
	v.Insight.BankView = slices.DeleteFunc(v.Insight.BankView, func(c mlapi.Claim) bool {
		return !datedBankPosition(c, v.Sources)
	})
	v.Trace = []traceStep{}
	if runID != nil {
		rows, err := s.db.Query(ctx, `SELECT seq, kind, coalesce(tool, ''), args, result, coalesce(error, ''), coalesce(duration_ms, 0)
			FROM agent_steps WHERE run_id = $1 ORDER BY seq, id`, *runID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		v.Trace, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (traceStep, error) {
			var t traceStep
			err := row.Scan(&t.Seq, &t.Kind, &t.Tool, &t.Args, &t.Result, &t.Error, &t.DurationMs)
			return t, err
		})
		if err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	writeJSON(w, v)
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, http.StatusBadRequest, "неверный id")
		return
	}
	var req struct {
		Question string              `json:"question"`
		History  []mlapi.ChatMessage `json:"history"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil || strings.TrimSpace(req.Question) == "" {
		httpError(w, http.StatusBadRequest, "пустой вопрос")
		return
	}
	res, err := s.answerChat(r.Context(), u, id, mlapi.ChatRequest{Question: req.Question, History: sanitizeHistory(req.History)})
	if errors.Is(err, errChatContext) {
		httpError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if errors.Is(err, errChatML) {
		httpError(w, http.StatusBadGateway, "ML-сервис не ответил, попробуйте позже")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, res)
}

// errChatML — ML не ответил на вопрос: для пользователя это не внутренняя ошибка, а повод повторить позже.
var errChatML = errors.New("ml chat failed")
var errGeneralBudget = errors.New("Дневной лимит модели исчерпан. Попробуйте позже.")
var errGeneralModel = errors.New("Модель для общего чата не настроена.")
var errChatContext = errors.New("Материал слишком объёмный для одного ответа. Текст сохранён без сокращений; выберите более короткую публикацию или подборку.")

// chatResult — проверенный ответ на вопрос по разбору.
type chatResult struct {
	RunID      int64              `json:"run_id"`
	Response   mlapi.ChatResponse `json:"response"`
	Validation Validation         `json:"validation"`
	Sources    map[string]Source  `json:"sources"`
}

// answerChat отвечает на вопрос по разбору insightID в контексте компании и роли u: запуск агента,
// проверка источников ответа и их расшифровка. Разбор другой компании или чужое ручное событие — pgx.ErrNoRows.
func (s *Server) answerChat(ctx context.Context, u User, insightID int64, req mlapi.ChatRequest) (chatResult, error) {
	var (
		payload []byte
		storyID int64
		newsID  int64
		ins     mlapi.Insight
	)
	err := s.db.QueryRow(ctx, `
		SELECT i.payload, i.story_id, coalesce(ar.news_id, 0) FROM insights i
		LEFT JOIN agent_runs ar ON ar.id = i.agent_run_id
		LEFT JOIN manual_events m ON m.story_id=i.story_id
		WHERE i.id = $1 AND i.company_id = $2 AND i.user_role = $3 AND (m.story_id IS NULL OR (m.company_id=$2 AND m.user_role=$3))`, insightID, u.CompanyID, u.Role).Scan(&payload, &storyID, &newsID)
	if err != nil {
		return chatResult{}, err
	}
	var storedModel string
	if err = s.db.QueryRow(ctx, `SELECT model FROM insights WHERE id=$1`, insightID).Scan(&storedModel); err != nil {
		return chatResult{}, err
	}
	if !production.ModelAllowed(storedModel) || unsafeStoredPayload(payload) {
		return chatResult{}, errLegacyOutput
	}
	json.Unmarshal(payload, &ins) //nolint:errcheck
	if newsID == 0 {
		err = s.db.QueryRow(ctx, `SELECT n.id FROM news n LEFT JOIN manual_events m ON m.news_id=n.id
   LEFT JOIN feed_items f ON f.news_id=n.id AND f.company_id=$2 AND f.user_role=$3
   WHERE n.story_id=$1 AND (m.story_id IS NULL OR (m.company_id=$2 AND m.user_role=$3))
   ORDER BY (f.news_id IS NOT NULL) DESC,n.published_at DESC NULLS LAST,n.id DESC LIMIT 1`, storyID, u.CompanyID, u.Role).Scan(&newsID)
		if err != nil {
			return chatResult{}, err
		}
	}
	if err = s.requireProductionNews(ctx, newsID, u); err != nil {
		return chatResult{}, err
	}
	req.Insight, req.NewsID = ins, newsID
	return s.runChat(ctx, u, &storyID, req)
}

func (s *Server) runChat(ctx context.Context, u User, storyID *int64, req mlapi.ChatRequest) (chatResult, error) {
	var res chatResult
	err := s.db.QueryRow(ctx, `INSERT INTO agent_runs (company_id, user_id, user_role, story_id, news_id, kind)
		VALUES ($1, $2, $3, $4, nullif($5::bigint, 0), 'chat') RETURNING id`, u.CompanyID, u.ID, u.Role, storyID, req.NewsID).Scan(&res.RunID)
	if err != nil {
		return chatResult{}, err
	}
	req.RunID, req.CompanyID, req.UserRole = res.RunID, u.CompanyID, u.Role
	req.Tools = mlapi.ToolsAccess{BaseURL: s.cfg.ToolsBaseURL, Token: s.runToken(res.RunID)}
	resp, err := s.ml.Chat(ctx, req)
	if err == nil && resp.ReplyKind != "" {
		if req.General && resp.ReplyKind == "clarification" && resp.Model == "" && resp.UnavailableReason == "" &&
			len(resp.Claims) == 0 && len(resp.Limitations) == 0 && strings.TrimSpace(resp.Answer) != "" {
			s.finishRun(res.RunID, nil)
			res.Response = resp
			res.Sources = map[string]Source{}
			return res, nil
		}
		err = errLegacyOutput
	}
	if err == nil && req.General && resp.UnavailableReason != "" {
		err = errLegacyOutput
		if resp.Model == "" && len(resp.Claims) == 0 && len(resp.SuggestedQuestions) == 0 {
			switch resp.UnavailableReason {
			case "budget_exhausted":
				err = errGeneralBudget
			case "model_not_configured":
				err = errGeneralModel
			}
		}
	}
	if err == nil && !production.ModelAllowed(resp.Model) {
		err = errLegacyOutput
	}
	s.finishRun(res.RunID, err)
	if err != nil {
		s.log.Error("chat", "run", res.RunID, "err", err)
		if errors.Is(err, errGeneralBudget) || errors.Is(err, errGeneralModel) {
			return chatResult{}, err
		}
		if contextCapacityMessage(err) != "" {
			return chatResult{}, errChatContext
		}
		return chatResult{}, errChatML
	}
	f, _, err := s.companyFeatures(ctx, u.CompanyID)
	if err != nil {
		return chatResult{}, err
	}
	known, err := s.chatSources(ctx, resp.Claims, f, u, req.General)
	if err != nil {
		return chatResult{}, err
	}
	if req.General {
		// A claim that cites a foreign or unknown source cannot be rescued by another valid reference.
		for i := range resp.Claims {
			if slices.ContainsFunc(resp.Claims[i].Sources, func(ref string) bool { _, ok := known[ref]; return !ok }) {
				resp.Claims[i].Sources = nil
			}
		}
	}
	check := mlapi.Insight{WhatHappened: resp.Claims}
	res.Validation = filterClaims(&check, known)
	resp.Claims = check.WhatHappened
	if req.General && res.Validation.Dropped > 0 {
		parts := make([]string, 0, len(resp.Claims)+len(resp.Limitations))
		for _, claim := range resp.Claims {
			parts = append(parts, claim.Text)
		}
		if len(parts) == 0 {
			parts = append(parts, "Недостаточно подтверждённых данных для ответа.")
		}
		parts = append(parts, resp.Limitations...)
		resp.Answer = strings.Join(parts, "\n\n")
		resp.SuggestedQuestions = []string{}
		// Validation diagnostics normally quote rejected text, which does not belong in the saved chat.
		res.Validation.Problems = []string{"Часть утверждений исключена при проверке источников."}
	}
	res.Sources = make(map[string]Source)
	for _, claim := range resp.Claims {
		for _, ref := range claim.Sources {
			res.Sources[ref] = known[ref]
		}
	}
	res.Response = resp
	return res, nil
}

func (s *Server) chatSources(ctx context.Context, claims []mlapi.Claim, f profile.Features, u User, general bool) (map[string]Source, error) {
	var refs []string
	var hasNews bool
	for _, claim := range claims {
		for _, ref := range claim.Sources {
			if general && strings.HasPrefix(ref, "news:") {
				hasNews = true
				continue
			}
			refs = append(refs, ref)
		}
	}
	known, err := s.resolve(ctx, refs, f, u.Role)
	if err != nil || !hasNews {
		return known, err
	}
	news, err := s.generalNews(ctx, u.CompanyID, u.Role)
	if err != nil {
		return nil, err
	}
	for _, item := range news {
		known[item.Ref] = Source{NewsContent: item.NewsContent, Ref: item.Ref, Kind: "news", Title: item.Title,
			Text: item.Summary, URL: item.URL, Date: item.PublishedAt.Format(time.DateOnly)}
	}
	return known, nil
}

var feedbackReasons = map[string]bool{
	"useful": true, "not_relevant": true, "wrong_facts": true, "too_generic": true, "no_bank_view": true, "other": true,
}

func (s *Server) feedback(w http.ResponseWriter, r *http.Request, u User) {
	id, ok := pathID(r)
	if !ok {
		httpError(w, http.StatusBadRequest, "неверный id")
		return
	}
	var req struct {
		Rating  *int   `json:"rating"`
		Reason  string `json:"reason"`
		Comment string `json:"comment"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil ||
		req.Rating == nil || *req.Rating < -1 || *req.Rating > 1 || (req.Reason != "" && !feedbackReasons[req.Reason]) {
		httpError(w, http.StatusBadRequest, "rating: -1, 0 или 1; reason: useful, not_relevant, wrong_facts, too_generic, no_bank_view, other")
		return
	}
	// Clearing all of this user's rows prevents an older rating from becoming active again.
	var permitted bool
	err := s.db.QueryRow(r.Context(), `
		WITH visible_insight AS (
			SELECT i.id FROM insights i WHERE i.id = $2 AND i.company_id = $6 AND i.user_role = $7 `+savedCreatedSQL("i", u)+`
		), cleared AS (
			DELETE FROM feedback fb USING visible_insight i
			WHERE $3::smallint = 0 AND fb.user_id = $1 AND fb.insight_id = i.id
		), recorded AS (
			INSERT INTO feedback (user_id, insight_id, rating, reason, comment)
			SELECT $1, i.id, $3::smallint, nullif($4, ''), nullif($5, '') FROM visible_insight i
			WHERE $3::smallint <> 0
		)
		SELECT EXISTS (SELECT 1 FROM visible_insight)`,
		u.ID, id, *req.Rating, req.Reason, truncate(req.Comment, 2000), u.CompanyID, u.Role).Scan(&permitted)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !permitted {
		httpError(w, http.StatusNotFound, "разбор не найден")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Source — расшифровка ссылки на источник для интерфейса.
type Source struct {
	mlapi.NewsContent
	Ref   string  `json:"ref"`
	Kind  string  `json:"kind"` // news, analytics, forecast, market, counterparty, feature
	Title string  `json:"title"`
	Text  string  `json:"text,omitzero"`
	URL   string  `json:"url,omitzero"`
	Date  string  `json:"date,omitzero"`
	Page  int     `json:"page,omitzero"`
	Stale bool    `json:"stale,omitzero"`
	Value float64 `json:"value,omitzero"`
}

func (s *Server) resolveSources(w http.ResponseWriter, r *http.Request, u User) {
	f, _, err := s.companyFeatures(r.Context(), u.CompanyID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	refs := strings.Split(r.URL.Query().Get("refs"), ",")
	sources, err := s.resolve(r.Context(), refs[:min(len(refs), 100)], f, u.Role)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, sources)
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// resolve расшифровывает ссылки. Несуществующие ссылки и чужие контрагенты в результат не попадают;
// другие ошибки БД возвращаются, чтобы не отбросить верные утверждения из-за сбоя.
func (s *Server) resolve(ctx context.Context, refs []string, f profile.Features, roles ...string) (map[string]Source, error) {
	role := ""
	if len(roles) > 0 {
		role = roles[0]
	}
	return resolveSourceRefs(ctx, s.db, refs, f, role)
}

func resolveSourceRefs(ctx context.Context, db rowQuerier, refs []string, f profile.Features, role string) (map[string]Source, error) {
	out := map[string]Source{}
	for _, ref := range refs {
		if _, done := out[ref]; done {
			continue
		}
		kind, id, ok := strings.Cut(ref, ":")
		if !ok || id == "" {
			continue
		}
		var (
			src Source
			err error
		)
		src.Ref = ref
		switch kind {
		case "news":
			n, e := strconv.ParseInt(id, 10, 64)
			if e != nil {
				continue
			}
			src.Kind = "news"
			var item mlapi.ToolNews
			item, err = readToolNews(ctx, db, n, run{CompanyID: f.CompanyID, Role: role})
			src.NewsContent = item.NewsContent
			src.Title, src.URL, src.Date = item.Title, item.URL, item.PublishedAt.Format(time.DateOnly)
			src.Text = newsSourceText(item)
		case "chunk":
			n, e := strconv.ParseInt(id, 10, 64)
			if e != nil {
				continue
			}
			src.Kind = "analytics"
			err = db.QueryRow(ctx, `SELECT d.title, c.content, d.published_on::text, c.page, d.stale
				FROM analytics_chunks c JOIN analytics_docs d ON d.id = c.doc_id WHERE c.id = $1`, n).
				Scan(&src.Title, &src.Text, &src.Date, &src.Page, &src.Stale)
		case "forecast":
			n, e := strconv.ParseInt(id, 10, 64)
			if e != nil {
				continue
			}
			src.Kind = "forecast"
			var indicator, period, unit string
			err = db.QueryRow(ctx, `SELECT f.indicator, f.period, f.value::float8, f.unit, d.title, d.published_on::text, f.page
				FROM bank_forecasts f JOIN analytics_docs d ON d.id = f.doc_id WHERE f.id = $1`, n).
				Scan(&indicator, &period, &src.Value, &unit, &src.Title, &src.Date, &src.Page)
			src.Text = fmt.Sprintf("%s, %s: %s", cmp.Or(taxonomy.IndicatorTitle[indicator], indicator), period, formatUnit(src.Value, unit))
		case "market":
			src.Kind = "market"
			var date string
			err = db.QueryRow(ctx, `SELECT date::text, value::float8 FROM market_data WHERE indicator = $1 AND source='cbr' ORDER BY date DESC LIMIT 1`, id).
				Scan(&date, &src.Value)
			src.Title = "Банк России: " + marketTitle(id)
			src.Date = date
			src.URL = "https://www.cbr.ru/"
		case "counterparty":
			// Только контрагенты самой компании: иначе ссылка раскрывала бы данные любой компании выгрузки.
			cp, found := findCounterparty(f, id)
			if !found {
				continue
			}
			src.Kind = "counterparty"
			src.Title = "Контрагент " + id + " по данным платежей"
			src.Text = strings.Trim(cp.OkvedName+", "+cp.Region, ", ")
		case "feature":
			src.Kind = "feature"
			src.Title, src.Text, ok = featureSource(id, f)
			if !ok {
				continue
			}
		default:
			continue
		}
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", ref, err)
		}
		out[ref] = src
	}
	return out, nil
}

func findCounterparty(f profile.Features, id string) (profile.Counterparty, bool) {
	for _, c := range slices.Concat(f.PaymentRecipients, f.PaymentSenders) {
		if c.ID == id {
			return c, true
		}
	}
	return profile.Counterparty{}, false
}

// sanitizeHistory оставляет только реплики пользователя и ассистента в разумных пределах:
// клиент не может подсунуть модели системные сообщения.
func sanitizeHistory(in []mlapi.ChatMessage) []mlapi.ChatMessage {
	const maxAssistantLen = 2000
	out := []mlapi.ChatMessage{}
	for _, m := range in[max(0, len(in)-historyForML):] {
		switch m.Role {
		case "user":
			m.Content = questionText(m.Content)
		case "assistant":
			// A short confirmation can refer to the final sentence of a long reply.
			runes := []rune(m.Content)
			if len(runes) > maxAssistantLen {
				const tail = maxAssistantLen / 2
				m.Content = string(runes[:maxAssistantLen-tail-1]) + "…" + string(runes[len(runes)-tail:])
			}
		default:
			continue
		}
		out = append(out, m)
	}
	return out
}

func featureSource(id string, f profile.Features) (string, string, bool) {
	if factor, ok := strings.CutPrefix(id, "exposure."); ok {
		for _, e := range f.Exposures {
			if e.Factor == factor {
				return "Профиль компании: " + taxonomy.FactorTitle[factor], strings.Join(e.Reasons, "; "), true
			}
		}
		return "", "", false
	}
	switch id {
	case "profile":
		return "Профиль компании", f.OkvedName, true
	case "okved":
		return "Профиль компании: вид деятельности", f.OkvedCode + " " + f.OkvedName, true
	case "fts_countries":
		return "Профиль компании: внешняя торговля", strings.Join(f.FTSCountries, ", "), len(f.FTSCountries) > 0
	case "products":
		return "Профиль компании: продукты банка", strings.Join(f.Products, ", "), true
	}
	return "", "", false
}

func marketTitle(indicator string) string {
	switch indicator {
	case "key_rate":
		return "ключевая ставка"
	case "usd_rub":
		return "официальный курс доллара"
	case "eur_rub":
		return "официальный курс евро"
	case "cny_rub":
		return "официальный курс юаня"
	}
	return indicator
}

func formatUnit(v float64, unit string) string {
	s := strings.ReplaceAll(strconv.FormatFloat(v, 'f', -1, 64), ".", ",")
	if unit == "pct" {
		return s + "%"
	}
	return s + " ₽"
}
