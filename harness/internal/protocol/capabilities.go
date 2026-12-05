package protocol

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/capability"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/skillset"
)

var _ capability.Service = (*HTTPClient)(nil)

func (s *Server) registerCapabilityRoutes() {
	// 5 Canonical Narrow Doors
	s.mux.HandleFunc("POST /v1/guide", s.handleGuide)
	s.mux.HandleFunc("POST /v1/check", s.handleCapabilityVerify)
	s.mux.HandleFunc("POST /v1/submit", s.handleSubmit)
	s.mux.HandleFunc("POST /v1/read", s.handleRead)
	s.mux.HandleFunc("POST /v1/report", s.handleReport)
	s.mux.HandleFunc("POST /v1/report/triage", s.handleReportTriage)

	// Legacy-compatible capability endpoints
	s.mux.HandleFunc("GET /v1/capabilities/catalog", s.handleCapabilityCatalog)
	s.mux.HandleFunc("POST /v1/capabilities/deliver", s.handleCapabilityDeliver)
	s.mux.HandleFunc("POST /v1/capabilities/reference", s.handleCapabilityReference)
	s.mux.HandleFunc("POST /v1/capabilities/verify", s.handleCapabilityVerify)
	s.mux.HandleFunc("POST /v1/capabilities/evolve", s.handleCapabilityReportFeedback)
	s.mux.HandleFunc("GET /v1/capabilities/evolve", s.handleCapabilityListFeedback)
}

func (s *Server) requireCapabilities(w http.ResponseWriter, r *http.Request) bool {
	if !s.authorize(w, r) {
		return false
	}
	if s.capabilities == nil {
		writeJSONError(w, http.StatusNotImplemented, "capability service is not configured")
		return false
	}
	return true
}

func writeCapabilityError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, capability.ErrInvalidInput),
		errors.Is(err, skillset.ErrInvalidDomain),
		errors.Is(err, skillset.ErrInvalidChannel),
		errors.Is(err, skillset.ErrInvalidDetail),
		errors.Is(err, skillset.ErrInvalidReferencePath):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, capability.ErrProjectOutsideAllowed):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, skillset.ErrSkillNotFound),
		errors.Is(err, skillset.ErrReferenceNotFound),
		errors.Is(err, capability.ErrReportNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, capability.ErrStoreUnavailable):
		writeJSONError(w, http.StatusServiceUnavailable, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, err.Error())
	}
}

// --- 5 Canonical Narrow Door Handlers ---

func (s *Server) handleGuide(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.GuideInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	if strings.TrimSpace(req.Caller) == "" {
		req.Caller = "http-guide"
	}
	out, err := s.capabilities.Guide(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.SubmitInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	if strings.TrimSpace(req.Caller) == "" {
		req.Caller = "http-submit"
	}
	out, err := s.capabilities.Submit(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRead(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.ReadInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	out, err := s.capabilities.Read(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.ReportInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	out, err := s.capabilities.Report(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReportTriage(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.TriageInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	out, err := s.capabilities.TriageReport(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// --- Legacy-Compatible Handlers ---

func (s *Server) handleCapabilityCatalog(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	channel := strings.TrimSpace(r.URL.Query().Get("channel"))
	cat, err := s.capabilities.Catalog(r.Context(), channel)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

func (s *Server) handleCapabilityDeliver(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.DeliverInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	if strings.TrimSpace(req.Caller) == "" {
		req.Caller = "http"
	}
	out, err := s.capabilities.Deliver(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCapabilityReference(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.ReferenceInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	out, err := s.capabilities.ReadReference(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCapabilityVerify(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.VerifyInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	if strings.TrimSpace(req.Caller) == "" {
		req.Caller = "http-check"
	}
	out, err := s.capabilities.Verify(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCapabilityReportFeedback(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	defer r.Body.Close()
	var req capability.FeedbackInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid json payload: %v", err))
		return
	}
	out, err := s.capabilities.ReportFeedback(r.Context(), req)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleCapabilityListFeedback(w http.ResponseWriter, r *http.Request) {
	if !s.requireCapabilities(w, r) {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit := 30
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := s.capabilities.ListFeedback(r.Context(), status, limit)
	if err != nil {
		writeCapabilityError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
	})
}

// --- HTTPClient capability.Service implementation ---

func (c *HTTPClient) doJSON(ctx context.Context, method, path string, in, out any) error {
	var bodyReader io.Reader
	if in != nil {
		payload, err := json.Marshal(in)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c.applyAuth(req)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("capability %s %s failed (%d): %s", method, path, res.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode capability response: %w", err)
		}
	}
	return nil
}

func (c *HTTPClient) Guide(ctx context.Context, req capability.GuideInput) (capability.GuideOutput, error) {
	var out capability.GuideOutput
	err := c.doJSON(ctx, http.MethodPost, "/v1/guide", req, &out)
	return out, err
}

func (c *HTTPClient) Submit(ctx context.Context, req capability.SubmitInput) (capability.SubmitOutput, error) {
	var out capability.SubmitOutput
	err := c.doJSON(ctx, http.MethodPost, "/v1/submit", req, &out)
	return out, err
}

func (c *HTTPClient) Read(ctx context.Context, req capability.ReadInput) (capability.ReadOutput, error) {
	var out capability.ReadOutput
	err := c.doJSON(ctx, http.MethodPost, "/v1/read", req, &out)
	return out, err
}

func (c *HTTPClient) Report(ctx context.Context, req capability.ReportInput) (capability.FeedbackOutput, error) {
	var out capability.FeedbackOutput
	err := c.doJSON(ctx, http.MethodPost, "/v1/report", req, &out)
	return out, err
}

func (c *HTTPClient) TriageReport(ctx context.Context, req capability.TriageInput) (capability.TriageOutput, error) {
	var out capability.TriageOutput
	err := c.doJSON(ctx, http.MethodPost, "/v1/report/triage", req, &out)
	return out, err
}

func (c *HTTPClient) Catalog(ctx context.Context, channel string) (skillset.Catalog, error) {
	path := "/v1/capabilities/catalog"
	if strings.TrimSpace(channel) != "" {
		path += "?channel=" + url.QueryEscape(strings.TrimSpace(channel))
	}
	var out skillset.Catalog
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

func (c *HTTPClient) Deliver(ctx context.Context, req capability.DeliverInput) (skillset.ComposedBundle, error) {
	var out skillset.ComposedBundle
	err := c.doJSON(ctx, http.MethodPost, "/v1/capabilities/deliver", req, &out)
	return out, err
}

func (c *HTTPClient) ReadReference(ctx context.Context, req capability.ReferenceInput) (capability.ReferenceOutput, error) {
	var out capability.ReferenceOutput
	err := c.doJSON(ctx, http.MethodPost, "/v1/capabilities/reference", req, &out)
	return out, err
}

func (c *HTTPClient) Verify(ctx context.Context, req capability.VerifyInput) (capability.VerifyOutput, error) {
	var out capability.VerifyOutput
	err := c.doJSON(ctx, http.MethodPost, "/v1/check", req, &out)
	return out, err
}

func (c *HTTPClient) ReportFeedback(ctx context.Context, req capability.FeedbackInput) (capability.FeedbackOutput, error) {
	var out capability.FeedbackOutput
	err := c.doJSON(ctx, http.MethodPost, "/v1/capabilities/evolve", req, &out)
	return out, err
}

func (c *HTTPClient) ListFeedback(ctx context.Context, status string, limit int) ([]capability.FeedbackReport, error) {
	q := url.Values{}
	if strings.TrimSpace(status) != "" {
		q.Set("status", strings.TrimSpace(status))
	}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	path := "/v1/capabilities/evolve"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var wrap struct {
		Items []capability.FeedbackReport `json:"items"`
	}
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &wrap); err != nil {
		return nil, err
	}
	return wrap.Items, nil
}
