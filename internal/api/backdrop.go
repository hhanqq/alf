package api

import (
	"alf/internal/production"
	"encoding/json"
	"fmt"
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
// Один сюжет учитывается один раз; смешанный входит и в риски, и в возможности. Цвет описывает только события с определённым влиянием; охват передаётся отдельно.

type backdropEntry struct {
	RelationStatus    string    `json:"relation_status"`
	Uncertainty       string    `json:"uncertainty"`
	MissingConditions []string  `json:"missing_conditions"`
	StoryID           int64     `json:"story_id"`
	NewsID            int64     `json:"news_id"`
	Title             string    `json:"title"`
	PublishedAt       time.Time `json:"published_at"`
	InsightID         *int64    `json:"insight_id"`
	State             string    `json:"state"` // ready, insufficient, preparing, missing, failed, template
	Tone              string    `json:"tone"`  // risk, opportunity, mixed, unknown
	Reason            string    `json:"reason,omitzero"`
	Risks             []string  `json:"risks"`
	Opportunities     []string  `json:"opportunities"`
	AssessmentKind    string    `json:"assessment_kind,omitempty"`
	EvidenceSources   []Source  `json:"evidence_sources"`
}

type backdropView struct {
	Related            int             `json:"related"`
	NeedsClarification int             `json:"needs_clarification"`
	Unconfirmed        int             `json:"unconfirmed"`
	Unchecked          int             `json:"unchecked"`
	PeriodHours        int             `json:"period_hours"`
	From               time.Time       `json:"from"`
	To                 time.Time       `json:"to"`
	Total              int             `json:"total"`
	Assessed           int             `json:"assessed"`
	Risks              int             `json:"risks"`         // сюжетов с рисками
	Opportunities      int             `json:"opportunities"` // сюжетов с возможностями
	Unknown            int             `json:"unknown"`
	Preparing          int             `json:"preparing"`
	Failed             int             `json:"failed"`
	Tone               string          `json:"tone"`
	Label              string          `json:"label"`
	Entries            []backdropEntry `json:"entries"`
}

// templateModel — шаблонные разборы (заглушка, демо) направление влияния не оценивают.
var templateModel = regexp.MustCompile("(?i)" + production.LegacyModelPattern)

func (s *Server) backdrop(w http.ResponseWriter, r *http.Request, u User) {
	hours := queryInt(r, "hours", 24, 168)
	now := time.Now()
	if u.Mode == modeSaved && u.SavedAt != nil {
		now = *u.SavedAt
	}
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
			WHERE i.story_id = f.story_id AND i.company_id = f.company_id AND i.user_role = f.user_role AND coalesce(i.base_profile_hash,i.profile_hash) = p.profile_hash
				AND `+insightVersionSQL("5")+`
			ORDER BY i.id DESC LIMIT 1) i ON true
		WHERE f.company_id = $1 AND f.user_role = $2 AND n.published_at > $3 AND n.published_at <= $4
			AND `+production.NewsSQL("n")+savedNewsSQL("n", u)+`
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
		for _, claim := range slices.Concat(ins.WhyItMatters, ins.Risks, ins.Opportunities) {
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
		fullEntry := e
		var full mlapi.Insight
		fullReal := e.InsightID != nil && e.State == "ready" && c.model != nil && strings.TrimSpace(*c.model) != "" && !templateModel.MatchString(*c.model) && json.Unmarshal(c.payload, &full) == nil
		// An old report remains readable, but it has no v3 applicability decision.
		// A literal news+feature citation alone cannot establish applicability.
		e.RelationStatus = "unchecked"
		if fullReal {
			e.AssessmentKind = "full"
		}
		if a := quick[e.StoryID]; a != nil {
			applyQuickImpact(&e, a)
			// Reuse richer full consequences only when both grounded analyses
			// agree on a determined direction. Never erase explicit unknowns.
			if a.RelationStatus == "confirmed" && a.Tone != "unknown" && fullReal && fullEntry.RelationStatus == "confirmed" && fullEntry.Tone == a.Tone {
				e.Tone, e.Risks, e.Opportunities = fullEntry.Tone, fullEntry.Risks, fullEntry.Opportunities
				e.State, e.AssessmentKind = "ready", "full"
				refs := []string{}
				for _, claim := range slices.Concat(full.WhyItMatters, full.Risks, full.Opportunities) {
					refs = append(refs, claim.Sources...)
				}
				e.EvidenceSources = append(e.EvidenceSources, orderedEvidenceSources(refs, known)...)
			}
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
	e.RelationStatus, e.Uncertainty = a.RelationStatus, a.Uncertainty
	e.MissingConditions = append([]string{}, a.MissingConditions...)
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
	e.RelationStatus, e.Uncertainty, e.MissingConditions = "unchecked", "", []string{}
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
	if fullRelationSupported(ins, e.NewsID, known) {
		e.RelationStatus = "confirmed"
		e.Uncertainty = "evidence_unavailable"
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
		e.Uncertainty = ""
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

// summarizeBackdrop — счётчики и категория только оценённых событий; неизвестные остаются вне категории.
func summarizeBackdrop(v *backdropView) {
	v.Total = len(v.Entries)
	for _, e := range v.Entries {
		switch e.State {
		case "preparing":
			v.Preparing++
		case "failed":
			v.Failed++
		}
		switch e.RelationStatus {
		case "confirmed":
			v.Related++
			if e.Tone == "unknown" {
				v.NeedsClarification++
			} else {
				v.Assessed++
			}
			if len(e.Risks) > 0 {
				v.Risks++
			}
			if len(e.Opportunities) > 0 {
				v.Opportunities++
			}
		case "unconfirmed":
			v.Unconfirmed++
		default:
			v.Unchecked++
		}
	}
	// Keep old total/unknown fields for older clients. The business summary uses
	// only confirmed relationships, never pending/failed/unconfirmed entries.
	v.Unknown = v.Total - v.Assessed
	v.Tone = "unknown"
	switch {
	case v.Related == 0 && v.Unchecked > 0:
		v.Label = "Связь ещё не проверена"
	case v.Related == 0:
		v.Label = "Пока нет значимых событий"
	case v.Assessed == 0:
		v.Label = "Влияние уточняется"
	default:
		v.Tone = impactTone(v.Risks > 0, v.Opportunities > 0)
		v.Label = backdropLabel[v.Tone]
	}
}

// A legacy full report is usable without regeneration only when one of its
// verified inference claims explicitly links the current publication and a
// real company feature. A headline or a news-only citation cannot prove this.
func fullRelationSupported(ins mlapi.Insight, newsID int64, known map[string]Source) bool {
	return claimsSupportCompanyRelation(slices.Concat(ins.WhyItMatters, ins.Risks, ins.Opportunities), newsID, known)
}

func claimsSupportCompanyRelation(claims []mlapi.Claim, newsID int64, known map[string]Source) bool {
	if newsID <= 0 {
		return false
	}
	newsRef := fmt.Sprintf("news:%d", newsID)
	for _, claim := range claims {
		if strings.TrimSpace(claim.Text) == "" || (claim.Kind != "" && claim.Kind != mlapi.KindModel) {
			continue
		}
		ownNews, feature, valid := false, false, true
		for _, ref := range claim.Sources {
			source, ok := known[ref]
			if !ok {
				valid = false
				break
			}
			if ref == newsRef && source.Kind == "news" {
				ownNews = true
			}
			if strings.HasPrefix(ref, "feature:") && source.Kind == "feature" && strings.TrimSpace(source.Text) != "" {
				feature = true
			}
		}
		if valid && ownNews && feature {
			return true
		}
	}
	return false
}
