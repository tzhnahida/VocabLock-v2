package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/tzhnahida/VocabLock/internal/api/mock"
	"github.com/tzhnahida/VocabLock/internal/db"
	"github.com/tzhnahida/VocabLock/internal/log"
)

// handleGrammarPointsList returns grammar points for the active language.
func (s *Server) handleGrammarPointsList(w http.ResponseWriter, r *http.Request) {
	if s.Mock {
		mock.HandleGrammarPointsList(w, r, s.Config.App.ActiveLang)
		return
	}
	if s.DB == nil {
		writeError(w, 500, "database not available")
		return
	}
	lang := r.URL.Query().Get("language")
	if lang == "" {
		lang = s.Config.App.ActiveLang
	}
	log.Debug("grammar", "list: lang=%s", lang)

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	points, total, err := s.DB.ListGrammarPoints(lang, limit, offset)
	if err != nil {
		writeError(w, 500, "list grammar points: "+err.Error())
		return
	}
	if points == nil {
		points = []*db.GrammarPoint{}
	}
	writeJSON(w, map[string]interface{}{
		"grammar_points": points,
		"total":          total,
	})
}

// handleGrammarPointsExpand asks the AI to add grammar points for the active
// language. The library uses this as a retry when the vault has words but no
// grammar (older vaults were bootstrapped before grammar generation existed).
func (s *Server) handleGrammarPointsExpand(w http.ResponseWriter, r *http.Request) {
	if s.Mock {
		writeError(w, 503, "AI expansion is unavailable in mock mode")
		return
	}
	if s.DB == nil {
		writeError(w, 500, "database not available")
		return
	}
	lang := s.Config.App.ActiveLang
	if lang == "" {
		writeError(w, 400, "no active language")
		return
	}
	if s.AI() == nil {
		writeError(w, 503, "AI is not configured")
		return
	}
	if s.Config == nil || !langHasGrammarType(lang, s.Config) {
		writeError(w, 400, "grammar is not enabled for this language")
		return
	}
	count, _ := strconv.Atoi(r.URL.Query().Get("count"))
	if count <= 0 || count > 5 {
		count = 3
	}
	if !s.startGrammarExpansion(lang, count, false) {
		w.WriteHeader(202)
		writeJSON(w, map[string]interface{}{
			"started": false,
			"reason":  "grammar expansion is already running",
		})
		return
	}
	log.Info("grammar", "expansion requested: lang=%s count=%d", lang, count)
	w.WriteHeader(202)
	writeJSON(w, map[string]interface{}{
		"started": true,
		"count":   count,
	})
}

// handleGrammarPointCreate creates a new grammar point.
func (s *Server) handleGrammarPointCreate(w http.ResponseWriter, r *http.Request) {
	if s.DB == nil {
		writeError(w, 500, "database not available")
		return
	}
	var gp db.GrammarPoint
	if err := readJSON(r, &gp); err != nil {
		writeError(w, 400, "invalid request body")
		return
	}
	if gp.Language == "" {
		gp.Language = s.Config.App.ActiveLang
	}
	gp.Title = strings.TrimSpace(gp.Title)
	if gp.Title == "" {
		writeError(w, 400, "grammar point title is required")
		return
	}
	log.Debug("grammar", "create: title=%s lang=%s", gp.Title, gp.Language)
	id, ok, err := s.insertGrammarPointUnique(&gp)
	if err != nil {
		writeError(w, 500, "create grammar point: "+err.Error())
		return
	}
	if !ok {
		writeError(w, 409, "grammar point already exists")
		return
	}
	gp.ID = id
	writeJSON(w, gp)
}

// handleGrammarPointUpdate updates an existing grammar point.
// Only user-editable fields are applied; SM-2 state is preserved.
func (s *Server) handleGrammarPointUpdate(w http.ResponseWriter, r *http.Request) {
	if s.DB == nil {
		writeError(w, 500, "database not available")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "invalid id")
		return
	}

	log.Debug("grammar", "update: id=%d", id)

	existing, err := s.DB.GetGrammarPoint(id)
	if err != nil {
		writeError(w, 404, "grammar point not found")
		return
	}

	var req struct {
		Title       *string `json:"title"`
		Explanation *string `json:"explanation"`
		Example     *string `json:"example"`
		Detail      *string `json:"detail"`
		Language    *string `json:"language"`
		Source      *string `json:"source"`
		Status      *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, 400, "invalid request body")
		return
	}

	oldTitle, oldLang := existing.Title, existing.Language
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			writeError(w, 400, "grammar point title is required")
			return
		}
		existing.Title = title
	}
	if req.Explanation != nil {
		existing.Explanation = *req.Explanation
	}
	if req.Example != nil {
		existing.Example = *req.Example
	}
	if req.Detail != nil {
		existing.Detail = *req.Detail
	}
	if req.Language != nil {
		existing.Language = *req.Language
	}
	if req.Source != nil {
		existing.Source = *req.Source
	}
	if req.Status != nil {
		existing.Status = *req.Status
	}

	if (normalizeGrammarTitle(existing.Title) != normalizeGrammarTitle(oldTitle) || existing.Language != oldLang) &&
		s.grammarTitleTakenExcept(existing.Language, existing.Title, existing.ID) {
		writeError(w, 409, "grammar point already exists")
		return
	}

	if err := s.DB.UpdateGrammarPoint(existing); err != nil {
		writeError(w, 500, "update grammar point: "+err.Error())
		return
	}
	writeJSON(w, map[string]interface{}{"updated": true, "id": id})
}

// handleGrammarPointDelete deletes a grammar point.
func (s *Server) handleGrammarPointDelete(w http.ResponseWriter, r *http.Request) {
	if s.DB == nil {
		writeError(w, 500, "database not available")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "invalid id")
		return
	}
	log.Debug("grammar", "delete: id=%d", id)
	if err := s.DB.DeleteGrammarPoint(id); err != nil {
		writeError(w, 500, "delete grammar point: "+err.Error())
		return
	}
	writeJSON(w, map[string]interface{}{"deleted": true, "id": id})
}
