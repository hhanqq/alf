package mlapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Client — клиент ML-сервиса для backend.
type Client struct {
	url      string
	http     *http.Client
	timeouts Timeouts
}

// Timeouts — сколько backend ждёт ответа ML. Значения по умолчанию рассчитаны на худший случай:
// при первом запуске ML на CPU считает эмбеддинги всех профилей до ответа на /v1/rank, а агент разбора
// делает несколько вызовов LLM, каждый с запасной моделью.
type Timeouts struct {
	Rank, Insight, Chat, Research time.Duration
}

func DefaultTimeouts() Timeouts {
	return Timeouts{Rank: 15 * time.Minute, Insight: 10 * time.Minute, Chat: 3 * time.Minute, Research: 3 * time.Minute}
}

// TimeoutsFromEnv читает ML_RANK_TIMEOUT, ML_INSIGHT_TIMEOUT, ML_CHAT_TIMEOUT в формате time.ParseDuration
// (15m, 600s). Пустое или неверное значение — значение по умолчанию; неверные перечисляются в ошибке.
func TimeoutsFromEnv() (Timeouts, error) {
	t := DefaultTimeouts()
	var bad []string
	for name, dst := range map[string]*time.Duration{
		"ML_RANK_TIMEOUT": &t.Rank, "ML_INSIGHT_TIMEOUT": &t.Insight, "ML_CHAT_TIMEOUT": &t.Chat,
	} {
		v := os.Getenv(name)
		if v == "" {
			continue
		}
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			bad = append(bad, fmt.Sprintf("%s=%q", name, v))
			continue
		}
		*dst = d
	}
	if len(bad) > 0 {
		return t, fmt.Errorf("неверный таймаут ML, взято значение по умолчанию: %s", strings.Join(bad, ", "))
	}
	return t, nil
}

func NewClient(url string, configured ...Timeouts) *Client {
	t := DefaultTimeouts()
	if len(configured) > 0 {
		t = configured[0]
		if t.Research == 0 {
			t.Research = DefaultTimeouts().Research
		}
	}
	// Таймаут задаёт контекст запроса, а не http.Client: агент отдаёт SSE-поток, и его нельзя обрывать по общему лимиту.
	return &Client{url: strings.TrimSuffix(url, "/"), http: &http.Client{}, timeouts: t}
}

// Rank отправляет пачку новостей на разметку и ранжирование. Пачка до 32 новостей; разметка LLM может занять время.
func (c *Client) Rank(ctx context.Context, req RankRequest) (RankResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeouts.Rank)
	defer cancel()
	var out RankResponse
	err := c.postJSON(ctx, "/v1/rank", req, &out)
	return out, err
}

func (c *Client) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeouts.Chat)
	defer cancel()
	var out ChatResponse
	err := c.postJSON(ctx, "/v1/chat", req, &out)
	return out, err
}

// ErrContextExceeded означает, что материал или запрос не поместился в контекст ML.
var ErrContextExceeded = errors.New("context_exceeded")

// Insight запускает агента и читает SSE-поток: шаги передаются в onStep, готовые блоки —
// необязательным onSection сразу при получении, итог — результатом. Старый ML без section совместим.
func (c *Client) Insight(ctx context.Context, req InsightRequest, onStep func(Step), onSection ...func(InsightSection)) (Insight, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeouts.Insight)
	defer cancel()
	resp, err := c.post(ctx, "/v1/insight", req)
	if err != nil {
		return Insight{}, err
	}
	defer resp.Body.Close()

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	var event, data string
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			data += strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		case line == "":
			switch event {
			case "step":
				var s Step
				if err := json.Unmarshal([]byte(data), &s); err == nil && onStep != nil {
					onStep(s)
				}
			case "section":
				var section InsightSection
				if err := json.Unmarshal([]byte(data), &section); err == nil {
					for _, callback := range onSection {
						if callback != nil {
							callback(section)
						}
					}
				}
			case "insight":
				var ins Insight
				if err := json.Unmarshal([]byte(data), &ins); err != nil {
					return Insight{}, fmt.Errorf("ml insight: decode: %w", err)
				}
				return ins, nil
			case "error":
				var e struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				}
				json.Unmarshal([]byte(data), &e) //nolint:errcheck
				if e.Code == "context_exceeded" {
					return Insight{}, fmt.Errorf("%w: %s", ErrContextExceeded, e.Message)
				}
				return Insight{}, fmt.Errorf("ml insight: %s", e.Message)
			}
			event, data = "", ""
		}
	}
	if err := sc.Err(); err != nil {
		return Insight{}, fmt.Errorf("ml insight: read stream: %w", err)
	}
	return Insight{}, errors.New("ml insight: stream ended without result")
}

// Versions — версии промптов, которыми ML отвечает сейчас (GET /v1/versions).
type Versions struct {
	Insight []string `json:"insight"` // полный разбор и разбор по шаблонам без LLM
	Chat    string   `json:"chat"`
	Impact  string   `json:"impact"`
	Rank    string   `json:"rank"`
}

func (c *Client) Versions(ctx context.Context) (Versions, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var out Versions
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"/v1/versions", nil)
	if err != nil {
		return out, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return out, fmt.Errorf("ml /v1/versions: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("ml /v1/versions: status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return out, fmt.Errorf("ml /v1/versions: decode: %w", err)
	}
	return out, nil
}

func (c *Client) postJSON(ctx context.Context, path string, body, out any) error {
	resp, err := c.post(ctx, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("ml %s: decode: %w", path, err)
	}
	return nil
}

func (c *Client) post(ctx context.Context, path string, body any) (*http.Response, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ml %s: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		resp.Body.Close()
		return nil, fmt.Errorf("ml %s: status %d: %s", path, resp.StatusCode, msg)
	}
	return resp, nil
}
