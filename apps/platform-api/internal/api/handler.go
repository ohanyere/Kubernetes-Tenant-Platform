package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.invalid/kubernetes-tenant-platform/platform-api/internal/authz"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/problem"
)

type TenantService interface {
	List(context.Context, authz.Principal, ListRequest) (ListResponse, error)
	Get(context.Context, authz.Principal, string) (TenantDetail, error)
	Create(context.Context, authz.Principal, CreateRequest, string) (MutationResponse, error)
	Update(context.Context, authz.Principal, string, UpdateRequest, string) (MutationResponse, error)
	Delete(context.Context, authz.Principal, string, DeleteRequest, string) (MutationResponse, error)
}
type ActivityService interface {
	List(context.Context, authz.Principal, ActivityRequest) (ActivityResponse, error)
	Health(context.Context) error
}
type Readiness func(context.Context) error
type Handler struct {
	tenants        TenantService
	activityStore  ActivityService
	authenticator  authz.Authenticator
	authorizer     authz.Authorizer
	ready          Readiness
	bodyLimit      int64
	requestTimeout time.Duration
	logger         *slog.Logger
}

func NewHandler(t TenantService, activity ActivityService, a authz.Authenticator, z authz.Authorizer, ready Readiness, bodyLimit int64, timeout time.Duration, logger *slog.Logger) http.Handler {
	h := &Handler{t, activity, a, z, ready, bodyLimit, timeout, logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /readyz", h.readiness)
	mux.HandleFunc("GET /api/v1/viewer", h.viewer)
	mux.HandleFunc("GET /api/v1/profiles", h.profiles)
	mux.HandleFunc("GET /api/v1/activity", h.activity)
	mux.HandleFunc("GET /api/v1/platform-health", h.platformHealth)
	mux.HandleFunc("GET /api/v1/tenants", h.list)
	mux.HandleFunc("POST /api/v1/tenants", h.create)
	mux.HandleFunc("GET /api/v1/tenants/{name}", h.get)
	mux.HandleFunc("PATCH /api/v1/tenants/{name}", h.update)
	mux.HandleFunc("POST /api/v1/tenants/{name}/deletion-requests", h.delete)
	return h.middleware(mux)
}

type ctxKey int

const (
	principalKey ctxKey = iota
	requestIDKey
)

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func (h *Handler) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			var b [12]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		ctx, cancel := context.WithTimeout(r.Context(), h.requestTimeout)
		defer cancel()
		ctx = context.WithValue(ctx, requestIDKey, id)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			p, err := h.authenticator.Authenticate(r)
			if err != nil {
				h.writeError(w, r, err)
				return
			}
			ctx = context.WithValue(ctx, principalKey, p)
		}
		rw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(rw, r.WithContext(ctx))
		h.logger.Info("HTTP request completed", "request_id", id, "method", r.Method, "route", routeLabel(r), "status", rw.status, "duration_ms", time.Since(start).Milliseconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(s int) { w.status = s; w.ResponseWriter.WriteHeader(s) }
func routeLabel(r *http.Request) string {
	if r.Pattern != "" {
		return r.Pattern
	}
	return r.URL.Path
}
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	h.write(w, 200, map[string]string{"status": "ok"})
}
func (h *Handler) readiness(w http.ResponseWriter, r *http.Request) {
	if err := h.ready(r.Context()); err != nil {
		h.writeError(w, r, problem.New(503, "dependency_unavailable", "The Kubernetes API is unavailable."))
		return
	}
	h.write(w, 200, map[string]string{"status": "ready"})
}
func principal(r *http.Request) authz.Principal {
	return r.Context().Value(principalKey).(authz.Principal)
}
func (h *Handler) viewer(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	h.write(w, 200, map[string]any{"role": p.Role, "displayName": p.DisplayName, "teams": p.Teams, "canCreateTenant": p.Actions[authz.TenantCreate], "canEditTenant": p.Actions[authz.TenantUpdate], "canDeleteTenant": p.Actions[authz.TenantDeleteRequest], "canViewAdvanced": p.Actions[authz.TenantDeleteApprove], "canViewAudit": p.Actions[authz.AuditRead], "canViewPlatformHealth": p.Actions[authz.HealthRead]})
}
func (h *Handler) profiles(w http.ResponseWriter, r *http.Request) {
	if e := h.authorizer.Authorize(r.Context(), principal(r), authz.ProfileRead, ""); e != nil {
		h.writeError(w, r, e)
		return
	}
	h.write(w, 200, profileCatalog())
}
func (h *Handler) activity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	size, _ := strconv.Atoi(q.Get("pageSize"))
	from, err := parseOptionalTime(q.Get("from"))
	if err != nil {
		h.writeError(w, r, problem.Validation("from must be an RFC3339 timestamp."))
		return
	}
	to, err := parseOptionalTime(q.Get("to"))
	if err != nil {
		h.writeError(w, r, problem.Validation("to must be an RFC3339 timestamp."))
		return
	}
	v, e := h.activityStore.List(r.Context(), principal(r), ActivityRequest{TenantName: q.Get("tenantId"), Team: q.Get("team"), Environment: q.Get("environment"), Category: q.Get("category"), EventType: q.Get("eventType"), Cursor: q.Get("cursor"), From: from, To: to, PageSize: size})
	if e != nil {
		h.writeError(w, r, e)
		return
	}
	h.write(w, 200, v)
}
func parseOptionalTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, value)
}
func (h *Handler) platformHealth(w http.ResponseWriter, r *http.Request) {
	if e := h.authorizer.Authorize(r.Context(), principal(r), authz.HealthRead, ""); e != nil {
		h.writeError(w, r, e)
		return
	}
	eventStoreAvailable := h.activityStore.Health(r.Context()) == nil
	status := "Healthy"
	if !eventStoreAvailable {
		status = "Impaired"
	}
	h.write(w, 200, map[string]any{"status": status, "eventStoreAvailable": eventStoreAvailable, "controllerAvailable": true, "reconciliationSuccessPercent": 0, "failuresLastHour": 0, "ownershipConflicts": 0, "mutationsLastHour": 0, "queueDepth": 0, "updatedAt": time.Now().UTC()})
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	size, _ := strconv.Atoi(q.Get("pageSize"))
	if size == 0 {
		size = 20
	}
	req := ListRequest{Search: q.Get("search"), Team: q.Get("team"), Environment: q.Get("environment"), Phases: q["phase"], ResourceProfiles: q["resourceProfile"], NetworkProfiles: q["networkProfile"], AccessProfiles: q["accessProfile"], Cursor: q.Get("cursor"), PageSize: size, SortField: q.Get("sortField"), SortDirection: q.Get("sortDirection")}
	if req.SortField == "" {
		req.SortField = "updatedAt"
	}
	if req.SortDirection == "" {
		req.SortDirection = "desc"
	}
	v, e := h.tenants.List(r.Context(), principal(r), req)
	if e != nil {
		h.writeError(w, r, e)
		return
	}
	h.write(w, 200, v)
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	v, e := h.tenants.Get(r.Context(), principal(r), r.PathValue("name"))
	if e != nil {
		h.writeError(w, r, e)
		return
	}
	h.write(w, 200, v)
}
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req CreateRequest
	if e := h.decode(w, r, &req); e != nil {
		h.writeError(w, r, e)
		return
	}
	v, e := h.tenants.Create(r.Context(), principal(r), req, r.Header.Get("Idempotency-Key"))
	if e != nil {
		h.writeError(w, r, e)
		return
	}
	h.write(w, 202, v)
}
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var req UpdateRequest
	if e := h.decode(w, r, &req); e != nil {
		h.writeError(w, r, e)
		return
	}
	v, e := h.tenants.Update(r.Context(), principal(r), r.PathValue("name"), req, r.Header.Get("Idempotency-Key"))
	if e != nil {
		h.writeError(w, r, e)
		return
	}
	h.write(w, 202, v)
}
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	var req DeleteRequest
	if e := h.decode(w, r, &req); e != nil {
		h.writeError(w, r, e)
		return
	}
	v, e := h.tenants.Delete(r.Context(), principal(r), r.PathValue("name"), req, r.Header.Get("Idempotency-Key"))
	if e != nil {
		h.writeError(w, r, e)
		return
	}
	h.write(w, 202, v)
}
func (h *Handler) decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, h.bodyLimit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return problem.Validation("The JSON request body is invalid.")
	}
	return nil
}
func (h *Handler) write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	p := problem.Translate(err)
	p.Problem.RequestID = requestID(r)
	h.write(w, p.Status, p.Problem)
}
func requestID(r *http.Request) string { v, _ := r.Context().Value(requestIDKey).(string); return v }
