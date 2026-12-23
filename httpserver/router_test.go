package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testRouter(t *testing.T, opts Options) (*Router, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.NewJSONHandler(&logs, nil))
	}
	rt := New("1.2.3", opts)
	rt.HandleFunc(http.MethodGet, "/v1/items", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, []string{"a"})
	})
	rt.HandleFunc(http.MethodPost, "/v1/items", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusCreated, map[string]string{"id": "x"})
	})
	rt.HandleFunc(http.MethodGet, "/v1/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id")})
	})
	rt.HandleFunc(http.MethodGet, "/v1/panic", func(http.ResponseWriter, *http.Request) {
		panic("boem")
	})
	rt.HandleFunc(http.MethodGet, "/v1/abort", func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})
	rt.HandleFunc(http.MethodGet, "/v1/late-panic", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		panic("te laat")
	})
	rt.HandleFunc(http.MethodGet, "/v1/openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	})
	rt.AllowHead("/v1/openapi.json")
	return rt, &logs
}

func serve(h http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRouterRoutes(t *testing.T) {
	rt, _ := testRouter(t, Options{})
	got := strings.Join(rt.Routes(), "|")
	want := "GET /v1/items|POST /v1/items|GET /v1/items/{id}|GET /v1/panic|GET /v1/abort|GET /v1/late-panic|GET /v1/openapi.json"
	if got != want {
		t.Fatalf("Routes() = %q, want %q", got, want)
	}
}

func TestRouterServesRouteWithAPIVersion(t *testing.T) {
	rt, _ := testRouter(t, Options{})
	rec := serve(rt, http.MethodGet, "/v1/items/abc", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("API-Version"); got != "1.2.3" {
		t.Fatalf("API-Version = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != ContentTypeJSON {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := rec.Body.String(); got != `{"id":"abc"}` {
		t.Fatalf("body = %q", got)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("geen CORS-headers zonder Origin verwacht")
	}
}

func TestRouterDecodedPath(t *testing.T) {
	rt, _ := testRouter(t, Options{})
	// %20 wordt gedecodeerd; %2F wordt een slash en dus een ander pad.
	rec := serve(rt, http.MethodGet, "/v1/items/a%20b", nil)
	if rec.Body.String() != `{"id":"a b"}` {
		t.Fatalf("body = %q", rec.Body.String())
	}
	rec = serve(rt, http.MethodGet, "/v1/items/a%2Fb", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func assertProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, title string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d", rec.Code, status)
	}
	if got := rec.Header().Get("Content-Type"); got != ContentTypeProblem {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("API-Version"); got != "1.2.3" {
		t.Fatalf("API-Version = %q", got)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	if body["title"] != title || body["detail"] != title || body["status"] != float64(status) {
		t.Fatalf("body = %v", body)
	}
}

func TestRouterNotFound(t *testing.T) {
	rt, _ := testRouter(t, Options{})
	for _, p := range []string{"/v1/onbekend", "/", "/V1/items", "/v1//items", "/v1/items/a/b"} {
		rec := serve(rt, http.MethodGet, p, nil)
		assertProblem(t, rec, http.StatusNotFound, "Resource does not exist")
		if rec.Header().Get("Allow") != "" {
			t.Fatalf("%s: geen Allow verwacht", p)
		}
	}
}

func TestRouterMethodNotAllowed(t *testing.T) {
	rt, _ := testRouter(t, Options{})
	rec := serve(rt, http.MethodDelete, "/v1/items", nil)
	assertProblem(t, rec, http.StatusMethodNotAllowed, "Method not allowed")
	if got := rec.Header().Get("Allow"); got != "GET, POST" {
		t.Fatalf("Allow = %q", got)
	}
	if got := rec.Body.String(); got != `{"title":"Method not allowed","status":405,"detail":"Method not allowed"}` {
		t.Fatalf("body = %q", got)
	}

	// GET-routes beantwoorden geen HEAD.
	rec = serve(rt, http.MethodHead, "/v1/items", nil)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, POST" {
		t.Fatalf("HEAD: status %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestRouterAllowHead(t *testing.T) {
	rt, _ := testRouter(t, Options{})
	rec := serve(rt, http.MethodHead, "/v1/openapi.json", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	rec = serve(rt, http.MethodPost, "/v1/openapi.json", nil)
	if rec.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("Allow = %q", rec.Header().Get("Allow"))
	}
}

func TestRouterTrailingSlashRedirect(t *testing.T) {
	rt, _ := testRouter(t, Options{})
	tests := []struct {
		method, target, prefix string
		status                 int
		location               string
	}{
		{http.MethodGet, "/v1/items/", "", http.StatusMovedPermanently, "/v1/items"},
		{http.MethodGet, "/v1/items/?q=x", "", http.StatusMovedPermanently, "/v1/items?q=x"},
		{http.MethodGet, "/v1/items/abc/", "", http.StatusMovedPermanently, "/v1/items/abc"},
		{http.MethodPost, "/v1/items/", "", http.StatusTemporaryRedirect, "/v1/items"},
		{http.MethodGet, "/v1/items/", "/register", http.StatusMovedPermanently, "/register/v1/items"},
		{http.MethodGet, "/v1/items/", "//re<g>is.ter//", http.StatusMovedPermanently, "/register/v1/items"},
	}
	for _, tc := range tests {
		h := map[string]string{"Origin": "https://example.test"}
		if tc.prefix != "" {
			h["X-Forwarded-Prefix"] = tc.prefix
		}
		rec := serve(rt, tc.method, tc.target, h)
		if rec.Code != tc.status || rec.Header().Get("Location") != tc.location {
			t.Fatalf("%s %s: status %d, Location %q", tc.method, tc.target, rec.Code, rec.Header().Get("Location"))
		}
		if rec.Header().Get("Access-Control-Allow-Origin") != "" || rec.Header().Get("API-Version") != "" {
			t.Fatalf("%s %s: geen CORS of API-Version bij redirect", tc.method, tc.target)
		}
	}

	// Geen redirect als de methode op het pad zonder slash niet bestaat.
	assertProblem(t, serve(rt, http.MethodDelete, "/v1/items/", nil), http.StatusNotFound, "Resource does not exist")
	assertProblem(t, serve(rt, http.MethodHead, "/v1/items/", nil), http.StatusNotFound, "Resource does not exist")
}

func TestRouterCORS(t *testing.T) {
	rt, _ := testRouter(t, Options{CORS: CORSOptions{
		AllowHeaders:  []string{"origin", " X-Api-Key ", "Origin"},
		ExposeHeaders: []string{"API-Version", "Total-Count"},
	}})

	rec := serve(rt, http.MethodGet, "/v1/items", map[string]string{"Origin": "https://example.test"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" ||
		rec.Header().Get("Access-Control-Expose-Headers") != "Api-Version,Total-Count" {
		t.Fatalf("CORS headers = %v", rec.Header())
	}

	// Ook bij 404.
	rec = serve(rt, http.MethodGet, "/v1/x", map[string]string{"Origin": "https://example.test"})
	if rec.Code != http.StatusNotFound || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("404: %d %v", rec.Code, rec.Header())
	}

	// Zelfde origin: geen CORS.
	rec = serve(rt, http.MethodGet, "/v1/items", map[string]string{"Origin": "http://example.com"})
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("geen CORS verwacht voor same origin")
	}

	// Preflight.
	rec = serve(rt, http.MethodOptions, "/v1/items", map[string]string{
		"Origin":                        "https://example.test",
		"Access-Control-Request-Method": "POST",
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d", rec.Code)
	}
	want := map[string]string{
		"Access-Control-Allow-Methods": "GET,POST,PUT,PATCH,DELETE,HEAD,OPTIONS",
		"Access-Control-Allow-Headers": "Origin,X-Api-Key",
		"Access-Control-Max-Age":       "43200",
		"Access-Control-Allow-Origin":  "*",
		"Allow":                        "GET, POST",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Fatalf("%s = %q, want %q", k, got, v)
		}
	}
	if rec.Header().Get("API-Version") != "" || rec.Body.Len() != 0 {
		t.Fatal("preflight zonder API-Version en body verwacht")
	}

	// OPTIONS zonder Origin is gewoon 405.
	rec = serve(rt, http.MethodOptions, "/v1/items", nil)
	assertProblem(t, rec, http.StatusMethodNotAllowed, "Method not allowed")
}

func TestRouterDefaultCORSHeaders(t *testing.T) {
	rt := New("v1", Options{})
	rt.HandleFunc(http.MethodGet, "/ok", func(w http.ResponseWriter, _ *http.Request) {})
	rec := serve(rt, http.MethodOptions, "/ok", map[string]string{"Origin": "https://example.test"})
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "Origin,Content-Length,Content-Type,Authorization,Api-Version" {
		t.Fatalf("Allow-Headers = %q", got)
	}
	rec = serve(rt, http.MethodGet, "/ok", map[string]string{"Origin": "https://example.test"})
	if got := rec.Header().Get("Access-Control-Expose-Headers"); got != "Api-Version" {
		t.Fatalf("Expose-Headers = %q", got)
	}
}

func TestRouterRecovery(t *testing.T) {
	rt, logs := testRouter(t, Options{})
	rec := serve(rt, http.MethodGet, "/v1/panic", map[string]string{"Origin": "https://example.test"})
	if rec.Code != http.StatusInternalServerError || rec.Body.Len() != 0 {
		t.Fatalf("status %d, body %q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("API-Version") != "1.2.3" || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("headers = %v", rec.Header())
	}
	if !strings.Contains(logs.String(), `"msg":"panic in handler"`) || !strings.Contains(logs.String(), `"panic":"boem"`) {
		t.Fatalf("logs = %s", logs.String())
	}

	// Al geschreven status blijft staan.
	rec = serve(rt, http.MethodGet, "/v1/late-panic", nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d", rec.Code)
	}

	// http.ErrAbortHandler gaat door naar net/http.
	func() {
		defer func() {
			if r := recover(); r != http.ErrAbortHandler { //nolint:errorlint // sentinel
				t.Fatalf("recover = %v", r)
			}
		}()
		serve(rt, http.MethodGet, "/v1/abort", nil)
	}()
}

func TestRouterRecoveryProblem(t *testing.T) {
	rt, _ := testRouter(t, Options{PanicProblem: true})
	rec := serve(rt, http.MethodGet, "/v1/panic", nil)
	assertProblem(t, rec, http.StatusInternalServerError, "Internal server error")
}

type logEvent struct {
	Level         string `json:"level"`
	Msg           string `json:"msg"`
	Component     string `json:"component"`
	Operation     string `json:"operation"`
	Method        string `json:"method"`
	Route         string `json:"route"`
	Path          string `json:"path"`
	StatusCode    int    `json:"status_code"`
	DurationMS    *int64 `json:"duration_ms"`
	ResponseBytes int    `json:"response_bytes"`
}

func lastEvent(t *testing.T, logs *bytes.Buffer) logEvent {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	var ev logEvent
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &ev); err != nil {
		t.Fatal(err)
	}
	return ev
}

func TestRouterRequestLogging(t *testing.T) {
	rt, logs := testRouter(t, Options{})

	serve(rt, http.MethodGet, "/v1/items/abc?secret=1", nil)
	ev := lastEvent(t, logs)
	if ev.Level != "INFO" || ev.Msg != "HTTP request completed" || ev.Component != "http_server" ||
		ev.Operation != "request" || ev.Method != "GET" || ev.Route != "/v1/items/{id}" ||
		ev.Path != "/v1/items/abc" || ev.StatusCode != 200 || ev.DurationMS == nil || ev.ResponseBytes != len(`{"id":"abc"}`) {
		t.Fatalf("event = %+v", ev)
	}
	if strings.Contains(logs.String(), "secret") {
		t.Fatal("query string mag niet gelogd worden")
	}

	serve(rt, http.MethodGet, "/v1/onbekend", nil)
	ev = lastEvent(t, logs)
	if ev.Level != "INFO" || ev.Route != "" || ev.StatusCode != 404 {
		t.Fatalf("event = %+v", ev)
	}

	serve(rt, http.MethodGet, "/v1/panic", nil)
	ev = lastEvent(t, logs)
	if ev.Level != "ERROR" || ev.StatusCode != 500 || ev.Route != "/v1/panic" {
		t.Fatalf("event = %+v", ev)
	}

	serve(rt, http.MethodOptions, "/v1/items", map[string]string{"Origin": "https://example.test"})
	if ev = lastEvent(t, logs); ev.StatusCode != 204 {
		t.Fatalf("event = %+v", ev)
	}
}

func TestRouterDefaultLogger(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	rt := New("v1", Options{})
	rt.HandleFunc(http.MethodGet, "/ok", func(w http.ResponseWriter, _ *http.Request) {})
	serve(rt, http.MethodGet, "/ok", nil)
	if !strings.Contains(logs.String(), `"status_code":200`) {
		t.Fatalf("logs = %s", logs.String())
	}
}

func TestResponseWriterUnwrap(t *testing.T) {
	rt := New("v1", Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	rt.HandleFunc(http.MethodGet, "/flush", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("x"))
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("Flush: %v", err)
		}
		w.WriteHeader(http.StatusTeapot) // genegeerd: status staat al
	})
	rec := serve(rt, http.MethodGet, "/flush", nil)
	if rec.Code != http.StatusOK || !rec.Flushed {
		t.Fatalf("status %d, flushed %v", rec.Code, rec.Flushed)
	}
}

func TestResponseWriterFlush(t *testing.T) {
	rt := New("1.2.3", Options{})
	rt.HandleFunc(http.MethodGet, "/stream", func(w http.ResponseWriter, _ *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok {
			t.Error("ResponseWriter is geen http.Flusher")
			return
		}
		_, _ = w.Write([]byte("a"))
		f.Flush()
	})
	rt.HandleFunc(http.MethodGet, "/flush-only", func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush()
	})

	for path, body := range map[string]string{"/stream": "a", "/flush-only": ""} {
		rec := httptest.NewRecorder()
		rt.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || !rec.Flushed || rec.Body.String() != body ||
			rec.Header().Get("API-Version") != "1.2.3" {
			t.Fatalf("%s: %d flushed=%v %q %q", path, rec.Code, rec.Flushed, rec.Body.String(), rec.Header().Get("API-Version"))
		}
	}
}

func TestRouterAllowHeadWithoutGet(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("panic verwacht")
		}
	}()
	New("1.0.0", Options{}).AllowHead("/v1/onbekend")
}
