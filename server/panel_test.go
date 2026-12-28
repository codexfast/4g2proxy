package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The UI is shipped inside the binary, and its assets must keep the same
// authentication boundary as the HTML. No network or phone session is needed.
func TestPanelEmbeddedAssetsAndAuthentication(t *testing.T) {
	s := &Server{cfg: Config{AdminUser: "test-admin", AdminPass: "test-only"}}
	handler := s.adminHandler()
	for _, path := range []string{"/", "/assets/tabler.min.css", "/assets/tabler.min.js", "/assets/panel.css", "/assets/panel.js", "/assets/logo.svg"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			denied := httptest.NewRecorder()
			handler.ServeHTTP(denied, req)
			if denied.Code != http.StatusUnauthorized {
				t.Fatalf("unauthenticated status: %d", denied.Code)
			}
			req.SetBasicAuth("test-admin", "test-only")
			ok := httptest.NewRecorder()
			handler.ServeHTTP(ok, req)
			if ok.Code != http.StatusOK || ok.Body.Len() == 0 {
				t.Fatalf("asset unavailable: status=%d bytes=%d", ok.Code, ok.Body.Len())
			}
			if path == "/" && (!strings.Contains(ok.Body.String(), `assets/logo.svg`) ||
				strings.Contains(ok.Body.String(), "cdn.jsdelivr.net")) {
				t.Fatal("panel must use the existing logo and local assets")
			}
		})
	}
	req := httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil)
	req.SetBasicAuth("test-admin", "test-only")
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, req)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing asset status: %d", missing.Code)
	}
}
