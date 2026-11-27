package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"alf/internal/demo"
)

// Выбор компании внутри сессии — как выбор роли. Компания по умолчанию — users.company_id, остальные —
// user_companies. Роли в компании: user_companies.roles, иначе роли демо-компании. Лента, разборы, история
// чатов и фоновые задачи берут компанию из сессии, поэтому у каждой пары «компания × роль» своя история.
// После смены компании роль выбирается заново: набор ролей у компаний разный.

var errCompanyUnavailable = errors.New("company is not available to the user")

// sessionCompany — компания на экране выбора.
type sessionCompany struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Region   string `json:"region,omitzero"`
	Selected bool   `json:"selected"`
}

// userCompanies — компании, доступные пользователю: своя первой, затем user_companies по position.
func (s *Server) userCompanies(ctx context.Context, u User) ([]sessionCompany, error) {
	rows, err := s.db.Query(ctx, `
		SELECT c.id, coalesce(c.okved_name, ''), coalesce(c.region, ''), -1
		FROM users uh JOIN companies c ON c.id = uh.company_id WHERE uh.id = $1
		UNION ALL
		SELECT c.id, coalesce(c.okved_name, ''), coalesce(c.region, ''), uc.position
		FROM user_companies uc JOIN companies c ON c.id = uc.company_id JOIN users uh ON uh.id = uc.user_id
		WHERE uc.user_id = $1 AND uc.company_id <> uh.company_id
		ORDER BY 4, 1`, u.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (sessionCompany, error) {
		var (
			c         sessionCompany
			position  int
			okvedName string
		)
		err := row.Scan(&c.ID, &okvedName, &c.Region, &position)
		c.Title = companyTitle(c.ID, okvedName)
		c.Selected = c.ID == u.CompanyID
		return c, err
	})
}

// companyTitle — название демо-компании или вид деятельности: компании в данных обезличены.
func companyTitle(id, okvedName string) string {
	if c, ok := demo.CompanyByID(id); ok {
		return c.Title
	}
	return okvedName
}

// applyCompany переключает пользователя на доступную ему компанию companyID (не свою): роли — этой компании,
// роль не выбрана. Недоступная компания — errCompanyUnavailable.
func (s *Server) applyCompany(ctx context.Context, u *User, companyID string) error {
	var (
		roles     []string
		okvedName string
	)
	err := s.db.QueryRow(ctx, `
		SELECT uc.roles, coalesce(c.okved_name, ''), coalesce(c.region, '')
		FROM user_companies uc JOIN companies c ON c.id = uc.company_id
		WHERE uc.user_id = $1 AND uc.company_id = $2`, u.ID, companyID).Scan(&roles, &okvedName, &u.Region)
	if errors.Is(err, pgx.ErrNoRows) {
		return errCompanyUnavailable
	}
	if err != nil {
		return err
	}
	if len(roles) == 0 {
		if c, ok := demo.CompanyByID(companyID); ok {
			roles = c.Roles
		}
	}
	def := u.Role
	if len(roles) > 0 {
		def = roles[0]
	}
	u.CompanyID, u.Company = companyID, companyTitle(companyID, okvedName)
	u.Roles = roleOptions(def, roles)
	u.Role, u.RoleTitle, u.RoleSelected = def, roleTitle(def), false
	return nil
}

func (s *Server) sessionCompanies(w http.ResponseWriter, r *http.Request, u User) {
	companies, err := s.userCompanies(r.Context(), u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, companies)
}

// selectSessionCompany меняет компанию сессии без повторного входа. Роль сбрасывается: аналитика ответит 409,
// пока роль новой компании не выбрана через POST /api/session/role.
func (s *Server) selectSessionCompany(w http.ResponseWriter, r *http.Request, u User) {
	var request struct {
		CompanyID string `json:"company_id"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.CompanyID == "" {
		httpError(w, http.StatusBadRequest, "Выберите доступную компанию")
		return
	}
	if request.CompanyID == u.CompanyID {
		writeJSON(w, u)
		return
	}
	ctx := r.Context()
	next, err := s.userByLogin(ctx, u.Login, "")
	if err == nil && request.CompanyID != next.CompanyID {
		err = s.applyCompany(ctx, &next, request.CompanyID)
	}
	if errors.Is(err, errCompanyUnavailable) {
		httpError(w, http.StatusBadRequest, "Выберите доступную компанию")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	next.Mode, next.SavedAt = u.Mode, u.SavedAt
	next.RoleSelected = false
	s.setSession(w, next)
	writeJSON(w, next)
}
