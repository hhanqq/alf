package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"alf/internal/production"
	"github.com/jackc/pgx/v5"
)

const legacyUnavailable = "Сохранённый ответ содержит тестовые или неподтверждённые данные и недоступен. Новый ответ можно получить в режиме живых источников."

var errLegacyOutput = errors.New("test model output is unavailable")

func unsafeStoredPayload(raw []byte) bool {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	var visit func(any) bool
	visit = func(value any) bool {
		switch x := value.(type) {
		case map[string]any:
			for key, value := range x {
				if text, ok := value.(string); ok {
					switch key {
					case "model", "prompt_version":
						if strings.TrimSpace(text) != "" && !production.ModelAllowed(text) {
							return true
						}
					case "source_id":
						if text == "demo" {
							return true
						}
					case "url":
						if strings.HasPrefix(strings.ToLower(text), "demo:") {
							return true
						}
					}
				}
				if visit(value) {
					return true
				}
			}
		case []any:
			for _, value := range x {
				if visit(value) {
					return true
				}
			}
		}
		return false
	}
	return visit(value)
}

func redactLegacyMessage(m *messageView) {
	if m.Author == "assistant" && unsafeStoredPayload(m.Answer) {
		m.Text = legacyUnavailable
		m.Status = "error"
		m.Answer = nil
	}
}

func (s *Server) guardConversation(ctx context.Context, u User, v *conversationView) error {
	if v.General {
		return nil
	}
	var synthetic, legacy, badSource bool
	err := s.db.QueryRow(ctx, `SELECT
 EXISTS(SELECT 1 FROM news n WHERE n.story_id=$1) AND NOT EXISTS(SELECT 1 FROM news n WHERE n.story_id=$1 AND `+production.NewsSQL("n")+`),
 EXISTS(SELECT 1 FROM insights i WHERE i.id=$2 AND NOT `+production.ModelSQL("i.model")+`),
 EXISTS(SELECT 1 FROM insights i JOIN agent_runs ar ON ar.id=i.agent_run_id JOIN news n ON n.id=ar.news_id WHERE i.id=$2 AND NOT `+production.NewsSQL("n")+`)`, v.StoryID, v.InsightID).Scan(&synthetic, &legacy, &badSource)
	if err != nil {
		return err
	}
	if synthetic || legacy || badSource {
		v.Unavailable = true
		v.InsightID = nil
		v.LastMessage = legacyUnavailable
	}
	if synthetic {
		v.StoryID = nil
		v.StoryTitle = ""
		v.Title = "Недоступный тестовый материал"
	}
	return nil
}

func cachedInsightContentSQL(s *Server, alias string, u User) string {
	if u.Mode == modeSaved {
		return ""
	}
	return s.insightContentSQL(alias)
}

func savedReadyOrder(u User) string {
	if u.Mode != modeSaved {
		return ""
	}
	return `CASE WHEN EXISTS(SELECT 1 FROM insights si JOIN company_profiles sp ON sp.company_id=si.company_id AND sp.profile_hash=coalesce(si.base_profile_hash,si.profile_hash)
 WHERE si.story_id=f.story_id AND si.company_id=f.company_id AND si.user_role=f.user_role AND ` + production.ModelSQL("si.model") + savedCreatedSQL("si", u) + `) THEN 0 ELSE 1 END, `
}

// The selected news ID is checked before any generation, including crafted feed rows.
func (s *Server) requireProductionNews(ctx context.Context, id int64, u User) error {
	_, err := s.toolNews(ctx, id, actorForUser(u))
	if errors.Is(err, pgx.ErrNoRows) {
		return pgx.ErrNoRows
	}
	return err
}
