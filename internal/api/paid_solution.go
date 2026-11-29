package api

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"alf/contracts"
	"alf/internal/mlapi"
)

// Source text may wrap in RSS or PDF extraction. Keep punctuation and negation intact.
func proofText(text string) string { return strings.Join(strings.Fields(text), " ") }

var (
	rateEvent       = regexp.MustCompile(`(?i)(^|[^а-яё])(ставк|процентн|стоимост.{0,16}(долга|кредит))`)
	floatingLoan    = regexp.MustCompile(`(?i)плавающ[а-яё]*\s+(процентн[а-яё]*\s+)?ставк[а-яё]*|ставк[а-яё]*\s+плавающ`)
	unconfirmedLoan = regexp.MustCompile(`(?i)(^|[^а-яё])(если|нет|возможно|отсутств[а-яё]*|неизвест[а-яё]*|не подтвержд[а-яё]*|без плавающ[а-яё]*|не плавающ[а-яё]*)([^а-яё]|$)`)
)

func verifiedProduct(claim mlapi.Claim, newsRef string, known map[string]Source) bool {
	m := claim.PaidSolution
	if m == nil || contracts.PaidProductRules[m.ProductID] == "" || claim.Kind != mlapi.KindModel || len(m.Company) < 1 || len(m.Company) > 4 || m.Event.Ref != newsRef {
		return false
	}
	hasQuote := func(p mlapi.ProductProof, kind string) bool {
		src, ok := known[p.Ref]
		quote := proofText(p.Quote)
		if !ok || src.Kind != kind || !slices.Contains(claim.Sources, p.Ref) || utf8.RuneCountInString(quote) < 8 || utf8.RuneCountInString(quote) > 600 {
			return false
		}
		if strings.HasPrefix(p.Ref, "feature:clarification.") {
			return quote == proofText(src.Text)
		}
		if kind == "feature" {
			// A profile quote cannot start halfway through a negation or a condition.
			text := proofText(src.Text)
			before, after, found := strings.Cut(text, quote)
			before = strings.TrimSpace(before)
			after = strings.TrimSpace(after)
			left, _ := utf8.DecodeLastRuneInString(before)
			right, _ := utf8.DecodeRuneInString(after)
			end, _ := utf8.DecodeLastRuneInString(quote)
			return found && (before == "" || strings.ContainsRune(".!?;", left)) &&
				(after == "" || strings.ContainsRune(".!?;", end) || strings.ContainsRune(".!?;", right))
		}
		return strings.Contains(proofText(src.Text), quote) || strings.Contains(proofText(src.Title), quote)
	}
	if !hasQuote(m.Event, "news") {
		return false
	}
	var proof []string
	for _, p := range m.Company {
		if (p.Ref != "feature:profile" && !strings.HasPrefix(p.Ref, "feature:clarification.")) || !hasQuote(p, "feature") {
			return false
		}
		proof = append(proof, p.Quote)
	}
	if m.ProductID == "rate-option" {
		terms := strings.ToLower(strings.Join(proof, " "))
		return rateEvent.MatchString(m.Event.Quote) && floatingLoan.MatchString(terms) && !unconfirmedLoan.MatchString(terms) &&
			(strings.Contains(terms, "рубл") || strings.Contains(terms, "₽") || strings.Contains(terms, "rub"))
	}
	return true
}

func hasPaidProduct(ins *mlapi.Insight) bool {
	for _, block := range claimBlocks(ins) {
		if slices.ContainsFunc(*block, func(c mlapi.Claim) bool { return c.PaidSolution != nil }) {
			return true
		}
	}
	return false
}

func filterPaidProducts(ins *mlapi.Insight, newsRef string, known map[string]Source) *mlapi.Claim {
	var first *mlapi.Claim
	for _, block := range claimBlocks(ins) {
		for i := range *block {
			c := &(*block)[i]
			if c.PaidSolution == nil {
				continue
			}
			if first != nil || block == &ins.WhatHappened || block == &ins.BankView || !verifiedProduct(*c, newsRef, known) {
				c.PaidSolution = nil
				continue
			}
			first = c
		}
	}
	return first
}
