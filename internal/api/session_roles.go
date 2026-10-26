package api

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"alf/internal/demo"
	"alf/internal/taxonomy"
)

// The signed session contains personalization only. Identity and company are
// reloaded from users and cannot be changed by a role selection.
type sessionState struct {
	Login     string     `json:"login"`
	CompanyID string     `json:"company_id"`
	Role      string     `json:"role,omitempty"`
	Selected  bool       `json:"selected"`
	Mode      string     `json:"mode,omitempty"`
	SavedAt   *time.Time `json:"saved_at,omitempty"`
}

// decodeSession разбирает сессию формата v1 — часть cookie после префикса «v1:».
func decodeSession(encoded string) (sessionState, error) {
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	var state sessionState
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Login == "" || state.CompanyID == "" || (state.Selected && state.Role == "") {
		return state, errors.New("bad session context")
	}
	var valid bool
	state.Mode, valid = sessionMode(state.Mode)
	if !valid || (state.Mode == modeSaved && state.SavedAt == nil) {
		return state, errors.New("bad session mode")
	}
	return state, nil
}

func (s *Server) setSession(w http.ResponseWriter, u User) {
	mode, _ := sessionMode(u.Mode)
	setUserMode(&u, mode)
	raw, _ := json.Marshal(sessionState{Login: u.Login, CompanyID: u.CompanyID, Role: u.Role, Selected: u.RoleSelected, Mode: u.Mode, SavedAt: u.SavedAt})
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: s.seal(purposeSession, "v1:"+base64.RawURLEncoding.EncodeToString(raw)), Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 3600,
	})
}

type companyChoice struct {
	ID     string `json:"id"`
	Login  string `json:"login"`
	Title  string `json:"title"`
	Region string `json:"region,omitempty"`
}

func (s *Server) listCompanies(w http.ResponseWriter, r *http.Request) {
	companies := make([]companyChoice, 0, len(demo.Companies))
	for _, c := range demo.Companies {
		var region string
		var available bool
		err := s.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users u WHERE u.login=$1 AND u.company_id=$2 AND u.password_hash IS NOT NULL AND u.disabled_at IS NULL), coalesce((SELECT region FROM companies WHERE id=$2), '')`, c.Login, c.ID).Scan(&available, &region)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if available {
			companies = append(companies, companyChoice{ID: c.ID, Login: c.Login, Title: c.Title, Region: region})
		}
	}
	writeJSON(w, companies)
}

type roleChoice struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (s *Server) sessionRoles(w http.ResponseWriter, _ *http.Request, u User) {
	// Порядок демо-компании, затем остальные разрешённые пользователю роли (users.roles и роль по умолчанию):
	// список совпадает с тем, что примет POST /api/session/role.
	ids := demo.RolesFor(u.CompanyID, u.Role)
	for _, o := range u.Roles {
		if !slices.Contains(ids, o.Code) {
			ids = append(ids, o.Code)
		}
	}
	roles := make([]roleChoice, 0, len(ids))
	for _, id := range ids {
		if !u.allows(id) {
			continue
		}
		roles = append(roles, roleChoice{ID: id, Title: roleTitle(id),
			Description: cmp.Or(demo.RoleDescription[id], taxonomy.RoleSummary[id])})
	}
	response := struct {
		Roles    []roleChoice `json:"roles"`
		Selected string       `json:"selected,omitempty"`
	}{Roles: roles}
	if u.RoleSelected {
		response.Selected = u.Role
	}
	writeJSON(w, response)
}

func (s *Server) selectSessionRole(w http.ResponseWriter, r *http.Request, u User) {
	var request struct {
		Role string `json:"role"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || !u.allows(request.Role) {
		httpError(w, http.StatusBadRequest, "Выберите доступную роль компании")
		return
	}
	u.Role, u.RoleTitle, u.RoleSelected = request.Role, roleTitle(request.Role), true
	s.setSession(w, u)
	writeJSON(w, u)
}
