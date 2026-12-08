package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/remembermewho/personal-task-tracker/backend/internal/auth"
	"github.com/remembermewho/personal-task-tracker/backend/internal/store"
)

const inviteTTL = 7 * 24 * time.Hour

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	members, err := s.store.ListMembers(r.Context(), identity(r).User.ID, projectID)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, members)
}

func (s *Server) addMember(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	var req struct {
		Login string `json:"login"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	user := identity(r).User
	now := s.now()
	if !s.memberLimiter.Allow(strconv.FormatInt(user.ID, 10), now) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток, подождите минуту")
		return
	}
	login := strings.TrimSpace(req.Login)
	if login == "" {
		badRequest(w, "Введите логин")
		return
	}
	member, err := s.store.AddMemberByLogin(r.Context(), user.ID, projectID, login, now)
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if project, err := s.store.GetProject(r.Context(), user.ID, projectID); err == nil {
		s.notifyAsync(func(ctx context.Context) { s.collab.MemberAdded(ctx, user, project, member.UserID) })
	}
	writeJSON(w, http.StatusCreated, member)
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	memberID, ok := pathID(r, "userID")
	if !ok {
		notFoundError(w)
		return
	}
	if err := s.store.RemoveMember(r.Context(), identity(r).User.ID, projectID, memberID); err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}

func (s *Server) leaveProject(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	if err := s.store.LeaveProject(r.Context(), identity(r).User.ID, projectID); err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}

type inviteResponse struct {
	Invite *store.Invite `json:"invite"`
	URL    string        `json:"url,omitempty"`
}

func (s *Server) getInvite(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	invite, err := s.store.ActiveInvite(r.Context(), identity(r).User.ID, projectID, s.now())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inviteResponse{Invite: invite})
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	token, err := auth.NewToken()
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	now := s.now()
	invite, err := s.store.CreateInvite(r.Context(), identity(r).User.ID, projectID, s.hasher.Hash(token), now, now.Add(inviteTTL))
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, inviteResponse{Invite: &invite, URL: s.appURL + "/invite/" + token})
}

func (s *Server) revokeInvite(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(r, "id")
	if !ok {
		notFoundError(w)
		return
	}
	if err := s.store.RevokeInvite(r.Context(), identity(r).User.ID, projectID, s.now()); err != nil {
		s.storeError(w, r, err)
		return
	}
	noContent(w)
}

func inviteToken(r *http.Request) string {
	token := chi.URLParam(r, "token")
	if len(token) == 0 || len(token) > 128 {
		return ""
	}
	return token
}

func (s *Server) inviteInfo(w http.ResponseWriter, r *http.Request) {
	token := inviteToken(r)
	if token == "" {
		s.storeError(w, r, store.ErrInviteInvalid)
		return
	}
	info, err := s.store.InviteInfo(r.Context(), identity(r).User.ID, s.hasher.Hash(token), s.now())
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request) {
	token := inviteToken(r)
	if token == "" {
		s.storeError(w, r, store.ErrInviteInvalid)
		return
	}
	user := identity(r).User
	info, joined, err := s.store.AcceptInvite(r.Context(), user.ID, s.hasher.Hash(token), s.now())
	var limit *store.LimitError
	if errors.As(err, &limit) {
		writeLimit(w, limit, true)
		return
	}
	if err != nil {
		s.storeError(w, r, err)
		return
	}
	if joined {
		s.notifyAsync(func(ctx context.Context) { s.collab.MemberJoined(ctx, user, info) })
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) notifyAsync(fn func(ctx context.Context)) {
	if s.collab == nil {
		return
	}
	s.runBackground(fn)
}
