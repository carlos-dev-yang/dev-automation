// Package protocol translates authenticated HTTP requests into the common API.
// It owns no Run state, execution queue, or workflow decisions.
package protocol

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

const serverChecksResponseTimeout = 70 * time.Second

type Application interface {
	Invoke(context.Context, string, api.Request, api.Principal) (any, error)
	Control(context.Context, string, api.ControlRequest, api.Principal) (any, error)
}
type Authenticate func(context.Context, string) (api.Principal, error)
type Handler struct {
	service      Application
	authenticate Authenticate
	streams      context.Context
	stopStreams  context.CancelFunc
}

func NewHandler(service Application, authenticate Authenticate) (*Handler, error) {
	if service == nil || authenticate == nil {
		return nil, domain.ErrInvalidRequest
	}
	streams, stop := context.WithCancel(context.Background())
	return &Handler{service: service, authenticate: authenticate, streams: streams, stopStreams: stop}, nil
}
func OperatorAuth(actor, token string) (Authenticate, error) {
	if actor == "" || len(token) < 32 || strings.ContainsAny(token, " \t\r\n\x00") {
		return nil, domain.ErrInvalidRequest
	}
	digest := sha256.Sum256([]byte(token))
	return func(ctx context.Context, received string) (api.Principal, error) {
		if err := ctx.Err(); err != nil {
			return api.Principal{}, err
		}
		candidate := sha256.Sum256([]byte(received))
		if subtle.ConstantTimeCompare(digest[:], candidate[:]) != 1 {
			return api.Principal{}, domain.ErrUnauthorized
		}
		return api.Principal{Actor: actor}, nil
	}, nil
}
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	principal, err := h.principal(r)
	if err != nil {
		write(w, api.ErrorResponse("", domain.ErrUnauthorized), http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/v1/events" {
		h.streamEvents(w, r, principal)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		write(w, api.ErrorResponse("", domain.ErrUnsupported), http.StatusMethodNotAllowed)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || r.Header.Get("Content-Encoding") != "" {
		write(w, api.ErrorResponse("", domain.ErrInvalidRequest), http.StatusUnsupportedMediaType)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		var tooLarge *http.MaxBytesError
		status := http.StatusBadRequest
		if errors.As(err, &tooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		write(w, api.ErrorResponse("", domain.ErrInvalidRequest), status)
		return
	}
	ctx := r.Context()
	if (r.URL.Path == "/v1/submit" || r.URL.Path == "/v1/admin/propose-goal" || r.URL.Path == "/v1/run/observe_server_checks" || r.URL.Path == "/v1/run/accept_pr_ready") && principal.AttemptToken == "" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, serverChecksResponseTimeout)
		defer cancel()
		deadline, _ := ctx.Deadline()
		if err := http.NewResponseController(w).SetWriteDeadline(deadline); err != nil && !errors.Is(err, http.ErrNotSupported) {
			write(w, api.ErrorResponse("", domain.ErrUnsupported), http.StatusNotImplemented)
			return
		}
	}
	result, commandID, err := h.invoke(ctx, r.URL.Path, body, principal)
	if err != nil {
		failure := api.ErrorResponse(commandID, err)
		write(w, failure, statusFor(failure.Error.Code))
		return
	}
	write(w, api.Response{SchemaVersion: "v2", CommandID: commandID, Result: result}, http.StatusOK)
}
func (h *Handler) principal(r *http.Request) (api.Principal, error) {
	return AuthenticateRequest(h.authenticate, r)
}

// AuthenticateRequest is shared by JSON and official MCP HTTP transports.
func AuthenticateRequest(authenticate Authenticate, r *http.Request) (api.Principal, error) {
	if authenticate == nil {
		return api.Principal{}, domain.ErrUnauthorized
	}
	values := r.Header.Values("Authorization")
	if len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") {
		return api.Principal{}, domain.ErrUnauthorized
	}
	token := strings.TrimPrefix(values[0], "Bearer ")
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return api.Principal{}, domain.ErrUnauthorized
	}
	p, err := authenticate(r.Context(), token)
	if err != nil || (p.Actor == "") == (p.AttemptToken == "") {
		return api.Principal{}, domain.ErrUnauthorized
	}
	return p, nil
}
func (h *Handler) invoke(ctx context.Context, path string, body []byte, p api.Principal) (any, string, error) {
	if strings.HasPrefix(path, "/v1/admin/") {
		admin, ok := h.service.(interface {
			Admin(context.Context, string, api.AdminRequest, api.Principal) (any, error)
		})
		if !ok {
			return nil, "", domain.ErrUnsupported
		}
		var request api.AdminRequest
		if err := domain.DecodeStrict(body, &request); err != nil {
			return nil, "", err
		}
		result, err := admin.Admin(ctx, strings.TrimPrefix(path, "/v1/admin/"), request, p)
		return result, "", err
	}
	if strings.HasPrefix(path, "/v1/run/") {
		action := strings.TrimPrefix(path, "/v1/run/")
		if !validControlAction(action) {
			return nil, "", domain.ErrNotFound
		}
		var req api.ControlRequest
		if err := domain.DecodeStrict(body, &req); err != nil {
			return nil, "", err
		}
		result, err := h.service.Control(ctx, action, req, p)
		return result, "", err
	}
	command := strings.TrimPrefix(path, "/v1/")
	if path == command || !slices.Contains([]string{"guide", "read", "check", "submit", "report"}, command) {
		return nil, "", domain.ErrNotFound
	}
	var req api.Request
	if err := domain.DecodeStrict(body, &req); err != nil {
		return nil, "", err
	}
	result, err := h.service.Invoke(ctx, command, req, p)
	return result, req.CommandID, err
}
func statusFor(code string) int {
	switch code {
	case "unauthorized":
		return http.StatusForbidden
	case "invalid_request":
		return http.StatusBadRequest
	case "not_found":
		return http.StatusNotFound
	case "conflict", "budget_exhausted", "skill_review_required":
		return http.StatusConflict
	case "unsupported", "bundle_budget_exceeded":
		return http.StatusUnprocessableEntity
	case "kernel_unavailable":
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
func write(w http.ResponseWriter, response api.Response, status int) {
	raw, err := json.Marshal(response)
	if err != nil {
		raw = []byte(`{"schema_version":"v2","error":{"code":"internal_error","message":"response unavailable"}}`)
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	// A disconnected caller cannot roll back an already committed command.
	_, _ = w.Write(raw)
}

// WorkerAuth keeps operator and Attempt identities disjoint. The callback checks
// kernel identity; the common API authorizes each action (including receipt retries).
func WorkerAuth(operator Authenticate, authorize func(context.Context, string) error) (Authenticate, error) {
	if operator == nil || authorize == nil {
		return nil, domain.ErrInvalidRequest
	}
	return func(ctx context.Context, token string) (api.Principal, error) {
		principal, err := operator(ctx, token)
		if err == nil {
			return principal, nil
		}
		if !errors.Is(err, domain.ErrUnauthorized) {
			return api.Principal{}, err
		}
		if err := authorize(ctx, token); err != nil {
			return api.Principal{}, err
		}
		return api.Principal{AttemptToken: token}, nil
	}, nil
}
