package app

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"
)

func TestApplicationHTTPProbes(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	webRoot := filepath.Join(filepath.Dir(file), "..", "..", "web")
	application, err := New(Config{DataRoot: t.TempDir(), WebRoot: webRoot})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(application.Handler)
	defer server.Close()
	paths := []string{
		"/healthz",
		"/api/runways",
		"/api/lighting",
		"/api/incidents",
		"/web/closures.html",
		"/web/lighting.html",
		"/web/inspections.html",
		"/web/incidents.html",
	}
	for _, path := range paths {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatalf("get %s: %v", path, err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("get %s returned %d", path, response.StatusCode)
		}
	}
}
