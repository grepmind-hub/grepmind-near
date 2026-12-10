package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"golang.org/x/text/unicode/norm"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

// Phase 8C.3 — multilingual search aliases.
// Query normalization is Unicode NFC + lowercase (never English stemming
// for Odia). Expansion is deliberately bounded: the original term first,
// then alias canonicals (deduped, <=6 extra), each matched with the same
// substring/word-similarity predicates as the primary term.

const maxAliasExpansions = 6

func normalizeSearchText(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(s)), " "))
}

// normalizeAliasTerm normalizes a stored/proposed alias term the same way
// queries are normalized so lookups align byte-for-byte.
func normalizeAliasTerm(s string) string {
	return normalizeSearchText(s)
}

// expandSearchTerms returns [original, ...canonicals] for the normalized
// query. Whole-query aliases win; single-token aliases fill the rest.
func expandSearchTerms(db *database.DB, r *http.Request, query string) []string {
	normalized := normalizeSearchText(query)
	if normalized == "" {
		return []string{normalized}
	}
	terms := []string{normalized}
	seen := map[string]bool{normalized: true}

	rows, err := db.QueryxContext(r.Context(), `
		SELECT canonical, max(weight) AS w FROM search_aliases
		WHERE is_active AND (
			lower(term) = $1
			OR lower(term) = ANY($2::text[])
		)
		GROUP BY canonical
		ORDER BY w DESC
		LIMIT $3
	`, normalized, pq.Array(strings.Fields(normalized)), maxAliasExpansions)
	if err != nil {
		return terms
	}
	defer rows.Close()
	for rows.Next() {
		var canonical string
		var weight int
		if err := rows.Scan(&canonical, &weight); err != nil {
			continue
		}
		canonical = normalizeSearchText(canonical)
		if canonical == "" || seen[canonical] {
			continue
		}
		seen[canonical] = true
		terms = append(terms, canonical)
		if len(terms) > maxAliasExpansions {
			break
		}
	}
	return terms
}

// matchClause builds "(col ILIKE '%'||$N||'%' OR word_similarity($N, col) > 0.35 OR ...)"
// for expansion terms starting at param index start (1-based). The primary
// term is $1 and handled by each branch's existing predicate.
func matchClause(col string, startIdx int, expansions []string) string {
	if len(expansions) == 0 {
		return ""
	}
	parts := make([]string, 0, len(expansions))
	for i := range expansions {
		p := "$" + strconv.Itoa(startIdx+i)
		parts = append(parts, col+" ILIKE '%' || "+p+" || '%'")
		parts = append(parts, "word_similarity("+p+", "+col+") > 0.35")
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// ---------- Admin alias management ----------

var aliasLocales = map[string]bool{"en": true, "or": true, "romanized": true}

type searchAliasRow struct {
	ID        string `json:"id"`
	Term      string `json:"term"`
	Locale    string `json:"locale"`
	Canonical string `json:"canonical"`
	Weight    int    `json:"weight"`
	IsActive  bool   `json:"is_active"`
}

func validateAliasInput(term, locale, canonical string, weight int, requireAll bool) string {
	if requireAll {
		if strings.TrimSpace(term) == "" || len([]rune(term)) > 80 {
			return "Term must be 1-80 characters."
		}
		if strings.TrimSpace(canonical) == "" || len([]rune(canonical)) > 80 {
			return "Canonical must be 1-80 characters."
		}
		if !aliasLocales[locale] {
			return "Locale must be en, or, or romanized."
		}
	}
	if len([]rune(term)) > 80 || len([]rune(canonical)) > 80 {
		return "Term and canonical must be at most 80 characters."
	}
	if weight < 1 || weight > 200 {
		return "Weight must be between 1 and 200."
	}
	return ""
}

func adminListSearchAliases(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	rows, err := db.QueryxContext(r.Context(), `
		SELECT id::text, term, locale, canonical, weight, is_active
		FROM search_aliases
		WHERE ($1 = '' OR lower(term) LIKE '%' || lower($1) || '%' OR lower(canonical) LIKE '%' || lower($1) || '%')
		ORDER BY lower(term), canonical
		LIMIT 200
	`, q)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to load search aliases.")
		return
	}
	defer rows.Close()
	items := []searchAliasRow{}
	for rows.Next() {
		var a searchAliasRow
		if err := rows.Scan(&a.ID, &a.Term, &a.Locale, &a.Canonical, &a.Weight, &a.IsActive); err != nil {
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read search aliases.")
			return
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to read search aliases.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": items,
		"meta": map[string]interface{}{"request_id": "admin-search-aliases", "count": len(items)},
	})
}

func adminCreateSearchAlias(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	var in struct {
		Term      string `json:"term"`
		Locale    string `json:"locale"`
		Canonical string `json:"canonical"`
		Weight    *int   `json:"weight"`
		IsActive  *bool  `json:"is_active"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid alias payload.")
		return
	}
	term := normalizeAliasTerm(in.Term)
	canonical := normalizeSearchText(in.Canonical)
	locale := strings.ToLower(strings.TrimSpace(in.Locale))
	weight := 100
	if in.Weight != nil {
		weight = *in.Weight
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	if msg := validateAliasInput(term, locale, canonical, weight, true); msg != "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
		return
	}
	var id string
	err := db.QueryRowxContext(r.Context(), `
		INSERT INTO search_aliases (term, locale, canonical, weight, is_active)
		VALUES ($1,$2,$3,$4,$5) RETURNING id::text
	`, term, locale, canonical, weight, active).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
			writeError(w, http.StatusConflict, "ALREADY_EXISTS", "This alias already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to create alias.")
		return
	}
	writeJSON(w, http.StatusCreated, envelope{
		"data": map[string]interface{}{"id": id, "term": term, "locale": locale, "canonical": canonical, "weight": weight, "is_active": active},
		"meta": map[string]string{"request_id": "admin-create-search-alias"},
	})
}

func adminUpdateSearchAlias(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid alias ID.")
		return
	}
	var in struct {
		Term      *string `json:"term"`
		Locale    *string `json:"locale"`
		Canonical *string `json:"canonical"`
		Weight    *int    `json:"weight"`
		IsActive  *bool   `json:"is_active"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid alias payload.")
		return
	}
	setParts := []string{"updated_at = now()"}
	args := []interface{}{}
	idx := 1
	add := func(expr string, v interface{}) {
		setParts = append(setParts, expr+" = $"+strconv.Itoa(idx))
		args = append(args, v)
		idx++
	}
	if in.Term != nil {
		add("term", normalizeAliasTerm(*in.Term))
	}
	if in.Locale != nil {
		loc := strings.ToLower(strings.TrimSpace(*in.Locale))
		if !aliasLocales[loc] {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Locale must be en, or, or romanized.")
			return
		}
		add("locale", loc)
	}
	if in.Canonical != nil {
		add("canonical", normalizeSearchText(*in.Canonical))
	}
	if in.Weight != nil {
		if *in.Weight < 1 || *in.Weight > 200 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Weight must be between 1 and 200.")
			return
		}
		add("weight", *in.Weight)
	}
	if in.IsActive != nil {
		add("is_active", *in.IsActive)
	}
	if len(setParts) == 1 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "No fields to update.")
		return
	}
	args = append(args, id)
	res, err := db.ExecContext(r.Context(), `UPDATE search_aliases SET `+strings.Join(setParts, ", ")+` WHERE id = $`+strconv.Itoa(idx), args...)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "duplicate") {
			writeError(w, http.StatusConflict, "ALREADY_EXISTS", "This alias already exists.")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to update alias.")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Search alias not found.")
		return
	}
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{"status": "updated"},
		"meta": map[string]string{"request_id": "admin-update-search-alias"},
	})
}
