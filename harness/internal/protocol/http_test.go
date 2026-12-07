package protocol_test

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/api"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/protocol"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type recordedAPI struct {
	calls     int
	principal api.Principal
}

func (a *recordedAPI) Invoke(_ context.Context, _ string, _ api.Request, p api.Principal) (any, error) {
	a.calls++
	a.principal = p
	return api.RunReceipt{RunID: "one", Status: domain.RunPlanning, Version: 1}, nil
}
func (a *recordedAPI) Control(_ context.Context, _ string, _ api.ControlRequest, p api.Principal) (any, error) {
	a.calls++
	a.principal = p
	return nil, domain.ErrUnsupported
}
func TestHTTPAuthenticatesBeforeDispatchAndPreservesStrictRequestBoundary(t *testing.T) {
	service := &recordedAPI{}
	token := strings.Repeat("s", 32)
	auth, err := protocol.OperatorAuth("owner", token)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := protocol.NewHandler(service, auth)
	if err != nil {
		t.Fatal(err)
	}
	send := func(path, body, authorization string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	body := `{"schema_version":"v2","command_id":"command","project_id":"p","payload":{"text":"work"}}`
	if response := send("/v1/submit", body, ""); response.Code != http.StatusUnauthorized || service.calls != 0 {
		t.Fatal("anonymous request dispatched")
	}
	if response := send("/v1/submit", body, "Bearer wrong"); response.Code != http.StatusUnauthorized || service.calls != 0 {
		t.Fatal("wrong bearer dispatched")
	}
	for _, bad := range []string{strings.Replace(body, `"schema_version":"v2"`, `"schema_version":"v2","Schema_Version":"v2"`, 1), strings.Replace(body, `"schema_version":"v2"`, `"schema_version":"v2","actor":"admin"`, 1)} {
		if response := send("/v1/submit", bad, "Bearer "+token); response.Code != http.StatusBadRequest || service.calls != 0 {
			t.Fatal("body chose identity or aliased schema")
		}
	}
	if response := send("/v1/submit", strings.Repeat("x", (1<<20)+1), "Bearer "+token); response.Code != http.StatusRequestEntityTooLarge || service.calls != 0 {
		t.Fatal("oversize request dispatched")
	}
	response := send("/v1/submit", body, "Bearer "+token)
	if response.Code != http.StatusOK || service.calls != 1 || service.principal.Actor != "owner" || service.principal.AttemptToken != "" || !strings.Contains(response.Body.String(), `"run_id":"one"`) || strings.Contains(response.Body.String(), token) {
		t.Fatalf("transport changed semantics: %d %s %+v", response.Code, response.Body.String(), service.principal)
	}
	response = send("/v1/run/cancel", `{"schema_version":"v2","run_id":"one"}`, "Bearer "+token)
	if response.Code != http.StatusUnprocessableEntity || service.calls != 2 {
		t.Fatal("control not delegated")
	}
}
