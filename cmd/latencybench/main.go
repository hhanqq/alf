// Команда latencybench прогоняет набор сценариев через публичный API и пишет p50/p95 задержек в JSON:
// один и тот же файл сценариев до и после изменения даёт сравнимые отчёты.
//
// Замеры: accepted — до заголовков ответа, first_event — до первого содержательного события
// (step или done; у чата совпадает с полным временем), total — до конца ответа.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/cookiejar"
	"os"
	"slices"
	"strings"
	"time"
)

type scenario struct {
	Name     string `json:"name"`
	Login    string `json:"login"`
	Password string `json:"password"`
	// Role — роль сессии: логин компании до выбора роли получает 409 на запросах аналитики.
	Role     string `json:"role,omitzero"`
	Comment  string `json:"comment,omitzero"` // пояснение для человека, программой не читается
	Kind     string `json:"kind"`             // insight (новый разбор), insight_cached (открытие готового), chat
	StoryID  int64  `json:"story_id"`
	Question string `json:"question,omitzero"`
}

type sample struct{ accepted, firstEvent, total time.Duration }

type stats struct {
	P50Ms float64 `json:"p50_ms"`
	P95Ms float64 `json:"p95_ms"`
}

type result struct {
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Runs       int      `json:"runs"`
	Errors     []string `json:"errors"`
	Accepted   stats    `json:"accepted"`
	FirstEvent stats    `json:"first_event"`
	Total      stats    `json:"total"`
}

func main() {
	base := flag.String("base", "http://localhost:8080", "адрес api")
	file := flag.String("scenarios", "cmd/latencybench/scenarios.example.json", "файл сценариев")
	n := flag.Int("n", 5, "повторов на сценарий")
	out := flag.String("out", "latency-report.json", "файл отчёта")
	flag.Parse()
	log := slog.Default()

	raw, err := os.ReadFile(*file)
	var scenarios []scenario
	if err == nil {
		err = json.Unmarshal(raw, &scenarios)
	}
	if err != nil {
		log.Error("read scenarios", "err", err)
		os.Exit(1)
	}
	report := struct {
		Base      string    `json:"base"`
		StartedAt time.Time `json:"started_at"`
		N         int       `json:"n"`
		Scenarios []result  `json:"scenarios"`
	}{Base: *base, StartedAt: time.Now(), N: *n}
	for _, sc := range scenarios {
		res := bench(*base, sc, *n)
		log.Info("scenario", "name", res.Name, "total_p50_ms", res.Total.P50Ms, "total_p95_ms", res.Total.P95Ms, "errors", len(res.Errors))
		report.Scenarios = append(report.Scenarios, res)
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		log.Error("write report", "err", err)
		os.Exit(1)
	}
	log.Info("report written", "file", *out)
}

// bench — n прогонов сценария под отдельной сессией пользователя.
func bench(base string, sc scenario, n int) result {
	res := result{Name: cmp.Or(sc.Name, sc.Kind), Kind: sc.Kind, Errors: []string{}}
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 5 * time.Minute}
	login, _ := json.Marshal(map[string]string{"login": sc.Login, "password": sc.Password})
	if _, err := measure(c, base+"/api/session", login, false); err != nil {
		res.Errors = append(res.Errors, "login: "+err.Error())
		return res
	}
	if sc.Role != "" {
		role, _ := json.Marshal(map[string]string{"role": sc.Role})
		if _, err := measure(c, base+"/api/session/role", role, false); err != nil {
			res.Errors = append(res.Errors, "role: "+err.Error())
			return res
		}
	}
	insightURL := fmt.Sprintf("%s/api/stories/%d/insight", base, sc.StoryID)
	var target string
	var body []byte
	switch sc.Kind {
	case "insight":
		target = insightURL + "?refresh=1"
	case "insight_cached":
		target = insightURL
	case "chat":
		// Разбор для вопроса берём из кэша (при отсутствии он готовится один раз, вне замера).
		id, err := measure(c, insightURL, nil, true)
		if err != nil {
			res.Errors = append(res.Errors, "insight for chat: "+err.Error())
			return res
		}
		target = fmt.Sprintf("%s/api/insights/%d/chat", base, id.insightID)
		body, _ = json.Marshal(map[string]any{"question": sc.Question, "history": []any{}})
	default:
		res.Errors = append(res.Errors, "unknown kind "+sc.Kind)
		return res
	}

	var samples []sample
	for range n {
		m, err := measure(c, target, body, sc.Kind != "chat")
		if err != nil {
			res.Errors = append(res.Errors, err.Error())
			continue
		}
		samples = append(samples, m.sample)
	}
	res.Runs = len(samples)
	pick := func(f func(sample) time.Duration) stats {
		ms := make([]float64, len(samples))
		for i, s := range samples {
			ms[i] = float64(f(s).Microseconds()) / 1000
		}
		slices.Sort(ms)
		return stats{P50Ms: percentile(ms, 0.5), P95Ms: percentile(ms, 0.95)}
	}
	res.Accepted = pick(func(s sample) time.Duration { return s.accepted })
	res.FirstEvent = pick(func(s sample) time.Duration { return s.firstEvent })
	res.Total = pick(func(s sample) time.Duration { return s.total })
	return res
}

type measured struct {
	sample
	insightID int64
}

// measure выполняет POST и засекает этапы. sse — ответ потоком событий до done или error.
func measure(c *http.Client, url string, body []byte, sse bool) (measured, error) {
	var m measured
	start := time.Now()
	resp, err := c.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return m, err
	}
	defer resp.Body.Close()
	m.accepted = time.Since(start)
	if resp.StatusCode != http.StatusOK {
		return m, fmt.Errorf("%s: status %d", url, resp.StatusCode)
	}
	if !sse {
		_, err := io.Copy(io.Discard, resp.Body)
		m.firstEvent, m.total = time.Since(start), time.Since(start)
		return m, err
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(nil, 4<<20)
	event := ""
	for sc.Scan() {
		line := sc.Text()
		if name, ok := strings.CutPrefix(line, "event: "); ok {
			event = name
			if m.firstEvent == 0 && name != "run" {
				m.firstEvent = time.Since(start)
			}
			continue
		}
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		switch event {
		case "done":
			m.total = time.Since(start)
			var d struct {
				InsightID int64 `json:"insight_id"`
			}
			json.Unmarshal([]byte(data), &d) //nolint:errcheck
			m.insightID = d.InsightID
			return m, nil
		case "error":
			return m, errors.New("event error: " + data)
		}
	}
	return m, cmp.Or(sc.Err(), errors.New("stream ended without done"))
}

// percentile — линейная интерполяция по отсортированной выборке, как percentile_cont в Postgres.
func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := min(lo+1, len(sorted)-1)
	return math.Round((sorted[lo]+(sorted[hi]-sorted[lo])*(pos-float64(lo)))*10) / 10
}
