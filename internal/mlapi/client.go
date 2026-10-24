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
	"strings"
	"time"
)

// Client — клиент ML-сервиса для backend.
type Client struct {
	url  string
	http *http.Client
}

func NewClient(url string) *Client {
	// Агент может работать долго: таймаут задаёт контекст запроса, а не клиент.
	return &Client{url: strings.TrimSuffix(url, "/"), http: &http.Client{}}
}

// Rank отправляет пачку новостей на разметку и ранжирование. Пачка до 32 новостей; разметка LLM может занять время.
func (c *Client) Rank(ctx context.Context, req RankRequest) (RankResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	var out RankResponse
	err := c.postJSON(ctx, "/v1/rank", req, &out)
	return out, err
}

func (c *Client) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var out ChatResponse
	err := c.postJSON(ctx, "/v1/chat", req, &out)
	return out, err
}

// Insight запускает агента и читает SSE-поток: шаги передаются в onStep, итог — результатом.
func (c *Client) Insight(ctx context.Context, req InsightRequest, onStep func(Step)) (Insight, error) {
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
				if err := json.Unmarshal([]byte(data), &s); err == nil {
					onStep(s)
				}
			case "insight":
				var ins Insight
				if err := json.Unmarshal([]byte(data), &ins); err != nil {
					return Insight{}, fmt.Errorf("ml insight: decode: %w", err)
				}
				return ins, nil
			case "error":
				var e struct {
					Message string `json:"message"`
				}
				json.Unmarshal([]byte(data), &e) //nolint:errcheck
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
