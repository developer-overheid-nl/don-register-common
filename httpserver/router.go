// Package httpserver is de HTTP-laag van de registers op basis van alleen de
// standaardbibliotheek: een router rond http.ServeMux (methode- en
// padpatronen) met CORS, de API-Version-header, request-logging, panic
// recovery en problem+json voor 404 en 405, plus helpers om query, pad en
// body te binden en te valideren en JSON- en problem-responses te schrijven.
//
// Het zichtbare gedrag (headers, statuscodes en bodies) is gelijk aan dat
// van de vroegere gin-router met gin-contrib/cors en de tonic-binding.
package httpserver

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/developer-overheid-nl/don-register-common/v2/problem"
)

// CORSOptions bepaalt welke headers een browser mag sturen en lezen. Een
// lege lijst gebruikt de standaardwaarde (DefaultAllowHeaders of
// DefaultExposeHeaders). Alle origins zijn toegestaan.
type CORSOptions struct {
	AllowHeaders  []string
	ExposeHeaders []string
}

// Standaard CORS-headers, gelijk aan die van de vroegere gin-router.
var (
	DefaultAllowHeaders  = []string{"Origin", "Content-Length", "Content-Type", "Authorization", "API-Version"}
	DefaultExposeHeaders = []string{"API-Version"}
)

// Options configureert een Router.
type Options struct {
	CORS CORSOptions
	// Logger krijgt per request één event en de panics. Nil betekent
	// slog.Default() op het moment van New.
	Logger *slog.Logger
	// PanicProblem geeft bij een panic een 500 met problem+json-body. Zonder
	// deze optie is het een 500 zonder body, zoals gin.Recovery deed.
	PanicProblem bool
}

// Router is een http.Handler die requests via een http.ServeMux routeert.
//
// Het gedrag rond routering is gelijk aan dat van de vroegere gin-router:
//   - routering gebeurt op het gedecodeerde pad (een %2F in een id is een
//     gewone slash) en paden worden niet opgeschoond ("/v1//x" is 404);
//   - GET-routes beantwoorden geen HEAD (405), tenzij AllowHead is gebruikt;
//   - een pad met een overbodige slash aan het eind krijgt een redirect
//     (301 voor GET, 307 voor andere methodes), zonder CORS-headers en met
//     X-Forwarded-Prefix ervoor;
//   - een bekend pad met een andere methode geeft 405 met een Allow-header,
//     een onbekend pad 404, beide als problem+json.
type Router struct {
	mux          *http.ServeMux
	apiVersion   string
	cors         corsConfig
	logger       *slog.Logger
	panicProblem bool

	// methods in volgorde van eerste registratie; bepaalt de volgorde in
	// de Allow-header.
	methods []string
	// headOK zijn de GET-patronen die ook HEAD beantwoorden.
	headOK map[string]bool
	routes []string
}

// New maakt een lege Router die apiVersion als API-Version-header meestuurt.
func New(apiVersion string, opts Options) *Router {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	allow := opts.CORS.AllowHeaders
	if len(allow) == 0 {
		allow = DefaultAllowHeaders
	}
	expose := opts.CORS.ExposeHeaders
	if len(expose) == 0 {
		expose = DefaultExposeHeaders
	}
	return &Router{
		mux:          http.NewServeMux(),
		apiVersion:   apiVersion,
		cors:         corsConfig{allowHeaders: canonicalList(allow), exposeHeaders: canonicalList(expose)},
		logger:       logger,
		panicProblem: opts.PanicProblem,
		headOK:       map[string]bool{},
	}
}

// Handle registreert h voor method en pattern. Pattern volgt de syntax van
// http.ServeMux zonder methode, bijvoorbeeld "/v1/apis/{id}".
func (rt *Router) Handle(method, pattern string, h http.Handler) {
	rt.mux.Handle(method+" "+pattern, h)
	rt.routes = append(rt.routes, method+" "+pattern)
	rt.addMethod(method)
}

// HandleFunc is Handle voor een functie.
func (rt *Router) HandleFunc(method, pattern string, h func(http.ResponseWriter, *http.Request)) {
	rt.Handle(method, pattern, http.HandlerFunc(h))
}

// AllowHead laat de GET-route met dit pattern ook HEAD beantwoorden.
func (rt *Router) AllowHead(pattern string) {
	rt.headOK[http.MethodGet+" "+pattern] = true
	rt.addMethod(http.MethodHead)
}

func (rt *Router) addMethod(method string) {
	if !slices.Contains(rt.methods, method) {
		rt.methods = append(rt.methods, method)
	}
}

// Routes geeft de geregistreerde routes als "METHODE /pad/{param}", in
// volgorde van registratie.
func (rt *Router) Routes() []string {
	return slices.Clone(rt.routes)
}

// match zoekt de route voor method en path.
func (rt *Router) match(method, p string) (string, bool) {
	if !isCleanPath(p) {
		return "", false
	}
	req := &http.Request{Method: method, URL: &url.URL{Path: p}, Host: "localhost"}
	_, pattern := rt.mux.Handler(req)
	if pattern == "" {
		return "", false
	}
	// http.ServeMux laat GET-patronen ook HEAD afhandelen.
	if method == http.MethodHead && !strings.HasPrefix(pattern, http.MethodHead+" ") && !rt.headOK[pattern] {
		return "", false
	}
	return pattern, true
}

func isCleanPath(p string) bool {
	if p == "" || p[0] != '/' {
		return false
	}
	c := path.Clean(p)
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/"
	}
	return c == p
}

// allowed geeft de andere methodes waarmee het pad wel bestaat.
func (rt *Router) allowed(method, p string) []string {
	var out []string
	for _, m := range rt.methods {
		if m == method {
			continue
		}
		if _, ok := rt.match(m, p); ok {
			out = append(out, m)
		}
	}
	return out
}

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rw := &responseWriter{ResponseWriter: w}
	route := ""
	defer func() { rt.logRequest(r, route, rw, start) }()

	u := *r.URL
	u.RawPath = ""
	req := r.WithContext(r.Context())
	req.URL = &u

	var h http.Handler
	if pattern, ok := rt.match(req.Method, req.URL.Path); ok {
		route = pattern
		h = rt.mux
	} else {
		if target, ok := rt.trailingSlashRedirect(r); ok {
			code := http.StatusMovedPermanently
			if r.Method != http.MethodGet {
				code = http.StatusTemporaryRedirect
			}
			http.Redirect(rw, r, target, code)
			return
		}
		if allowed := rt.allowed(req.Method, req.URL.Path); len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			h = problemHandler(problem.NewMethodNotAllowed("Method not allowed"))
		} else {
			h = problemHandler(problem.NewNotFound("Resource does not exist"))
		}
	}

	if rt.cors.apply(rw, req) {
		return // preflight afgehandeld
	}
	rw.apiVersion = rt.apiVersion
	defer rt.recoverPanic(rw, req)
	h.ServeHTTP(rw, req)
}

// trailingSlashRedirect geeft het doel van een redirect als het pad zonder
// slash aan het eind wel bestaat voor deze methode.
func (rt *Router) trailingSlashRedirect(r *http.Request) (string, bool) {
	p := r.URL.Path
	if r.Method == http.MethodConnect || len(p) < 2 || !strings.HasSuffix(p, "/") {
		return "", false
	}
	if !slices.Contains(rt.methods, r.Method) {
		return "", false
	}
	if _, ok := rt.match(r.Method, strings.TrimSuffix(p, "/")); !ok {
		return "", false
	}

	if prefix := path.Clean(r.Header.Get("X-Forwarded-Prefix")); prefix != "." {
		prefix = removeRepeatedSlash(sanitizePathChars(prefix))
		p = prefix + "/" + p
	}
	u := *r.URL
	u.Path = strings.TrimSuffix(p, "/")
	return u.String(), true
}

// sanitizePathChars houdt alleen ASCII-letters, cijfers, '/' en '-' over.
func sanitizePathChars(s string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '/' || r == '-' {
			return r
		}
		return -1
	}, s)
}

func removeRepeatedSlash(s string) string {
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	return s
}

func problemHandler(p problem.Problem) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		WriteProblem(w, p)
	})
}

// recoverPanic vangt een panic in een handler af en logt hem.
func (rt *Router) recoverPanic(w *responseWriter, r *http.Request) {
	rec := recover()
	if rec == nil {
		return
	}
	if rec == http.ErrAbortHandler { //nolint:errorlint // sentinel uit net/http, niet gewrapt
		panic(rec)
	}
	rt.logger.ErrorContext(r.Context(), "panic in handler",
		"component", "http_server",
		"operation", "request",
		"method", r.Method,
		"path", r.URL.Path,
		"panic", fmt.Sprint(rec),
	)
	if w.wroteHeader {
		return
	}
	if rt.panicProblem {
		WriteProblem(w, problem.NewInternalServerError("Internal server error"))
		return
	}
	w.WriteHeader(http.StatusInternalServerError)
}

// logRequest legt één gestructureerd event per request vast, met dezelfde
// velden als de vroegere gin-middleware: 5xx als ERROR, de rest als INFO.
// De query string wordt bewust niet gelogd. route is het patroon zonder
// methode ("/v1/apis/{id}"), leeg als er geen route was.
func (rt *Router) logRequest(r *http.Request, route string, w *responseWriter, start time.Time) {
	level := slog.LevelInfo
	if w.statusCode() >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	rt.logger.Log(r.Context(), level, "HTTP request completed",
		"component", "http_server",
		"operation", "request",
		"method", r.Method,
		"route", strings.TrimPrefix(route, r.Method+" "),
		"path", r.URL.Path,
		"status_code", w.statusCode(),
		"duration_ms", time.Since(start).Milliseconds(),
		"response_bytes", w.bytes,
	)
}

// responseWriter houdt status en grootte bij en zet de API-Version-header
// op elke response zodra die gezet is.
type responseWriter struct {
	http.ResponseWriter
	apiVersion  string
	status      int
	bytes       int
	wroteHeader bool
}

func (w *responseWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = code
	if w.apiVersion != "" {
		w.Header().Set("API-Version", w.apiVersion)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

func (w *responseWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

// Flush implementeert http.Flusher voor streaming responses. Zonder
// WriteHeader vooraf wordt het 200, net als bij Write.
func (w *responseWriter) Flush() {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap laat http.ResponseController bij de onderliggende writer.
func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
