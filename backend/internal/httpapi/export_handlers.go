package httpapi

import (
	"net/http"
	"strconv"

	"github.com/remembermewho/personal-task-tracker/backend/internal/export"
	"github.com/remembermewho/personal-task-tracker/backend/internal/timeutil"
)

func queryFlag(r *http.Request, name string, fallback bool) bool {
	switch r.URL.Query().Get(name) {
	case "1", "true":
		return true
	case "0", "false":
		return false
	}
	return fallback
}

func (s *Server) exportProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	s.writeExport(w, r, projectID)
}

func (s *Server) exportAll(w http.ResponseWriter, r *http.Request) {
	s.writeExport(w, r, 0)
}

func (s *Server) writeExport(w http.ResponseWriter, r *http.Request, projectID int64) {
	user := identity(r).User
	now := s.now()
	if !s.exportLimiter.Allow(strconv.FormatInt(user.ID, 10), now) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Слишком много выгрузок, попробуйте через минуту")
		return
	}
	sheets, err := s.store.ExportProjects(r.Context(), user.ID, projectID, queryFlag(r, "include_done", true), queryFlag(r, "include_archived", false))
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	all := projectID == 0
	buf, err := export.Build(sheets, all, user.Timezone, now)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	name := ""
	if !all {
		name = sheets[0].Project.Name
	}
	utf8Name, ascii := export.FileNames(name, all, timeutil.Today(timeutil.Location(user.Timezone), now))
	w.Header().Set("Content-Type", export.ContentType)
	w.Header().Set("Content-Disposition", export.ContentDisposition(utf8Name, ascii))
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = buf.WriteTo(w)
}
