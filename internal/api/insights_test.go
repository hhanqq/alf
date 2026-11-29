package api

import (
	"slices"
	"testing"

	"alf/internal/mlapi"
	"alf/internal/profile"
)

func TestBankPositionNeedsDatedBankSourcesOnly(t *testing.T) {
	known := map[string]Source{
		"forecast:1": {Date: "2026-09-11"}, "chunk:2": {}, "feature:products": {},
	}
	position := mlapi.Claim{Kind: mlapi.KindAnalytics, Text: "Банк ожидает паузу.", Sources: []string{"forecast:1"}}
	ins := mlapi.Insight{BankView: []mlapi.Claim{
		position,
		{Kind: mlapi.KindAnalytics, Text: "Расходы вашей компании вырастут.", Sources: []string{"forecast:1", "feature:products"}},
		{Kind: mlapi.KindModel, Text: "Сценарий сервиса.", Sources: []string{"forecast:1"}},
		{Kind: mlapi.KindAnalytics, Text: "Оценка без даты.", Sources: []string{"chunk:2"}},
		{Kind: mlapi.KindAnalytics, Text: "Неизвестный источник.", Sources: []string{"forecast:1", "chunk:9"}},
	}}
	v := filterClaims(&ins, known)
	if v.Dropped != 4 || len(ins.BankView) != 1 || ins.BankView[0].Text != position.Text {
		t.Fatalf("bank_view=%+v validation=%+v", ins.BankView, v)
	}
}

func TestFilterClaims(t *testing.T) {
	known := map[string]Source{"news:1": {}, "chunk:5": {Date: "2026-09-11"}, "feature:exposure.key_rate": {}, "market:key_rate": {}}
	ins := mlapi.Insight{
		WhatHappened: []mlapi.Claim{
			{Text: "ставка 14%", Kind: mlapi.KindFact, Sources: []string{"news:1", "market:key_rate"}},
			{Text: "выдуманный факт", Kind: mlapi.KindFact, Sources: []string{"news:999"}},
			{Text: "факт без новости", Kind: mlapi.KindFact, Sources: []string{"feature:exposure.key_rate"}},
		},
		BankView: []mlapi.Claim{
			{Text: "банк ждёт паузу", Kind: mlapi.KindAnalytics, Sources: []string{"chunk:5"}},
			{Text: "позиция банка без материала", Kind: mlapi.KindAnalytics, Sources: []string{"news:1"}},
		},
		WhyItMatters: []mlapi.Claim{
			{Text: "у вас кредиты", Kind: mlapi.KindModel, Sources: []string{"feature:exposure.key_rate", "news:404"}},
			{Text: "без источников", Kind: mlapi.KindModel},
			{Text: "странный тип", Kind: "rumor", Sources: []string{"news:1"}},
		},
		// Риск и возможность — механизм «событие → признак компании» (ML-3): нужны обе ссылки.
		Risks: []mlapi.Claim{
			{Text: "ставка по кредитам вырастет", Kind: mlapi.KindModel, Sources: []string{"news:1", "feature:exposure.key_rate"}},
			{Text: "общий тезис без компании", Kind: mlapi.KindModel, Sources: []string{"news:1"}},
		},
		Opportunities: []mlapi.Claim{
			{Text: "без события", Kind: mlapi.KindModel, Sources: []string{"feature:exposure.key_rate"}},
		},
	}

	v := filterClaims(&ins, known)

	if v.Claims != 11 || v.Dropped != 6 || len(v.Problems) != 6 {
		t.Errorf("validation = %+v", v)
	}
	// Факт со ссылкой только на профиль — вывод модели, как в ML (ml/app/claims.py), а не отброшенное утверждение.
	if len(ins.WhatHappened) != 2 || ins.WhatHappened[0].Text != "ставка 14%" || ins.WhatHappened[1].Kind != mlapi.KindModel {
		t.Errorf("what happened = %+v", ins.WhatHappened)
	}
	if len(ins.Risks) != 1 || ins.Risks[0].Text != "ставка по кредитам вырастет" || len(ins.Opportunities) != 0 {
		t.Errorf("risks = %+v, opportunities = %+v", ins.Risks, ins.Opportunities)
	}
	if len(ins.BankView) != 1 || ins.BankView[0].Text != "банк ждёт паузу" {
		t.Errorf("bank view = %+v", ins.BankView)
	}
	if len(ins.WhyItMatters) != 1 || !slices.Equal(ins.WhyItMatters[0].Sources, []string{"feature:exposure.key_rate"}) {
		t.Errorf("unknown source must be removed from claim: %+v", ins.WhyItMatters)
	}
}

func TestFeatureSource(t *testing.T) {
	f := profile.Features{
		OkvedCode: "46.71", OkvedName: "Торговля топливом",
		Exposures: []profile.Exposure{{Factor: "key_rate", Weight: 1, Reasons: []string{"есть кредиты"}}},
	}
	if _, text, ok := featureSource("exposure.key_rate", f); !ok || text != "есть кредиты" {
		t.Errorf("exposure: %q %v", text, ok)
	}
	if _, _, ok := featureSource("exposure.fx", f); ok {
		t.Error("exposure the company does not have must not resolve")
	}
	if _, _, ok := featureSource("fts_countries", f); ok {
		t.Error("empty FTS countries must not resolve")
	}
}

func TestSignVerify(t *testing.T) {
	s := &Server{cfg: Config{Secret: "test"}}
	token := s.runToken(42)
	if v, ok := s.verify(purposeTool, token); !ok || v != "run:42" {
		t.Errorf("verify(%q) = %q, %v", token, v, ok)
	}
	if _, ok := s.verify(purposeTool, "run:43."+token[len("run:42."):]); ok {
		t.Error("tampered token accepted")
	}
	other := &Server{cfg: Config{Secret: "other"}}
	if _, ok := other.verify(purposeTool, token); ok {
		t.Error("token signed with another secret accepted")
	}

	// Подписи разных назначений не взаимозаменяемы.
	if _, ok := s.verify(purposeSession, token); ok {
		t.Error("run token accepted as session")
	}
	if _, ok := s.verify(purposeTool, s.seal(purposeSession, "run:42")); ok {
		t.Error("session signature accepted as run token")
	}
	session := s.seal(purposeSession, "first.last")
	if v, ok := s.verify(purposeSession, session); !ok || v != "first.last" {
		t.Errorf("session with dot in login: %q, %v", v, ok)
	}
	if _, ok := s.verify(purposeSession, "no-signature"); ok {
		t.Error("token without signature accepted")
	}
}
