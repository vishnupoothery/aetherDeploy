// Package http implements the REST API and static file serving for
// AetherDeploy's web UI using only the standard library.
package http

import (

	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/vishnu/aetherdeploy/internal/application"
	"github.com/vishnu/aetherdeploy/internal/delivery/middleware"
	"github.com/vishnu/aetherdeploy/internal/delivery/sse"
	"github.com/vishnu/aetherdeploy/internal/domain"
)

// Server is the HTTP delivery layer.
type Server struct {
	Log      *slog.Logger
	Auth     *application.AuthService
	Projects *application.ProjectService
	Deploys  *application.DeploymentService
	Webhooks *application.WebhookService
	Settings *application.SettingsService
	Dash     *application.DashboardService
	Hub      *sse.Hub
	FS       http.Handler // embedded web UI
}

// Routes builds the full http.Handler with middleware applied.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// Public routes.
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/webhooks/github/{projectID}", s.handleWebhook)
	mux.HandleFunc("GET /api/settings", s.handleSettings)

	// Authenticated API.
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux2 := http.NewServeMux()
		s.registerAPI(mux2)
		mux2.ServeHTTP(w, r)
	})
	mux.Handle("/api/", middleware.Auth(s.Auth, api))

	// Web UI (SPA fallback).
	mux.Handle("/", s.FS)

	return middleware.Recover(s.Log, middleware.Log(s.Log, mux))
}

func (s *Server) registerAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/me", s.handleMe)

	mux.HandleFunc("GET /api/projects", s.handleListProjects)
	mux.HandleFunc("POST /api/projects", s.handleCreateProject)
	mux.HandleFunc("GET /api/projects/{id}", s.handleGetProject)
	mux.HandleFunc("PUT /api/projects/{id}", s.handleUpdateProject)
	mux.HandleFunc("DELETE /api/projects/{id}", s.handleDeleteProject)
	mux.HandleFunc("POST /api/projects/{id}/secret", s.handleRegenerateSecret)
	mux.HandleFunc("POST /api/projects/{id}/deploy", s.handleManualDeploy)
	mux.HandleFunc("GET /api/projects/{id}/deployments", s.handleProjectDeployments)

	mux.HandleFunc("GET /api/deployments", s.handleListDeployments)
	mux.HandleFunc("GET /api/deployments/{id}", s.handleGetDeployment)
	mux.HandleFunc("GET /api/deployments/{id}/logs", s.handleDeploymentLogs)
	mux.HandleFunc("GET /api/deployments/{id}/logs/export", s.handleLogExport)
	mux.HandleFunc("GET /api/deployments/{id}/logs/stream", s.handleLogStream)
	mux.HandleFunc("POST /api/deployments/{id}/retry", s.handleRetryDeployment)
	mux.HandleFunc("POST /api/deployments/{id}/cancel", s.handleCancelDeployment)

	mux.HandleFunc("GET /api/webhooks/events", s.handleListEvents)

	mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
}

// ------------------------------ helpers -----------------------------

func pathID(r *http.Request) (int64, error) {
	v := r.PathValue("id")
	if v == "" {
		return 0, errors.New("missing id")
	}
	return strconv.ParseInt(v, 10, 64)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	middleware.JSON(w, status, v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeErr(w http.ResponseWriter, err error, notFound bool) {
	if notFound {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func parseBody(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

// handleHealth is the liveness endpoint.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "aetherdeploy"})
}

// handleLogin exchanges credentials for a JWT.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := parseBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	token, err := s.Auth.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

// handleMe returns the authenticated user.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	claims := middleware.ClaimsFrom(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"username": claims.Username,
		"user_id":  claims.UserID,
		"role":     claims.Role,
	})
}

// handleSettings returns runtime information.
func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	info, err := s.Settings.Info(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// ------------------------------ projects ------------------------------

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.Projects.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if projects == nil {
		projects = []*domain.Project{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var p domain.Project
	if err := parseBody(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	claims := middleware.ClaimsFrom(r.Context())
	if claims != nil {
		p.CreatedBy = claims.UserID
	}
	created, err := s.Projects.Create(r.Context(), &p)
	if err != nil {
		writeErr(w, err, false)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	p, err := s.Projects.Get(r.Context(), id)
	if err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	var p domain.Project
	if err := parseBody(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}
	p.ID = id
	if err := s.Projects.Update(r.Context(), &p); err != nil {
		writeErr(w, err, false)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	if err := s.Projects.Delete(r.Context(), id); err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRegenerateSecret(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	secret, err := s.Projects.RegenerateSecret(r.Context(), id)
	if err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"webhook_secret": secret})
}

func (s *Server) handleManualDeploy(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	var req struct {
		Ref string `json:"ref"`
	}
	_ = parseBody(r, &req)
	d, err := s.Deploys.DeployNow(r.Context(), id, req.Ref)
	if err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
	writeJSON(w, http.StatusAccepted, d)
}

func (s *Server) handleProjectDeployments(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	limit, offset := pagination(r)
	deployments, _, err := s.Deploys.List(r.Context(), id, "", limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deployments": deployments})
}

// ---------------------------- deployments ----------------------------

func (s *Server) handleListDeployments(w http.ResponseWriter, r *http.Request) {
	limit, offset := pagination(r)
	projectID := int64(0)
	if v := r.URL.Query().Get("project_id"); v != "" {
		projectID, _ = strconv.ParseInt(v, 10, 64)
	}
	status := domain.DeploymentStatus(r.URL.Query().Get("status"))
	deployments, count, err := s.Deploys.List(r.Context(), projectID, status, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deployments": deployments,
		"count":       count,
		"limit":       limit,
		"offset":      offset,
	})
}

func (s *Server) handleGetDeployment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}
	d, err := s.Deploys.Get(r.Context(), id)
	if err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleDeploymentLogs(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}
	afterSeq := int64(0)
	if v := r.URL.Query().Get("after"); v != "" {
		afterSeq, _ = strconv.ParseInt(v, 10, 64)
	}
	limit := 2000
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	logs, err := s.Deploys.Logs(r.Context(), id, afterSeq, limit)
	if err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
	if logs == nil {
		logs = []*domain.DeploymentLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) handleLogExport(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="deployment-`+strconv.FormatInt(id, 10)+`.log"`)
	if err := s.Deploys.ExportLogs(r.Context(), id, func(stream, line string) {
		_, _ = w.Write([]byte("[" + stream + "] " + line + "\n"))
	}); err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
}

func (s *Server) handleLogStream(w http.ResponseWriter, r *http.Request) {
	s.Hub.ServeHTTP(w, r)
}

func (s *Server) handleRetryDeployment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}
	d, err := s.Deploys.Retry(r.Context(), id)
	if err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
	writeJSON(w, http.StatusAccepted, d)
}

func (s *Server) handleCancelDeployment(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}
	if err := s.Deploys.Cancel(r.Context(), id); err != nil {
		writeErr(w, err, errors.Is(err, application.ErrNotFound))
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// ------------------------------ webhooks ------------------------------

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(r.PathValue("projectID"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	deliveryID := r.Header.Get("X-GitHub-Delivery")
	if deliveryID == "" {
		deliveryID = "manual"
	}
	signature := r.Header.Get("X-Hub-Signature-256")
	if signature == "" {
		signature = r.Header.Get("X-Hub-Signature")
	}
	body := make([]byte, 5<<20)
	n, err := r.Body.Read(body)
	if err != nil && err.Error() != "EOF" {
		writeError(w, http.StatusBadRequest, "read body: "+err.Error())
		return
	}
	payload := body[:n]
	result, err := s.Webhooks.HandlePush(r.Context(), projectID, deliveryID, signature, payload)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	limit, offset := pagination(r)
	projectID := int64(0)
	if v := r.URL.Query().Get("project_id"); v != "" {
		projectID, _ = strconv.ParseInt(v, 10, 64)
	}
	events, err := s.Webhooks.Events(r.Context(), projectID, limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if events == nil {
		events = []*domain.WebhookEvent{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": events})
}

// ------------------------------ dashboard ------------------------------

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	data, err := s.Dash.Summary(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func pagination(r *http.Request) (limit, offset int) {
	limit = 50
	offset = 0
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	return limit, offset
}

var _ = strings.TrimSpace