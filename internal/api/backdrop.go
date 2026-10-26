package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
)

// Новостной фон — сводка направления возможного влияния событий подборки компании и роли за период.
// Считается по готовым полным или предварительным оценкам с источниками:
// тон заголовка и балл релевантности направление влияния не задают.
// Один сюжет учитывается один раз; смешанный входит и в риски, и в возможности. Неполная оценка не даёт цвета.

type backdropEntry struct {
	StoryID         int64     `json:"story_id"`
	NewsID          int64     `json:"news_id"`
	Title           string    `json:"title"`
	PublishedAt     time.Time `json:"published_at"`
	InsightID       *int64    `json:"insight_id"`
	State           string    `json:"state"` // ready, insufficient, preparing, missing, failed, template
	Tone            string    `json:"tone"`  // risk, opportunity, mixed, unknown
	Reason          string    `json:"reason,omitzero"`
	Risks           []string  `json:"risks"`
	Opportunities   []string  `json:"opportunities"`
	AssessmentKind  string    `json:"assessment_kind,omitempty"`
	EvidenceSources []Source  `json:"evidence_sources"`
}

type backdropView struct {
	PeriodHours   int             `json:"period_hours"`
	From          time.Time       `json:"from"`
	To            time.Time       `json:"to"`
	Total         int             `json:"total"`
	Assessed      int             `json:"assessed"`
	Risks         int             `json:"risks"`         // сюжетов с рисками
	Opportunities int             `json:"opportunities"` // сюжетов с возможностями
	Unknown       int             `json:"unknown"`
	Preparing     int             `json:"preparing"`
	Failed        int             `json:"failed"`
	Tone          string          `json:"tone"`
	Label         string          `json:"label"`
	Entries       []backdropEntry `json:"entries"`
}

// templateModel — шаблонные разборы (заглушка, демо) направление влияния не оценивают.
var templateModel = regexp.MustCompile(`(?i)stub|mock|demo|fallback`)

func (s *Server) backdrop(w http.ResponseWriter, r *http.Request, u User) {
	hours := queryInt(r, "hours", 24, 168)
	now := time.Now()
	v := backdropView{PeriodHours: hours, From: now.Add(-time.Duration(hours) * time.Hour), To: now, Entries: []backdropEntry{}}
	// Только публикации с датой в периоде: ручные, будущие и без даты публикации в срез не входят.
	rows, err := s.db.Query(r.Context(), `
		SELECT f.story_id, n.id, n.title, n.published_at, i.id, i.model, i.payload,
			(SELECT ar.status FROM agent_runs ar WHERE ar.company_id = f.company_id AND ar.user_role = f.user_role
			 AND ar.story_id = f.story_id AND ar.kind = 'insight' ORDER BY ar.id DESC LIMIT 1)
		FROM feed_items f
		JOIN news n ON n.id = f.news_id
		JOIN company_profiles p ON p.company_id = f.company_id
		LEFT JOIN LATERAL (
			SELECT i.id, i.model, i.payload FROM insights i
			WHERE i.story_id = f.story_id AND i.company_id = f.company_id AND i.user_role = f.user_role AND i.profile_hash = p.profile_hash
				AND `+insightVersionSQL("5")+`
			ORDER BY i.id DESC LIMIT 1) i ON true
		WHERE f.company_id = $1 AND f.user_role = $2 AND n.published_at > $3 AND n.published_at <= $4
			AND n.source_id <> 'demo'
			AND NOT EXISTS (SELECT 1 FROM manual_events m WHERE m.story_id = f.story_id)
		ORDER BY n.published_at DESC`, u.CompanyID, u.Role, v.From, v.To, s.insightVersions(r.Context()))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	type candidate struct {
		entry     backdropEntry
		model     *string
		payload   []byte
		runStatus *string
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
		var c candidate
		e := &c.entry
		err := row.Scan(&e.StoryID, &e.NewsID, &e.Title, &e.PublishedAt, &e.InsightID, &c.model, &c.payload, &c.runStatus)
		return c, err
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Те же реальные основания, которые getInsight отдаёт клиенту в sources.
	// Непустой массив выдуманных ref не подтверждает вывод. Разрешаем уникальные
	// ссылки один раз для всего среза, с ограничениями текущей компании и роли.
	refs := []string{}
	for _, c := range candidates {
		var ins mlapi.Insight
		if c.entry.InsightID == nil || json.Unmarshal(c.payload, &ins) != nil {
			continue
		}
		for _, claim := range slices.Concat(ins.Risks, ins.Opportunities) {
			if strings.TrimSpace(claim.Text) != "" {
				refs = append(refs, claim.Sources...)
			}
		}
	}
	known := map[string]Source{}
	if len(refs) > 0 {
		features, _, err := s.companyFeatures(r.Context(), u.CompanyID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		slices.Sort(refs)
		known, err = s.resolve(r.Context(), slices.Compact(refs), features, u.Role)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	ids := make([]int64, 0, len(candidates))
	for _, c := range candidates {
		ids = append(ids, c.entry.StoryID)
	}
	quick, err := s.assessmentViews(r.Context(), u, ids)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, c := range candidates {
		e := c.entry
		assessImpact(&e, c.model, c.payload, c.runStatus, known)
		e.EvidenceSources = []Source{}
		var full mlapi.Insight
		fullReal := e.InsightID != nil && e.State == "ready" && c.model != nil &&
			strings.TrimSpace(*c.model) != "" && !templateModel.MatchString(*c.model) && json.Unmarshal(c.payload, &full) == nil
		if fullReal {
			e.AssessmentKind = "full"
			refs := []string{}
			for _, claim := range slices.Concat(full.Risks, full.Opportunities) {
				refs = append(refs, claim.Sources...)
			}
			e.EvidenceSources = orderedEvidenceSources(refs, known)
		} else if a := quick[e.StoryID]; a != nil {
			applyQuickImpact(&e, a)
		}
		v.Entries = append(v.Entries, e)
	}
	summarizeBackdrop(&v)
	writeJSON(w, v)
}

func orderedEvidenceSources(refs []string, known map[string]Source) []Source {
	refs = slices.Clone(refs)
	slices.Sort(refs)
	out := []Source{}
	for _, ref := range slices.Compact(refs) {
		if source, ok := known[ref]; ok {
			out = append(out, source)
		}
	}
	return out
}

// Preliminary impact has its own evidence and never masquerades as a full insight.
func applyQuickImpact(e *backdropEntry, a *assessmentView) {
	e.AssessmentKind, e.State, e.Tone, e.Reason = "quick", "ready", a.Tone, a.Reason
	e.Risks, e.Opportunities = []string{}, []string{}
	refs := []string{}
	for ref := range a.Sources {
		refs = append(refs, ref)
	}
	for _, claim := range a.Risks {
		e.Risks = append(e.Risks, claim.Text)
		refs = append(refs, claim.Sources...)
	}
	for _, claim := range a.Opportunities {
		e.Opportunities = append(e.Opportunities, claim.Text)
		refs = append(refs, claim.Sources...)
	}
	e.EvidenceSources = orderedEvidenceSources(refs, a.Sources)
	if a.Tone == "unknown" {
		e.State = "insufficient"
	}
}

// assessImpact — направление влияния одного сюжета по его разбору. Нет разбора, шаблонный разбор, пустые риски
// и возможности или утверждение без источника — «без оценки» с причиной, а не нейтральное событие.
func assessImpact(e *backdropEntry, model *string, payload []byte, runStatus *string, known map[string]Source) {
	e.Tone, e.Risks, e.Opportunities = "unknown", []string{}, []string{}
	running := runStatus != nil && *runStatus == "running"
	switch {
	case e.InsightID == nil && running:
		e.State, e.Reason = "preparing", "Разбор готовится."
		return
	case e.InsightID == nil && runStatus != nil && (*runStatus == "failed" || *runStatus == "cancelled"):
		e.State, e.Reason = "failed", "Не удалось подготовить разбор. Откройте событие, чтобы повторить."
		return
	case e.InsightID == nil:
		e.State, e.Reason = "missing", "Влияние ещё не оценено: разбор для компании не готовился."
		return
	}
	var ins mlapi.Insight
	readErr := json.Unmarshal(payload, &ins)
	if model != nil && templateModel.MatchString(*model) || readErr == nil && templateModel.MatchString(ins.Model) {
		e.State, e.Reason = "template", "Разбор собран по шаблону, без языковой модели: направление влияния не оценивается."
		return
	}
	e.State = "ready"
	if readErr != nil {
		e.Reason = "Разбор не прочитан."
		return
	}
	if (model == nil || strings.TrimSpace(*model) == "") && strings.TrimSpace(ins.Model) == "" {
		e.Reason = "Не удалось определить модель разбора: направление влияния не оценивается."
		return
	}
	texts := func(claims []mlapi.Claim) ([]string, bool) {
		out := []string{}
		for _, c := range claims {
			if strings.TrimSpace(c.Text) == "" {
				continue
			}
			if len(c.Sources) == 0 {
				return nil, false
			}
			for _, ref := range c.Sources {
				if _, exists := known[ref]; !exists {
					return nil, false
				}
			}
			out = append(out, c.Text)
		}
		return out, true
	}
	risks, okR := texts(ins.Risks)
	opps, okO := texts(ins.Opportunities)
	switch {
	case !okR || !okO:
		e.Reason = "Для части выводов недоступны источники: направление влияния не показывается."
	case len(risks) == 0 && len(opps) == 0:
		e.Reason = "В разборе не выделены риски или возможности. Это не означает, что событие нейтрально."
	default:
		e.Risks, e.Opportunities = risks, opps
		e.Tone = impactTone(len(risks) > 0, len(opps) > 0)
	}
}

// impactTone — направление влияния по наличию рисков и возможностей: mixed, risk, opportunity или unknown.
func impactTone(hasRisks, hasOpps bool) string {
	switch {
	case hasRisks && hasOpps:
		return "mixed"
	case hasRisks:
		return "risk"
	case hasOpps:
		return "opportunity"
	}
	return "unknown"
}

// backdropLabel — подпись фона по его направлению влияния.
var backdropLabel = map[string]string{
	"mixed":       "Смешанный фон",
	"risk":        "Есть риски",
	"opportunity": "Есть возможности",
	"unknown":     "Нужна оценка",
}

// summarizeBackdrop — счётчики и категория. Цвет только при полностью оценённом срезе.
func summarizeBackdrop(v *backdropView) {
	v.Total = len(v.Entries)
	for _, e := range v.Entries {
		if len(e.Risks) > 0 {
			v.Risks++
		}
		if len(e.Opportunities) > 0 {
			v.Opportunities++
		}
		if e.Tone == "unknown" {
			v.Unknown++
		} else {
			v.Assessed++
		}
		switch e.State {
		case "preparing":
			v.Preparing++
		case "failed":
			v.Failed++
		}
	}
	v.Tone = "unknown"
	switch {
	case v.Total == 0:
		v.Label = "Пока нет событий"
	case v.Assessed == 0:
		v.Label = "Нужна оценка"
	case v.Unknown > 0:
		v.Label = "Оценка неполная"
	default:
		v.Tone = impactTone(v.Risks > 0, v.Opportunities > 0)
		v.Label = backdropLabel[v.Tone]
	}
	if v.Unknown > 0 && !slices.ContainsFunc(v.Entries, func(e backdropEntry) bool { return e.State != "ready" && e.State != "insufficient" }) {
		v.Label = "Недостаточно данных"
	}
}
