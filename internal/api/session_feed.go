package api

import (
	"net/http"
)

// sessionFeed returns separate authorized company/role slices, never a synthetic
// group profile. Reading the portfolio does not change cookies or start ML.
func (s *Server) sessionFeed(w http.ResponseWriter, r *http.Request, u User) {
	identity, err := s.userByLogin(r.Context(), u.Login, "")
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	choices, err := s.userCompanies(r.Context(), u)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	type companyFeed struct {
		sessionCompany
		Role string     `json:"role"`
		Feed []feedItem `json:"feed"`
	}
	result := make([]companyFeed, 0, len(choices))
	for _, choice := range choices {
		selected := identity
		if choice.ID != identity.CompanyID {
			if err = s.applyCompany(r.Context(), &selected, choice.ID); err != nil {
				s.serverError(w, r, err)
				return
			}
		}
		if selected.allows(u.Role) {
			selected.Role = u.Role
			selected.RoleTitle = roleTitle(u.Role)
		}
		selected.Mode, selected.SavedAt = u.Mode, u.SavedAt
		items, err := s.feedItems(r.Context(), selected, queryInt(r, "limit", 20, 100), feedSelection{})
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		if items == nil {
			items = []feedItem{}
		}
		result = append(result, companyFeed{choice, selected.Role, items})
	}
	writeJSON(w, map[string]any{"companies": result})
}
