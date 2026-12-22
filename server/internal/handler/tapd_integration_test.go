package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Without MULTICA_TAPD_SECRET_KEY every TAPD endpoint answers 503 before it
// touches the database or the request body.
func TestTapdEndpointsDisabledWithoutSecretKey(t *testing.T) {
	h := &Handler{}
	endpoints := map[string]http.HandlerFunc{
		"GetTapdIntegration":        h.GetTapdIntegration,
		"PutTapdIntegration":        h.PutTapdIntegration,
		"DeleteTapdIntegration":     h.DeleteTapdIntegration,
		"PostTapdIntegrationVerify": h.PostTapdIntegrationVerify,
		"ListTapdWorkspaces":        h.ListTapdWorkspaces,
		"ListTapdWorkspaceOptions":  h.ListTapdWorkspaceOptions,
		"PostTapdBindWorkspace":     h.PostTapdBindWorkspace,
		"DeleteTapdWorkspaceLink":   h.DeleteTapdWorkspaceLink,
		"PostTapdSync":              h.PostTapdSync,
		"PostTapdImport":            h.PostTapdImport,
	}
	for name, fn := range endpoints {
		rec := httptest.NewRecorder()
		fn(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: status = %d, want 503", name, rec.Code)
		}
	}
}
