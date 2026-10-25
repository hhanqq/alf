package api

import (
	"context"
	"sync"
)

// runKey — ключ кэша разбора: один и тот же разбор нужен всем пользователям компании с этой ролью.
type runKey struct {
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
	mu   sync.Mutex
	runs map[runKey]*liveRun
	wg   sync.WaitGroup
}

// join возвращает идущий запуск по ключу или создаёт новый и запускает start в фоне. started — запуск новый.
func (g *runRegistry) join(key runKey, start func(*liveRun)) (run *liveRun, started bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r, ok := g.runs[key]; ok {
		return r, false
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
