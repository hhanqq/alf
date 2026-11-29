package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sync"

	"github.com/jackc/pgx/v5"

	"alf/internal/backgroundwork"
	"alf/internal/production"
)

// Home preparation batches preliminary impacts; opening a story still runs the complete agent.
// It is scoped to the visiting company/role/profile, never all companies in the database.
type preparationView struct {
	Status         string  `json:"status"`
	Total          int     `json:"total"`
	Completed      int     `json:"completed"`
	Failed         int     `json:"failed"`
	Pending        int     `json:"pending"`
	StoryIDs       []int64 `json:"story_ids"`
	FailedStoryIDs []int64 `json:"failed_story_ids"`
}
type preparationKey struct{ company, role, hash string }
type preparationCandidate struct {
	storyID, newsID int64
	cached          bool
}
type preparationJob struct {
	view     preparationView
	revision int64
}
type homePreparation struct {
	mu    sync.Mutex
	jobs  map[preparationKey]*preparationJob
	slots chan struct{}
}

func idlePreparation() preparationView {
	return preparationView{Status: "idle", StoryIDs: []int64{}, FailedStoryIDs: []int64{}}
}
func copyPreparation(v preparationView) preparationView {
	v.StoryIDs = slices.Clone(v.StoryIDs)
	v.FailedStoryIDs = slices.Clone(v.FailedStoryIDs)
	return v
}
func (s *Server) preparationContext(ctx context.Context, u User) (preparationKey, error) {
	key := preparationKey{company: u.CompanyID, role: u.Role}
	err := s.db.QueryRow(ctx, `SELECT profile_hash FROM company_profiles WHERE company_id=$1`, u.CompanyID).Scan(&key.hash)
	return key, err
}
func (s *Server) homePreparationStatus(w http.ResponseWriter, r *http.Request, u User) {
	background, err := backgroundwork.Read(r.Context(), s.db)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !background.Enabled {
		writeJSON(w, idlePreparation())
		return
	}
	key, err := s.preparationContext(r.Context(), u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.home.mu.Lock()
	v := idlePreparation()
	if job := s.home.jobs[key]; job != nil && job.revision == background.Revision {
		v = copyPreparation(job.view)
	}
	s.home.mu.Unlock()
	writeJSON(w, v)
}
func (s *Server) prepareHome(w http.ResponseWriter, r *http.Request, u User) {
	var req struct {
		StoryID int64 `json:"story_id"`
		Retry   bool  `json:"retry"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || req.StoryID < 0 {
		httpError(w, 400, "неверный запрос подготовки")
		return
	}
	background, err := backgroundwork.Read(r.Context(), s.db)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !background.Enabled {
		writeJSON(w, idlePreparation())
		return
	}
	key, err := s.preparationContext(r.Context(), u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if req.StoryID > 0 {
		var allowed bool
		err = s.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM feed_items f JOIN news n ON n.id=f.news_id WHERE company_id=$1 AND user_role=$2 AND f.story_id=$3 AND `+production.NewsSQL("n")+`)`, u.CompanyID, u.Role, req.StoryID).Scan(&allowed)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if !allowed {
			httpError(w, 404, "событие не найдено")
			return
		}
	}
	// The automatic weekly candidate is chosen before the recommendation filter.
	// Preparation still costs at most one extra assessment beyond the 24-hour corpus.
	rows, err := s.db.Query(r.Context(), `
  WITH priority_story AS (
    SELECT f.story_id FROM feed_items f JOIN news n ON n.id=f.news_id
    LEFT JOIN news_enrichment e ON e.news_id=n.id
    WHERE $3::bigint=0 AND f.company_id=$1 AND f.user_role=$2
      AND n.published_at BETWEEN now()-interval '168 hours' AND now()
      AND `+production.NewsSQL("n")+` AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.story_id=f.story_id)
    ORDER BY `+feedPriorityOrder+` LIMIT 1
  )
  SELECT f.story_id,f.news_id,false
  FROM feed_items f JOIN news n ON n.id=f.news_id
  WHERE f.company_id=$1 AND f.user_role=$2 AND n.published_at<=now()
   AND (f.story_id=$3 OR f.story_id IN (SELECT story_id FROM priority_story) OR n.published_at>now()-interval '24 hours')
   AND `+production.NewsSQL("n")+` AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.story_id=f.story_id)
  ORDER BY (f.story_id=$3) DESC,n.published_at DESC`, u.CompanyID, u.Role, req.StoryID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (preparationCandidate, error) {
		var c preparationCandidate
		err := row.Scan(&c.storyID, &c.newsID, &c.cached)
		return c, err
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	ids := make([]int64, 0, len(candidates))
	for _, c := range candidates {
		ids = append(ids, c.storyID)
	}
	quick, err := s.assessmentViews(r.Context(), u, ids)
	if err != nil {
		s.serverError(w, r, err)
		return
	}

	for i := range candidates {
		if quick[candidates[i].storyID] != nil {
			candidates[i].cached = true
		}
	}
	s.home.mu.Lock()
	if s.home.jobs == nil {
		s.home.jobs = map[preparationKey]*preparationJob{}
		s.home.slots = make(chan struct{}, 2)
	}
	previous := s.home.jobs[key]
	if previous != nil && previous.revision > background.Revision {
		s.home.mu.Unlock()
		writeJSON(w, idlePreparation())
		return
	}
	if previous != nil && previous.revision != background.Revision {
		previous = nil
	}
	// A refresh/second tab joins a live preparation; it never starts duplicate paid runs.
	if previous != nil && previous.view.Status == "preparing" {
		added := []preparationCandidate{}
		for _, c := range candidates {
			if slices.Contains(previous.view.StoryIDs, c.storyID) {
				continue
			}
			previous.view.StoryIDs = append(previous.view.StoryIDs, c.storyID)
			previous.view.Total++
			if c.cached {
				previous.view.Completed++
			} else {
				previous.view.Pending++
				added = append(added, c)
			}
		}
		if len(added) > 0 {
			s.runs.spawn(func() { s.prepareHomeStories(key, u, previous, added) })
		}
		v := copyPreparation(previous.view)
		s.home.mu.Unlock()
		writeJSON(w, v)
		return
	}
	job := &preparationJob{view: idlePreparation(), revision: background.Revision}
	job.view.Status = "done"
	todo := []preparationCandidate{}
	for _, c := range candidates {
		job.view.StoryIDs = append(job.view.StoryIDs, c.storyID)
		if c.cached {
			job.view.Completed++
			continue
		}
		// Failed automatic tasks need an explicit user retry, not an endless paid polling loop.
		if !req.Retry && previous != nil && slices.Contains(previous.view.FailedStoryIDs, c.storyID) {
			job.view.Failed++
			job.view.FailedStoryIDs = append(job.view.FailedStoryIDs, c.storyID)
			continue
		}
		todo = append(todo, c)
	}
	job.view.Total = len(candidates)
	job.view.Pending = len(todo)
	if len(todo) > 0 {
		job.view.Status = "preparing"
	} else if job.view.Failed > 0 {
		job.view.Status = "failed"
	}
	s.home.jobs[key] = job
	v := copyPreparation(job.view)
	if len(todo) > 0 {
		s.runs.spawn(func() { s.prepareHomeStories(key, u, job, todo) })
	}
	s.home.mu.Unlock()
	writeJSON(w, v)
}
func (s *Server) prepareHomeStories(key preparationKey, u User, job *preparationJob, todo []preparationCandidate) {
	ctx, cancel := backgroundwork.Watch(s.bg, s.db, job.revision)
	defer cancel()
	// A normal personal window is one request; larger windows use bounded batches of twelve.
	batches := make(chan []preparationCandidate)
	var workers sync.WaitGroup
	for range 2 {
		workers.Go(func() {
			for items := range batches {
				s.prepareHomeBatchJob(ctx, key, u, job, items)
			}
		})
	}
	for start := 0; start < len(todo); start += 12 {
		batches <- todo[start:min(start+12, len(todo))]
	}
	close(batches)
	workers.Wait()
}
func (s *Server) prepareHomeBatchJob(ctx context.Context, key preparationKey, u User, job *preparationJob, items []preparationCandidate) {
	var ready map[int64]bool
	var err error
	select {
	case s.home.slots <- struct{}{}:
		if ctx.Err() == nil {
			ready, err = s.prepareAssessmentBatch(ctx, key, u, items)
		}
		<-s.home.slots
	case <-ctx.Done():
	}
	s.home.mu.Lock()
	defer s.home.mu.Unlock()
	for _, item := range items {
		if err == nil && ready[item.storyID] {
			job.view.Completed++
		} else {
			job.view.Failed++
			job.view.FailedStoryIDs = append(job.view.FailedStoryIDs, item.storyID)
		}
		job.view.Pending--
	}
	if job.view.Pending == 0 {
		job.view.Status = "done"
		if job.view.Failed > 0 {
			job.view.Status = "failed"
		}
	}
}
