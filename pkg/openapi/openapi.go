// Package openapi serves the Hive Scheduler OpenAPI 3.0 specification
// over HTTP and validates that bundled spec files parse cleanly.
//
// We deliberately avoid swagger-codegen / oapi-codegen / swag to keep
// the binary small and the dependency tree narrow. The spec is a
// hand-curated JSON document checked in at api/openapi.json.
package openapi

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed spec/openapi.json
var specFS embed.FS

// Spec returns the parsed OpenAPI document as a generic map. It returns
// an error if the embedded JSON is malformed (which would indicate a
// build-time problem we want to catch early).
func Spec() (map[string]interface{}, error) {
	data, err := specFS.ReadFile("spec/openapi.json")
	if err != nil {
		return nil, fmt.Errorf("read embedded openapi: %w", err)
	}
	var out map[string]interface{}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse embedded openapi: %w", err)
	}
	return out, nil
}

// SpecJSON returns the raw embedded JSON bytes (used by the HTTP handler).
func SpecJSON() ([]byte, error) {
	data, err := specFS.ReadFile("spec/openapi.json")
	if err != nil {
		return nil, fmt.Errorf("read embedded openapi: %w", err)
	}
	// round-trip to validate it parses and to pretty-print
	var v interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("parse embedded openapi: %w", err)
	}
	pretty, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("re-marshal openapi: %w", err)
	}
	return pretty, nil
}

// Handler returns a gin handler that serves the spec at GET /openapi.json.
func Handler(c *gin.Context) {
	data, err := SpecJSON()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}

// DocsHandler serves a tiny Swagger UI page that points at the spec.
// We embed the page directly so the gateway binary has zero extra
// filesystem dependencies at runtime.
func DocsHandler(c *gin.Context) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	page := swaggerHTML
	c.String(http.StatusOK, page)
}

// swaggerHTML is a minimal Swagger UI bootstrapper. It uses the official
// CDN; for air-gapped deployments, host the assets yourself and update
// the two URLs below.
const swaggerHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Hive Scheduler API Docs</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css" />
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js" crossorigin></script>
  <script>
    window.onload = () => {
      window.ui = SwaggerUIBundle({
        url: '/openapi.json',
        dom_id: '#swagger-ui',
        deepLinking: true,
        presets: [SwaggerUIBundle.presets.apis],
        layout: 'BaseLayout'
      });
    };
  </script>
</body>
</html>`

// validateRequiredPaths is a lightweight sanity check used at startup
// to fail fast if someone deletes an endpoint from the spec without
// updating the route table (or vice versa). It returns the list of
// endpoints declared in the spec.
func validateRequiredPaths() ([]string, error) {
	spec, err := Spec()
	if err != nil {
		return nil, err
	}
	paths, ok := spec["paths"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("openapi spec missing 'paths' object")
	}
	out := make([]string, 0, len(paths))
	for p, methods := range paths {
		methodMap, ok := methods.(map[string]interface{})
		if !ok {
			continue
		}
		for m := range methodMap {
			out = append(out, strings.ToUpper(m)+" "+p)
		}
	}
	return out, nil
}

// Endpoints is a convenience for tests and metrics: it lists every
// (method, path) declared in the spec.
func Endpoints() ([]string, error) { return validateRequiredPaths() }

// Compile-time assertion that we actually embedded a file.
var _ fs.FS = specFS