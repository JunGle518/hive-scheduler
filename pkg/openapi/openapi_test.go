package openapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSpec_Parses(t *testing.T) {
	spec, err := Spec()
	if err != nil {
		t.Fatalf("Spec: %v", err)
	}
	if spec["openapi"] == nil {
		t.Error("spec missing openapi version field")
	}
	if spec["paths"] == nil {
		t.Error("spec missing paths")
	}
	if spec["components"] == nil {
		t.Error("spec missing components")
	}
}

func TestSpecJSON_IsValid(t *testing.T) {
	data, err := SpecJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Error("SpecJSON returned invalid JSON")
	}
}

func TestSpecJSON_IsPrettyPrinted(t *testing.T) {
	data, err := SpecJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\n  ") {
		t.Error("expected pretty-printed JSON (newlines + indent)")
	}
}

func TestEndpoints_ReturnsKnownRoutes(t *testing.T) {
	eps, err := Endpoints()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /healthz",
		"GET /readyz",
		"POST /api/v1/auth/login",
		"GET /api/v1/tasks",
		"POST /api/v1/tasks/{id}/execute",
	}
	for _, w := range want {
		found := false
		for _, e := range eps {
			if e == w {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing endpoint %q in spec (got %d endpoints)", w, len(eps))
		}
	}
}

func TestHandler_ServesSpec(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/openapi.json", Handler)

	req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content-type: got %q", ct)
	}
	var body map[string]interface{}
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["openapi"] == nil {
		t.Error("missing openapi version in response")
	}
}

func TestDocsHandler_RendersHTML(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/docs", DocsHandler)

	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status: got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("content-type: got %q", ct)
	}
	body := w.Body.String()
	if !strings.Contains(body, "swagger-ui") {
		t.Error("expected swagger-ui markup")
	}
	if !strings.Contains(body, "/openapi.json") {
		t.Error("expected UI to fetch /openapi.json")
	}
}