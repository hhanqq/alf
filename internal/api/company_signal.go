package api

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"alf/internal/mlapi"
)

// A nil signal means the story has no publishable company conclusion or check.
type companySignal struct {
	Risk         string              `json:"risk,omitempty"`
	Opportunity  string              `json:"opportunity,omitempty"`
	Conclusion   string              `json:"conclusion,omitempty"`
	Conditions   []string            `json:"conditions,omitempty"`
	Checks       []string            `json:"checks,omitempty"`
	Publications []signalPublication `json:"publications,omitempty"`
}

type signalPublication struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Older insights mix source diagnostics and business conditions in limitations.
// A coverage message is never itself a conclusion, condition or next step.
var sourceDiagnostic = regexp.MustCompile(`(?i)` +
	`полнота .{0,35}текста|текст публикации усеч[её]н|выделить текст статьи|` +
	`полн(?:ый|ому|ого) текст.{0,40}(?:не |недоступ|огранич)|(?:загруз|получ|доступ).{0,30}полн(?:ого|ому) текст|` +
	`использован (?:доступный|сохран[её]нный) материал|выводы ограничены прочитанной частью|только (?:по )?(?:заголов|часть текста|фрагмент|анонс)|(?:кратк|доступн).{0,12}фрагмент публикации|` +
	`связанные публикации найдены по смысловой близости|(?:нет|недостаточно) (?:подходящих )?материалов банка|` +
	`^недостаточно (?:данных|информации|сведений)[.! ]*$`)

// Legacy analyses can put a decisive unknown in another field than the effect.
// In that case an unconditional claim cannot stand alone as the company result.
var unknownCompanyFact = regexp.MustCompile(`(?i)не знаем|неизвест|не (?:указан|раскрыт|известн|подтвержд[её]н)|нет данных о|не располагаем данными`)
var legacyCheck = regexp.MustCompile(`(?i)^(?:провер(?:ьте|ить)|свер(?:ьте|ить)|уточн(?:ите|ить)|выясн(?:ите|ить)) `)
var sourceClauseBoundary = regexp.MustCompile(`[.;]\s+|\n+`)
var companyContextTerm = regexp.MustCompile(`(?i)компани|договор|контракт|кредит|ставк|задолжен|закуп|плат[её]ж|расч[её]т|валют|контрагент`)
var conditionalEffect = regexp.MustCompile(`(?i)если|при условии|только при |в случае |при наличии |зависит от`)

// The profile lists trading partners, but does not establish settlement currencies.
// Some older reports explicitly label their own currency attribution as a hypothesis.
func speculativeCurrency(text string) bool {
	text = strings.ToLower(text)
	return strings.Contains(text, "валют") && strings.Contains(text, "гипотез") &&
		(strings.Contains(text, "расчёт") || strings.Contains(text, "расчет") || strings.Contains(text, "фтс") || strings.Contains(text, "по странам"))
}

func cardText(text string) string {
	text = strings.TrimSpace(text)
	if sourceDiagnostic.MatchString(text) || speculativeCurrency(text) {
		return ""
	}
	return text
}

func cardConditions(texts []string) []string {
	var result []string
	for _, text := range texts {
		if text = cardText(text); text != "" && !slices.Contains(result, text) {
			result = append(result, text)
		}
	}
	return result
}

// When a legacy sentence inseparably mixes a service warning and a business
// qualification, abstain instead of manufacturing an unconditional effect.
func legacyConditions(notes []string) ([]string, bool) {
	var conditions []string
	for _, note := range notes {
		if !sourceDiagnostic.MatchString(note) {
			conditions = append(conditions, note)
			continue
		}
		if _, body, ok := strings.Cut(note, "»: "); ok {
			note = body
		}
		for _, clause := range sourceClauseBoundary.Split(note, -1) {
			if conditionalEffect.MatchString(clause) || companyContextTerm.MatchString(clause) {
				if sourceDiagnostic.MatchString(clause) {
					return nil, false
				}
				conditions = append(conditions, clause)
			}
		}
	}
	return cardConditions(conditions), true
}

func (s *Server) prepareFeedSignals(ctx context.Context, u User, page []feedCandidate) error {
	ids := make([]int64, 0, len(page))
	for _, c := range page {
		ids = append(ids, c.StoryID)
	}
	quick, err := s.assessmentViews(ctx, u, ids)
	if err != nil {
		return err
	}

	var refs []string
	for i := range page {
		c := &page[i]
		if len(c.confirmedFacts) == 0 {
			c.Assessment = quick[c.StoryID]
		}
		if c.full != nil && (c.Assessment == nil || hasPaidProduct(c.full)) {
			for _, claims := range [][]mlapi.Claim{c.full.WhyItMatters, c.full.Risks, c.full.Opportunities, c.full.Actions} {
				for _, claim := range claims {
					refs = append(refs, claim.Sources...)
				}
			}
		}
	}
	var known map[string]Source
	if len(refs) > 0 {
		features, profileText, err := s.companyFeatures(ctx, u.CompanyID)
		if err != nil {
			return err
		}
		slices.Sort(refs)
		known, err = s.resolve(ctx, slices.Compact(refs), features, u.Role)
		if err != nil {
			return err
		}
		if src, ok := known["feature:profile"]; ok {
			src.Text = profileText
			known[src.Ref] = src
		}
	}
	for i := range page {
		sources := known
		if len(page[i].confirmedFacts) > 0 {
			sources = make(map[string]Source, len(known)+len(page[i].confirmedFacts))
			maps.Copy(sources, known)
			addClarificationSources(sources, page[i].confirmedFacts)
		}
		c := &page[i]
		c.Signal = c.companySignal(sources)
		if c.Signal == nil || c.IsManual || c.full == nil || !hasPaidProduct(c.full) {
			continue
		}
		if q := c.Assessment; q != nil && (q.RelationStatus != "confirmed" || q.Uncertainty != "") {
			continue
		}
		claim := filterPaidProducts(c.full, fmt.Sprintf("news:%d", c.NewsID), sources)
		if claim == nil {
			continue
		}
		current, err := currentClarifications(ctx, s.db, u, c.StoryID, c.NewsID)
		if err != nil {
			return err
		}
		if !slices.Equal(c.confirmedFacts, current.Facts) {
			continue
		}
		var rejected bool
		if err := s.db.QueryRow(ctx, `SELECT coalesce((SELECT reason='not_relevant' FROM feedback WHERE insight_id=$1 AND user_id=$2 ORDER BY id DESC LIMIT 1),false)`, c.InsightID, u.ID).Scan(&rejected); err != nil {
			return err
		}
		if !rejected {
			c.ProductClaim = claim
		}
	}
	return nil
}

func (c feedCandidate) companySignal(known map[string]Source) *companySignal {
	var result companySignal
	// A current, validated applicability decision takes precedence over an older analysis.
	if slices.ContainsFunc(c.Relevance.Unknowns, speculativeCurrency) {
		return nil
	}
	if c.full != nil && slices.ContainsFunc(c.full.Limitations, speculativeCurrency) {
		// Dropping just the qualifier could turn a hypothetical effect into a fact.
		return nil
	}
	if q := c.Assessment; q != nil {
		if q.RelationStatus != "confirmed" || speculativeCurrency(q.Reason) || slices.ContainsFunc(q.MissingConditions, speculativeCurrency) {
			return nil
		}
		if q.Uncertainty == "conditions_unknown" {
			result.Checks = cardConditions(q.MissingConditions)
			if len(result.Checks) == 0 {
				return nil
			}
			if len(q.RelationBasis) != 1 || speculativeCurrency(q.RelationBasis[0].Text) {
				return nil
			}
			result.Conclusion = cardText(q.RelationBasis[0].Text)
			return &result
		}
		if q.Tone == "unknown" {
			return nil
		}
		if len(q.Risks) > 0 {
			result.Risk = cardText(q.Risks[0].Text)
		}
		if len(q.Opportunities) > 0 {
			result.Opportunity = cardText(q.Opportunities[0].Text)
		}
		if result.Risk == "" && result.Opportunity == "" {
			return nil
		}
	} else {
		if c.full == nil {
			return nil
		}
		if !fullRelationSupported(*c.full, c.NewsID, known) {
			// Older reports may only contain a cited, actionable company check.
			for _, action := range c.full.Actions {
				if text := cardText(action.Text); legacyCheck.MatchString(text) && claimsSupportCompanyRelation([]mlapi.Claim{action}, c.NewsID, known) {
					result.Checks = []string{text}
					return &result
				}
			}
			return nil
		}
		result.Risk = result.firstClaim(c.full.Risks, known)
		result.Opportunity = result.firstClaim(c.full.Opportunities, known)
		if result.Risk == "" && result.Opportunity == "" {
			result.Conclusion = result.firstClaim(c.full.WhyItMatters, known)
			if result.Conclusion == "" {
				return nil
			}
		}
		if check := result.firstClaim(c.full.Actions, known); check != "" {
			result.Checks = []string{check}
		}
	}
	if c.full != nil {
		var usable bool
		result.Conditions, usable = legacyConditions(c.full.Limitations)
		if !usable {
			return nil
		}
	}
	if c.Relevance.Link == mlapi.LinkConditional || c.Relevance.Link == mlapi.LinkDirect {
		result.Conditions = cardConditions(slices.Concat(result.Conditions, c.Relevance.Unknowns))
	}
	if slices.ContainsFunc(result.Conditions, unknownCompanyFact.MatchString) {
		// A standalone explicit condition already states when the effect applies.
		for _, claim := range []*string{&result.Risk, &result.Opportunity, &result.Conclusion} {
			if *claim != "" && !conditionalEffect.MatchString(*claim) {
				*claim = ""
			}
		}
		if result.Risk == "" && result.Opportunity == "" && result.Conclusion == "" {
			// A statement of ignorance alone is not a next step. Only a bounded
			// contract detail or an independently sourced action can stand alone.
			for _, condition := range result.Conditions {
				detail, ok := strings.CutPrefix(condition, "Неизвестны ")
				if ok && companyContextTerm.MatchString(detail) && !strings.ContainsAny(detail, "—;") {
					result.Checks = cardConditions(append(result.Checks, detail))
				}
			}
			if len(result.Checks) == 0 {
				return nil
			}
			result.Conditions = nil
		}
	}
	return &result
}

func (signal *companySignal) firstClaim(claims []mlapi.Claim, known map[string]Source) string {
	for _, claim := range claims {
		text := cardText(claim.Text)
		missingSource := slices.ContainsFunc(claim.Sources, func(ref string) bool {
			_, ok := known[ref]
			return !ok
		})
		if text == "" || len(claim.Sources) == 0 || missingSource {
			continue
		}
		for _, ref := range claim.Sources {
			src := known[ref]
			if src.Kind == "news" && src.URL != "" {
				pub := signalPublication{src.Title, src.URL}
				if !slices.Contains(signal.Publications, pub) {
					signal.Publications = append(signal.Publications, pub)
				}
			}
		}
		return text
	}
	return ""
}
