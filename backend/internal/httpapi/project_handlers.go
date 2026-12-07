package httpapi

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const defaultProjectColor = "#0ea5e9"

func validName(name string) bool {
	n := runeLen(name)
	return n >= 1 && n <= 100
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjects(r.Context(), identity(r).User.ID)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Color    string `json:"color"`
		IsShared bool   `json:"is_shared"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if !validName(name) {
		badRequest(w, "Название: от 1 до 100 символов")
		return
	}
	color := strings.TrimSpace(req.Color)
	if color == "" {
		color = defaultProjectColor
	}
	if !colorPattern.MatchString(color) {
		badRequest(w, "Цвет должен быть в формате #RRGGBB")
		return
	}
	project, err := s.store.CreateProjectShared(r.Context(), identity(r).User.ID, name, strings.ToLower(color), req.IsShared)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, project)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	var req struct {
		Name     *string `json:"name"`
		Color    *string `json:"color"`
		Archived *bool   `json:"archived"`
		Position *int    `json:"position"`
		IsShared *bool   `json:"is_shared"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Name = trimmed(req.Name)
	req.Color = trimmed(req.Color)
	if req.Name != nil && !validName(*req.Name) {
		badRequest(w, "Название: от 1 до 100 символов")
		return
	}
	if req.Color != nil {
		if !colorPattern.MatchString(*req.Color) {
			badRequest(w, "Цвет должен быть в формате #RRGGBB")
			return
		}
		lower := strings.ToLower(*req.Color)
		req.Color = &lower
	}
	project, err := s.store.UpdateProject(r.Context(), identity(r).User.ID, projectID, store.ProjectUpdate{
		Name:     req.Name,
		Color:    req.Color,
		Archived: req.Archived,
		Position: req.Position,
		IsShared: req.IsShared,
	})
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	if err := s.store.DeleteProject(r.Context(), identity(r).User.ID, projectID); err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}
