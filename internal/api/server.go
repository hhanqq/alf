// Package api — HTTP API для интерфейса и Tool API для агента ML.
//
// Публичное API (/api/*) работает от имени демо-пользователя (подписанная cookie).
// Tool API (/internal/tools/*) обслуживается отдельным внутренним обработчиком (ToolsHandler) и доступен ML
// по токену запуска агента: токен привязан к запуску, а запуск — к компании пользователя,
// поэтому агент видит данные только этой компании.
package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/singleflight"

	"alf/internal/demo"
	"alf/internal/mlapi"
	"alf/internal/taxonomy"
	"alf/internal/websearch"
)

type Config struct {
	PublicDemoSnapshotAt string
	Email                EmailConfig
	Telegram             TelegramConfig
	ContentFetch         *websearch.Fetcher // selected article retrieval, independent of search availability
	IgnoreStubCache      bool               // legacy compatibility field; production always rejects test model caches
	Secret               string             // подпись cookie и токенов запусков
	ToolsBaseURL         string             // адрес Tool API, по которому ML обращается к backend
	Web                  websearch.Web      // нулевое значение — поиск только по корпусу
}

type Server struct {
	cfg Config
	db  *pgxpool.Pool
	ml  *mlapi.Client
	log *slog.Logger
	web fs.FS

	// Запуски разбора живут дольше запроса: контекст сервера отменяется только в Close.
	bg              context.Context
	stopBg          context.CancelFunc
	runs            runRegistry
	home            homePreparation
	versions        versionCache
	contentLoads    singleflight.Group
	parsed          parsedDomains
	publicChatSlots chan struct{}
}

func New(cfg Config, db *pgxpool.Pool, ml *mlapi.Client, web fs.FS, log *slog.Logger) *Server {
	cfg.IgnoreStubCache = true
	bg, stop := context.WithCancel(context.Background())
	return &Server{cfg: cfg, db: db, ml: ml, web: web, log: log, bg: bg, stopBg: stop, publicChatSlots: make(chan struct{}, 8)}
}

// Close прерывает идущие запуски разбора (они получают статус cancelled) и ждёт, пока они запишут итог.
// Вызывать до остановки HTTP-серверов: подписчики SSE закрываются вместе с запусками.
func (s *Server) Close(ctx context.Context) {
	s.stopBg()
	done := make(chan struct{})
	go func() {
		s.runs.shutdown()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		s.log.Warn("insight runs did not finish before shutdown")
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if err := s.db.Ping(r.Context()); err != nil {
			httpError(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		writeJSON(w, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/users", s.listUsers)
	mux.HandleFunc("GET /api/companies", s.listCompanies)
	mux.HandleFunc("POST /api/session", s.login)
	mux.HandleFunc("DELETE /api/session", s.logout)

	session := func(h func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			u, err := s.currentUser(r)
			if err != nil {
				httpError(w, http.StatusUnauthorized, "выберите пользователя")
				return
			}
			if r.URL.Path != "/api/me" && !matchesSessionContext(r, u) {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusConflict)
				writeJSON(w, map[string]string{"code": "session_context_changed", "error": "Компания, роль или пользователь изменились в другой вкладке. Обновите контекст."})
				return
			}
			if u.Viewer && !viewerRouteAllowed(r.Pattern) {
				httpError(w, http.StatusForbidden, "В публичном кабинете доступен чат по готовым материалам")
				return
			}
			if !u.Viewer && u.Mode == modeSaved && !savedModeAllows(r) {
				modeUnavailable(w)
				return
			}
			h(w, r.WithContext(context.WithValue(r.Context(), requestModeKey{}, u.Mode)), u)
		}
	}
	user := func(h func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
		return session(func(w http.ResponseWriter, r *http.Request, u User) {
			if !u.RoleSelected {
				httpError(w, http.StatusConflict, "Выберите роль для работы с компанией")
				return
			}
			h(w, r, u)
		})
	}
	mux.HandleFunc("GET /api/subscriptions", session(s.subscriptionSettings))
	mux.HandleFunc("PUT /api/subscriptions/email", session(s.changeSubscriptionEmail))
	mux.HandleFunc("DELETE /api/subscriptions/email", session(s.changeSubscriptionEmail))
	mux.HandleFunc("PUT /api/subscriptions/key-news", session(s.changeKeyNews))
	mux.HandleFunc("DELETE /api/subscriptions/key-news", session(s.changeKeyNews))
	mux.HandleFunc("PUT /api/subscriptions/competitor", session(s.changeCompetitor))
	mux.HandleFunc("DELETE /api/subscriptions/competitor", session(s.changeCompetitor))
	mux.HandleFunc("POST /api/subscriptions/telegram", session(s.telegramLink))
	mux.HandleFunc("DELETE /api/subscriptions/telegram", session(s.telegramLink))
	mux.HandleFunc("GET /api/subscriptions/competitors/overview", session(s.competitorOverview))
	mux.HandleFunc("GET /api/subscriptions/feed", session(s.subscriptionFeed))
	mux.HandleFunc("POST /api/telegram/webhook", s.telegramWebhook)
	mux.HandleFunc("POST /api/telegram/feed", s.telegramFeed)
	mux.HandleFunc("GET /api/me", session(s.me))
	mux.HandleFunc("POST /api/public/chat", user(s.publicChat))
	mux.HandleFunc("GET /api/background-work", user(s.backgroundWork))
	mux.HandleFunc("PUT /api/background-work", user(s.changeBackgroundWork))
	mux.HandleFunc("POST /api/session/mode", session(s.selectSessionMode))
	mux.HandleFunc("GET /api/session/roles", session(s.sessionRoles))
	mux.HandleFunc("POST /api/session/role", session(s.selectSessionRole))
	mux.HandleFunc("GET /api/session/companies", session(s.sessionCompanies))
	mux.HandleFunc("POST /api/session/company", session(s.selectSessionCompany))
	mux.HandleFunc("GET /api/profile", user(s.profile))
	mux.HandleFunc("GET /api/session/feed", user(s.sessionFeed))
	mux.HandleFunc("GET /api/feed", user(s.feed))
	mux.HandleFunc("GET /api/runs", user(s.listRuns))
	mux.HandleFunc("GET /api/notifications", user(s.notifications))
	mux.HandleFunc("GET /api/backdrop", user(s.backdrop))
	mux.HandleFunc("POST /api/home/prepare", user(s.prepareHome))
	mux.HandleFunc("GET /api/home/preparation", user(s.homePreparationStatus))
	mux.HandleFunc("GET /api/conversations", user(s.listConversations))
	mux.HandleFunc("GET /api/collections", user(s.listCollections))
	mux.HandleFunc("POST /api/collections", user(s.createCollection))
	mux.HandleFunc("GET /api/collections/{id}", user(s.getCollection))
	mux.HandleFunc("POST /api/collections/{id}/messages", user(s.postCollectionMessage))
	mux.HandleFunc("POST /api/conversations", user(s.createConversation))
	mux.HandleFunc("GET /api/conversations/{id}/messages", user(s.conversationMessages))
	mux.HandleFunc("POST /api/conversations/{id}/messages", user(s.postMessage))
	mux.HandleFunc("POST /api/news/research", user(s.researchNews))
	mux.HandleFunc("GET /api/news/research/{id}", user(s.getResearch))
	mux.HandleFunc("POST /api/news/research/{id}/select", user(s.selectResearchNews))
	mux.HandleFunc("GET /api/manual-events", user(s.manualEvents))
	mux.HandleFunc("POST /api/manual-events", user(s.createManualEvent))
	mux.HandleFunc("GET /api/stories/{id}", user(s.story))
	mux.HandleFunc("GET /api/stories/{id}/preview", user(s.cardPreview))
	mux.HandleFunc("POST /api/stories/{id}/preview", user(s.generateCardPreview))
	mux.HandleFunc("POST /api/stories/{id}/insight", user(s.generateInsight))
	mux.HandleFunc("GET /api/insights/{id}", user(s.getInsight))
	mux.HandleFunc("POST /api/insights/{id}/chat", user(s.chat))
	mux.HandleFunc("POST /api/insights/{id}/clarifications", user(s.saveClarification))
	mux.HandleFunc("POST /api/insights/{id}/feedback", user(s.feedback))
	mux.HandleFunc("GET /api/market", user(s.market))
	mux.HandleFunc("GET /api/analytics/docs", user(s.analyticsDocs))
	mux.HandleFunc("GET /api/analytics/recommended", user(s.recommendedBankMaterial))
	mux.HandleFunc("GET /api/analytics/docs/{id}", user(s.bankMaterialDetail))
	mux.HandleFunc("POST /api/analytics/docs/{id}/chat", user(s.handleBankMaterialChat))
	mux.HandleFunc("GET /api/sources", user(s.resolveSources))
	mux.HandleFunc("GET /api/metrics", user(s.metrics))

	if s.web != nil {
		mux.Handle("GET /", http.FileServerFS(s.web))
	}
	return logRequests(s.log, mux)
}

// ToolsHandler — Tool API для ML. Слушается на внутреннем порту, наружу не публикуется.
func (s *Server) ToolsHandler() http.Handler {
	mux := http.NewServeMux()
	s.registerTools(mux)
	mux.HandleFunc("POST /internal/tools/preview/log_step", s.logCardPreviewStep)
	return logRequests(s.log, mux)
}

// User — демо-пользователь: человек в компании. Role — активная роль сессии, Roles — роли, которые он может выбрать.
type User struct {
	ID           int64        `json:"id"`
	Login        string       `json:"login"`
	Viewer       bool         `json:"viewer,omitempty"`
	DisplayName  string       `json:"display_name"`
	Role         string       `json:"role"`
	RoleTitle    string       `json:"role_title"`
	Roles        []RoleOption `json:"roles"`
	RoleSelected bool         `json:"role_selected"`
	Mode         string       `json:"mode"`
	SavedAt      *time.Time   `json:"saved_at,omitempty"`
	// Companies — сколько компаний доступно пользователю; больше одной — компания выбирается в сессии
	// (GET /api/session/companies, POST /api/session/company).
	Companies int    `json:"companies"`
	CompanyID string `json:"company_id"`
	Company   string `json:"company"` // вид деятельности: компании в данных обезличены
	Region    string `json:"region"`
}

// RoleOption — вариант роли на экране выбора.
type RoleOption struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

func (u User) allows(role string) bool {
	return slices.ContainsFunc(u.Roles, func(o RoleOption) bool {
		return taxonomy.CanonicalRole(o.Code) == taxonomy.CanonicalRole(role)
	})
}

const sessionCookie = "alf_session"

// Назначение подписи входит в подписываемую строку: подпись сессии не годится как токен Tool API и наоборот.
const (
	purposeSession = "session"
	purposeTool    = "tool"
)

func (s *Server) sign(purpose, value string) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.Secret))
	mac.Write([]byte(purpose + "|" + value))
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

// seal — «значение.подпись».
func (s *Server) seal(purpose, value string) string {
	return value + "." + s.sign(purpose, value)
}

func (s *Server) verify(purpose, token string) (string, bool) {
	i := strings.LastIndexByte(token, '.')
	if i < 0 {
		return "", false
	}
	value, sig := token[:i], token[i+1:]
	if !hmac.Equal([]byte(sig), []byte(s.sign(purpose, value))) {
		return "", false
	}
	return value, true
}

func (s *Server) currentUser(r *http.Request) (User, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return User{}, err
	}
	value, ok := s.verify(purposeSession, c.Value)
	if !ok {
		return User{}, errors.New("bad session")
	}
	if encoded, ok := strings.CutPrefix(value, "v1:"); ok {
		state, err := decodeSession(encoded)
		if err != nil {
			return User{}, err
		}
		u, err := s.userByLogin(r.Context(), state.Login, "")
		if err != nil {
			return User{}, err
		}
		if state.CompanyID != u.CompanyID {
			// Сессия в другой доступной компании; отозванный доступ — сессия недействительна.
			if err := s.applyCompany(r.Context(), &u, state.CompanyID); err != nil {
				return User{}, err
			}
		}
		u.Mode, u.SavedAt = state.Mode, state.SavedAt
		u.RoleSelected = state.Selected
		if state.Selected {
			if !u.allows(state.Role) {
				return User{}, errors.New("session role unavailable")
			}
			role := taxonomy.CanonicalRole(state.Role) // старые cookie хранят короткие коды ролей
			u.Role, u.RoleTitle = role, roleTitle(role)
		}
		return u, nil
	}
	// Cookie старого формата «логин:роль»: без роли — роль по умолчанию.
	login, role, _ := strings.Cut(value, ":")
	return s.userByLogin(r.Context(), login, role)
}

// userByLogin загружает пользователя с активной ролью role. Роль вне разрешённых (или пустая) —
// роль пользователя по умолчанию: отозванная роль не даёт доступа к её ленте.
func (s *Server) userByLogin(ctx context.Context, login, role string) (User, error) {
	var (
		u     User
		roles []string
	)
	err := s.db.QueryRow(ctx, `
		SELECT u.id, u.login, u.display_name, u.role, u.roles, u.company_id, coalesce(c.okved_name, ''), coalesce(c.region, ''),
			1 + (SELECT count(*) FROM user_companies uc WHERE uc.user_id = u.id AND uc.company_id <> u.company_id)
		FROM users u JOIN companies c ON c.id = u.company_id WHERE u.login = $1 AND u.disabled_at IS NULL`, login).
		Scan(&u.ID, &u.Login, &u.DisplayName, &u.Role, &roles, &u.CompanyID, &u.Company, &u.Region, &u.Companies)
	if len(roles) == 0 {
		if c, ok := demo.CompanyByID(u.CompanyID); ok {
			roles = c.Roles
		}
	}
	u.Roles = roleOptions(u.Role, roles)
	if role != "" && u.allows(role) {
		u.Role = taxonomy.CanonicalRole(role)
	}
	u.RoleTitle = roleTitle(u.Role)
	u.RoleSelected = true
	u.Viewer = u.Login == demo.PublicLogin
	u.Mode = modeLive
	if c, ok := demo.CompanyByID(u.CompanyID); ok {
		u.Company = c.Title
	}
	return u, err
}

// roleOptions — разрешённые роли в порядке taxonomy.Roles; пустой список — только роль по умолчанию.
func roleOptions(def string, roles []string) []RoleOption {
	// Роль по умолчанию всегда разрешена: иначе учётка, чьей роли нет в списке демо-компании, после входа
	// не проходила бы проверку своей же сессии.
	if !slices.Contains(roles, def) {
		roles = append(slices.Clone(roles), def)
	}
	out := []RoleOption{}
	for _, code := range taxonomy.Roles {
		if slices.Contains(roles, code) {
			out = append(out, RoleOption{Code: code, Title: taxonomy.RoleTitle[code], Summary: taxonomy.RoleSummary[code]})
		}
	}
	return out
}

// runToken — токен Tool API для запуска агента.
func (s *Server) runToken(runID int64) string {
	return s.seal(purposeTool, "run:"+strconv.FormatInt(runID, 10))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func httpError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg}) //nolint:errcheck
}

// serverError логирует причину и не раскрывает её клиенту.
func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errLegacyOutput) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]string{"code": "legacy_unavailable", "error": legacyUnavailable})
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpError(w, http.StatusNotFound, "не найдено")
		return
	}
	s.log.Error("request failed", "path", r.URL.Path, "err", err)
	httpError(w, http.StatusInternalServerError, "внутренняя ошибка")
}

func pathID(r *http.Request) (int64, bool) { return parseID(r.PathValue("id")) }

// parseID — положительный идентификатор из строки.
func parseID(s string) (int64, bool) {
	id, err := strconv.ParseInt(s, 10, 64)
	return id, err == nil && id > 0
}

func queryInt(r *http.Request, name string, def, maxValue int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || v <= 0 {
		return def
	}
	return min(v, maxValue)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Flush нужен SSE: обёртка не должна прятать http.Flusher.
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/internal/") {
			log.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "took", time.Since(start).Round(time.Millisecond))
		}
	})
}

func matchesSessionContext(r *http.Request, u User) bool {
	for name, expected := range map[string]string{
		"X-Alfa-Company":  u.CompanyID,
		"X-Alfa-Role":     u.Role,
		"X-Alfa-User":     strconv.FormatInt(u.ID, 10),
		"X-Alfa-Mode":     u.Mode,
		"X-Alfa-Saved-At": savedAtHeader(u),
	} {
		if values := r.Header.Values(name); len(values) > 0 && (len(values) != 1 || values[0] != expected) {
			return false
		}
	}
	return true
}
