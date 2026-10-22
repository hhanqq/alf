package mlstub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"alf/internal/mlapi"
)

// tools — клиент Tool API backend на время одного запуска агента.
type tools struct {
	access mlapi.ToolsAccess
	http   *http.Client
}

func newTools(access mlapi.ToolsAccess) *tools {
	return &tools{access: access, http: &http.Client{Timeout: 30 * time.Second}}
}

func toolGet[T any](ctx context.Context, t *tools, name string, query url.Values) (T, error) {
	var out T
	u := t.access.BaseURL + "/" + name
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+t.access.Token)
	resp, err := t.http.Do(req)
	if err != nil {
		return out, fmt.Errorf("tool %s: %w", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return out, fmt.Errorf("tool %s: status %d: %s", name, resp.StatusCode, msg)
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return out, fmt.Errorf("tool %s: decode: %w", name, err)
	}
	return out, nil
}

// logStep пишет шаг агента в журнал backend. Ошибка журнала не прерывает работу агента.
func (t *tools) logStep(ctx context.Context, s mlapi.LogStep) {
	body, err := json.Marshal(s)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.access.BaseURL+"/log_step", bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+t.access.Token)
	req.Header.Set("Content-Type", "application/json")
	if resp, err := t.http.Do(req); err == nil {
		resp.Body.Close()
	}
}
