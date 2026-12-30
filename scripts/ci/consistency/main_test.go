package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeRoutePath(t *testing.T) {
	cases := map[string]string{
		"":                    "/",
		"/health/ping":        "/health/ping",
		"/geocode/:id":        "/geocode/{id}",
		"/tiles/:z/:x/:y":     "/tiles/{z}/{x}/{y}",
		"/geo/tiles/*path":    "/geo/tiles/{path}",
		"//dup//path/:id/":    "/dup/path/{id}",
		"/auth/:provider/url": "/auth/{provider}/url",
	}
	for in, want := range cases {
		if got := normalizeRoutePath(in); got != want {
			t.Fatalf("normalizeRoutePath(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestParseSwaggerPathsAndMethods(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "swagger.yaml")
	content := `basePath: /api/v1
paths:
  /auth/login:
    post:
      responses:
        "200":
          description: OK
  /auth/me:
    get:
      summary: me
    put:
      summary: update
definitions:
  Something:
    type: object
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := parseSwagger(path)
	if err != nil {
		t.Fatal(err)
	}
	if spec.BasePath != "/api/v1" {
		t.Fatalf("basePath=%q", spec.BasePath)
	}
	if len(spec.Paths) != 2 {
		t.Fatalf("paths=%d, want 2", len(spec.Paths))
	}
	if !spec.Paths["/auth/me"]["GET"] || !spec.Paths["/auth/me"]["PUT"] || !spec.Paths["/auth/login"]["POST"] {
		t.Fatalf("unexpected methods: %#v", spec.Paths)
	}
	if len(spec.Paths["/auth/login"]) != 1 {
		t.Fatalf("unexpected extra methods under /auth/login: %#v", spec.Paths["/auth/login"])
	}
}

func TestCompareRoutesReportsDiffs(t *testing.T) {
	actual := map[string]map[string]bool{
		"/a":    {"GET": true, "POST": true},
		"/only": {"GET": true},
	}
	swagger := map[string]map[string]bool{
		"/a":       {"GET": true, "DELETE": true},
		"/swagger": {"POST": true},
	}
	res := compareRoutes(actual, swagger)
	if res.RoutePaths != 2 || res.RouteOperations != 3 || res.SwaggerPaths != 2 || res.SwaggerOperations != 3 {
		t.Fatalf("unexpected counts: %+v", res)
	}
	if len(res.MissingInCode) != 2 {
		t.Fatalf("missing in code=%v, want 2", res.MissingInCode)
	}
	if len(res.UnexpectedUndoc) != 2 {
		t.Fatalf("extra=%v, want 2", res.UnexpectedUndoc)
	}
	if len(res.MethodMismatches) != 1 || res.MethodMismatches[0].Path != "/a" {
		t.Fatalf("method mismatches=%+v", res.MethodMismatches)
	}
}
