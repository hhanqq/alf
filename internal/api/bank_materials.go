package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"alf/internal/profile"
	"alf/internal/taxonomy"
	"github.com/jackc/pgx/v5"
)

// Bounded responses always contain complete stored passages. A larger document
// is explicitly unavailable instead of presenting a silently truncated quote.
const bankMaterialMaxFragments = 256
const bankMaterialMaxBytes = 512 * 1024
const bankMaterialMaxDocs = 512

var errBankMaterialTooLarge = errors.New("bank material exceeds complete response limit")

type bankMaterialFragment struct {
	Ref    string `json:"ref"`
	Page   int    `json:"page"`
	Kind   string `json:"kind"`
	Origin string `json:"origin"` // digest is a team paraphrase, never a verbatim bank quote
	Text   string `json:"text"`
}

type bankMaterial struct {
	ID               string                 `json:"id"`
	Title            string                 `json:"title"`
	PublishedOn      string                 `json:"published_on"`
	Stale            bool                   `json:"stale"`
	SelectionReasons []string               `json:"selection_reasons"`
	Fragments        []bankMaterialFragment `json:"fragments"`
}

type bankMaterialView struct {
	CompanyID     string        `json:"company_id"`
	UserRole      string        `json:"user_role"`
	ProfileHash   string        `json:"profile_hash"`
	CorpusVersion string        `json:"corpus_version"`
	Material      *bankMaterial `json:"material,omitempty"`
}

type bankMaterialCandidate struct {
	bankMaterial
	Factors  []string
	Digest   string
	Passages int
	score    float64
}

func (s *Server) recommendedBankMaterial(w http.ResponseWriter, r *http.Request, u User) {
	out, err := s.loadBankMaterial(r.Context(), u, "")
	s.writeBankMaterial(w, r, out, err)
}

func (s *Server) bankMaterialDetail(w http.ResponseWriter, r *http.Request, u User) {
	out, err := s.loadBankMaterial(r.Context(), u, r.PathValue("id"))
	s.writeBankMaterial(w, r, out, err)
}

func (s *Server) writeBankMaterial(w http.ResponseWriter, r *http.Request, out bankMaterialView, err error) {
	w.Header().Set("Cache-Control", "private, no-cache")
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		httpError(w, http.StatusNotFound, "Материал или профиль компании не найден")
	case errors.Is(err, errBankMaterialTooLarge):
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		writeJSON(w, map[string]string{"code": "bank_material_too_large", "error": "Материал превышает предел полного ответа. Текст не сокращён; выберите другой материал."})
	case err != nil:
		s.serverError(w, r, err)
	default:
		writeJSON(w, out)
	}
}

// Empty id selects a recommendation; a concrete id opens that public corpus
// document in the active company/role context. Neither path reads news, insights,
// readiness, runs or a model. The snapshot keeps cache identity and text coherent.
func (s *Server) loadBankMaterial(ctx context.Context, u User, id string) (bankMaterialView, error) {
	out := bankMaterialView{CompanyID: u.CompanyID, UserRole: u.Role}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT features,profile_hash FROM company_profiles WHERE company_id=$1`, u.CompanyID).Scan(&raw, &out.ProfileHash)
	if err != nil {
		return out, err
	}
	var features profile.Features
	if err = json.Unmarshal(raw, &features); err != nil {
		return out, err
	}
	rows, err := tx.Query(ctx, `SELECT d.id,d.title,d.published_on::text,d.stale,d.factors,
	 coalesce((SELECT md5(string_agg(jsonb_build_array(c.id,c.page,c.kind,c.origin,md5(c.content))::text,'' ORDER BY c.id)) FROM analytics_chunks c WHERE c.doc_id=d.id),''),
	 (SELECT count(*)::integer FROM analytics_chunks c WHERE c.doc_id=d.id AND c.kind IN ('text','thesis') AND btrim(c.content)<>'')
	 FROM analytics_docs d ORDER BY d.id LIMIT $1`, bankMaterialMaxDocs+1)
	if err != nil {
		return out, err
	}
	docs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (bankMaterialCandidate, error) {
		var d bankMaterialCandidate
		err := row.Scan(&d.ID, &d.Title, &d.PublishedOn, &d.Stale, &d.Factors, &d.Digest, &d.Passages)
		return d, err
	})
	if err != nil {
		return out, err
	}
	if len(docs) > bankMaterialMaxDocs {
		return out, errBankMaterialTooLarge
	}
	h := sha256.New()
	for i := range docs {
		d := &docs[i]
		metadata, _ := json.Marshal([]any{d.ID, d.Title, d.PublishedOn, d.Stale, d.Factors, d.Digest})
		h.Write(metadata)
		d.score, d.SelectionReasons = bankMaterialRelevance(features, u.Role, d.Factors)
	}
	out.CorpusVersion = hex.EncodeToString(h.Sum(nil))[:16]
	var chosen *bankMaterialCandidate
	if id != "" {
		for i := range docs {
			if docs[i].ID == id {
				chosen = &docs[i]
				break
			}
		}
		if chosen == nil {
			return out, pgx.ErrNoRows
		}
	} else {
		slices.SortFunc(docs, func(a, b bankMaterialCandidate) int {
			if a.Stale != b.Stale {
				if a.Stale {
					return 1
				}
				return -1
			}
			if a.score != b.score {
				if a.score > b.score {
					return -1
				}
				return 1
			}
			if a.PublishedOn != b.PublishedOn {
				return strings.Compare(b.PublishedOn, a.PublishedOn)
			}
			return strings.Compare(a.ID, b.ID)
		})
		for i := range docs {
			if docs[i].score > 0 && docs[i].Passages > 0 {
				chosen = &docs[i]
				break
			}
		}
		if chosen == nil {
			return out, tx.Commit(ctx)
		}
	}
	rows, err = tx.Query(ctx, `SELECT id,page,kind,origin,content FROM analytics_chunks
	 WHERE doc_id=$1 AND kind IN ('text','thesis') AND btrim(content)<>''
	 ORDER BY CASE origin WHEN 'ocr' THEN 0 ELSE 1 END,page,id LIMIT $2`, chosen.ID, bankMaterialMaxFragments+1)
	if err != nil {
		return out, err
	}
	fragments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (bankMaterialFragment, error) {
		var fragment bankMaterialFragment
		var chunkID int64
		err := row.Scan(&chunkID, &fragment.Page, &fragment.Kind, &fragment.Origin, &fragment.Text)
		fragment.Ref = fmt.Sprintf("chunk:%d", chunkID)
		return fragment, err
	})
	if err != nil {
		return out, err
	}
	bytes := 0
	for _, fragment := range fragments {
		bytes += len(fragment.Text)
	}
	if len(fragments) > bankMaterialMaxFragments || bytes > bankMaterialMaxBytes {
		return out, errBankMaterialTooLarge
	}
	chosen.Fragments = fragments
	if chosen.SelectionReasons == nil {
		chosen.SelectionReasons = []string{}
	}
	out.Material = &chosen.bankMaterial
	return out, tx.Commit(ctx)
}

func bankMaterialRelevance(features profile.Features, role string, factors []string) (float64, []string) {
	var score float64
	reasons := []string{}
	role = taxonomy.CanonicalRole(role)
	for _, exposure := range features.Exposures {
		if exposure.Generic || exposure.Weight <= 0 || !slices.Contains(factors, exposure.Factor) {
			continue
		}
		// Older profiles can omit Generic. An explicitly generic-only basis still
		// cannot become a company-specific reason through a role multiplier.
		if len(exposure.Basis) > 0 && !slices.ContainsFunc(exposure.Basis, func(b string) bool { return b != "" && b != profile.BasisGeneric }) {
			continue
		}
		score += exposure.Weight * taxonomy.RoleWeight(role, exposure.Factor)
		for i, reason := range exposure.Reasons {
			if reason == "" || (i < len(exposure.Basis) && exposure.Basis[i] == profile.BasisGeneric) {
				continue
			}
			if !slices.Contains(reasons, reason) {
				reasons = append(reasons, reason)
			}
		}
		if len(exposure.Reasons) == 0 {
			title := taxonomy.FactorTitle[exposure.Factor]
			if title != "" {
				reasons = append(reasons, "Фактор профиля компании: "+title)
			}
		}
	}
	return score, reasons
}
