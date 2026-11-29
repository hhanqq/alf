package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"alf/internal/mlapi"
)

// runKey — ключ кэша разбора: один и тот же разбор нужен всем пользователям компании с этой ролью.
type runKey struct {
	companyID   string
	contextKey  string
	storyID     int64
	profileHash string
	role        string
}

type runEvent struct {
	name string
	data any
}

// liveRun — идущий запуск разбора. События копятся с начала запуска: подключившийся позже получает
// пройденные шаги сразу, затем новые. Запуск не зависит от подписчиков и доходит до конца без них.
type liveRun struct {
	mu      sync.Mutex
	events  []runEvent
	changed chan struct{} // закрывается и заменяется при каждом событии
	done    bool
}

func newLiveRun() *liveRun { return &liveRun{changed: make(chan struct{})} }

func (r *liveRun) publish(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, runEvent{name, data})
	close(r.changed)
	r.changed = make(chan struct{})
}

// finish — последнее событие запуска (done или error).
func (r *liveRun) finish(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, runEvent{name, data})
	r.done = true
	close(r.changed)
}

// follow отдаёт события запуска в send, пока запуск не закончится или подписчик не уйдёт (ctx).
func (r *liveRun) follow(ctx context.Context, send func(string, any)) {
	next := 0
	for {
		r.mu.Lock()
		batch, changed, done := r.events[next:], r.changed, r.done
		next = len(r.events)
		r.mu.Unlock()
		for _, e := range batch {
			send(e.name, e.data)
		}
		if done {
			return
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return
		}
	}
}

// runRegistry — запуски разбора, которые идут сейчас в этом процессе api: не больше одного на ключ.
// При нескольких репликах api ключ может запуститься в каждой — разборы при этом не портятся, только дублируются.
type runRegistry struct {
	mu      sync.Mutex
	runs    map[runKey]*liveRun
	wg      sync.WaitGroup
	closing bool // Close начался: новые фоновые задачи не регистрируются
}

// spawn запускает фоновую задачу, если сервер не останавливается. Флаг и регистрация — под одним мьютексом
// с shutdown: задача не добавляется в wg одновременно с ожиданием в Close.
func (g *runRegistry) spawn(fn func()) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closing {
		return false
	}
	g.wg.Go(fn)
	return true
}

// shutdown запрещает новые задачи и ждёт идущие.
func (g *runRegistry) shutdown() {
	g.mu.Lock()
	g.closing = true
	g.mu.Unlock()
	g.wg.Wait()
}

// join возвращает идущий запуск по ключу или создаёт новый и запускает start в фоне. started — запуск новый.
func (g *runRegistry) join(key runKey, start func(*liveRun)) (run *liveRun, started bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r, ok := g.runs[key]; ok {
		return r, false
	}
	if g.closing {
		run = newLiveRun()
		run.finish("error", map[string]string{"message": "сервис перезапускается, попробуйте через минуту"})
		return run, false
	}
	if g.runs == nil {
		g.runs = map[runKey]*liveRun{}
	}
	run = newLiveRun()
	g.runs[key] = run
	g.wg.Go(func() {
		defer func() {
			g.mu.Lock()
			delete(g.runs, key)
			g.mu.Unlock()
			// Запуск обязан закончиться событием, иначе подписчики ждали бы до отключения.
			run.mu.Lock()
			done := run.done
			run.mu.Unlock()
			if !done {
				run.finish("error", map[string]string{"message": "разбор прерван, попробуйте ещё раз"})
			}
		}()
		start(run)
	})
	return run, true
}

// runView — фоновая задача пользователя для индикатора и истории: разбор, ответ в чате или поиск публикаций.
type runView struct {
	ID         int64      `json:"run_id"`
	Kind       string     `json:"kind"`   // insight, chat, research
	Status     string     `json:"status"` // running, done, failed, cancelled
	StoryID    *int64     `json:"story_id"`
	Title      string     `json:"title,omitzero"`
	CompanyID  string     `json:"company_id"`
	Role       string     `json:"user_role"`
	RoleTitle  string     `json:"role_title"`
	Stage      string     `json:"stage,omitzero"`   // последний шаг идущей задачи
	Message    string     `json:"message,omitzero"` // причина ошибки для пользователя
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// runMessages — причины для пользователя: текст ошибки ML и базы наружу не отдаётся.
var runMessages = map[string]string{
	"failed":    "Не удалось подготовить результат. Можно повторить.",
	"cancelled": "Подготовка прервана перезапуском сервиса. Можно повторить.",
}

// listRuns — задачи пользователя: active=1 — только идущие (для индикатора), иначе последние limit.
// Задачи всех его ролей: индикатор показывает, в каком контексте идёт работа, и роль сам не меняет.
func (s *Server) listRuns(w http.ResponseWriter, r *http.Request, u User) {
	active := r.URL.Query().Get("active") == "1"
	rows, err := s.db.Query(r.Context(), `
		SELECT ar.id, ar.kind, ar.status, ar.story_id, coalesce(st.title, ''), ar.company_id, coalesce(ar.user_role, ''),
			coalesce((SELECT coalesce(nullif(x.result->>'title', ''), x.tool, x.kind) FROM agent_steps x
				WHERE x.run_id = ar.id ORDER BY x.seq DESC, x.id DESC LIMIT 1), ''),
			ar.started_at, ar.finished_at, coalesce(ar.error, '') = $5
		FROM agent_runs ar LEFT JOIN stories st ON st.id = ar.story_id
		WHERE ar.user_id = $1 AND ar.company_id = $2 AND (NOT $3 OR ar.status = 'running')
		ORDER BY ar.id DESC LIMIT $4`, u.ID, u.CompanyID, active, queryInt(r, "limit", 20, 100), mlapi.ErrContextExceeded.Error())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	runs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (runView, error) {
		var v runView
		var exceeded bool
		err := row.Scan(&v.ID, &v.Kind, &v.Status, &v.StoryID, &v.Title, &v.CompanyID, &v.Role, &v.Stage, &v.StartedAt, &v.FinishedAt, &exceeded)
		v.RoleTitle, v.Message = roleTitle(v.Role), runMessages[v.Status]
		if v.Kind == "insight" && v.Status == "failed" && exceeded {
			v.Message = insightCapacityMessage
		}
		if v.Status != "running" {
			v.Stage = ""
		}
		return v, err
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, runs)
}

// RecoverRuns закрывает задачи, оставшиеся «идущими» после аварийной остановки api: живых процессов у них нет,
// и без этого интерфейс показывал бы «Готовим» бесконечно. Вызывать при старте до приёма запросов.
// Рассчитано на одну реплику api: при нескольких репликах это закрыло бы чужие идущие запуски.
func (s *Server) RecoverRuns(ctx context.Context) (int64, error) {
	tag, err := s.db.Exec(ctx, `UPDATE agent_runs SET status = 'cancelled', finished_at = now(),
		error = 'api перезапущен во время запуска' WHERE status = 'running'`)
	if err != nil {
		return 0, err
	}
	if _, err = s.db.Exec(ctx, `UPDATE research_sessions SET status = 'error', error_reason = 'interrupted', updated_at = now()
		WHERE status IN ('searching', 'checking')`); err != nil {
		return 0, err
	}
	// Зарезервированный запрос мог уйти наружу: он остаётся в квоте, но не висит в pending.
	if _, err = s.db.Exec(ctx, `UPDATE web_requests SET status = 'error', error = 'api перезапущен во время запроса' WHERE status = 'pending'`); err != nil {
		return 0, err
	}
	_, err = s.db.Exec(ctx, `UPDATE messages SET status = 'error', text = $1 WHERE status = 'pending'`, replyInterrupted)
	if err != nil {
		return 0, err
	}
	if _, err = s.db.Exec(ctx, `UPDATE news_card_previews SET status='error',error_reason='interrupted',lease_until=NULL,updated_at=now() WHERE status='pending'`); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), s.recoverCollectionTurns(ctx)
}
