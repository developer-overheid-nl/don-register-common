package httpserver

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/developer-overheid-nl/don-register-common/v2/problem"
)

// Content types van de responses.
const (
	ContentTypeJSON    = "application/json; charset=utf-8"
	ContentTypeProblem = "application/problem+json"
)

// WriteJSON schrijft v als compacte JSON met status, zoals gin's c.JSON. Een
// eerder gezet Content-Type (bijv. problem+json) blijft staan. Bij 204 wordt
// geen body geschreven.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", ContentTypeJSON)
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	body, err := json.Marshal(v)
	if err != nil {
		slog.Error("response kon niet naar JSON",
			"component", "http_server", "operation", "write_response", "error", err)
		writeEncodeFailure(w)
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// writeEncodeFailure schrijft een 500 problem+json als de eigenlijke
// response niet naar JSON kon. Dit Problem zelf kan altijd naar JSON.
func writeEncodeFailure(w http.ResponseWriter) {
	p := problem.NewInternalServerError("Internal server error")
	body, _ := json.Marshal(p)
	w.Header().Set("Content-Type", ContentTypeProblem)
	w.WriteHeader(p.Status)
	_, _ = w.Write(body)
}

// WriteProblem schrijft p als application/problem+json met p.Status.
func WriteProblem(w http.ResponseWriter, p problem.Problem) {
	w.Header().Set("Content-Type", ContentTypeProblem)
	WriteJSON(w, p.Status, p)
}

// ErrorWriter zet een fout van een binder of handler om in een response.
type ErrorWriter func(http.ResponseWriter, *http.Request, error)

// WriteError is de standaard ErrorWriter, gelijk aan de tonic error hooks
// van de registers:
//   - een BindError wordt 400 "Request validation failed" met één
//     foutregel (in "query" bij GET, anders "body"; location "#/", code
//     "invalid", detail de foutmelding);
//   - een problem.Problem (ook gewrapt) gaat ongewijzigd door;
//   - al het andere wordt gelogd en 500 "Internal server error".
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var be BindError
	if errors.As(err, &be) {
		WriteProblem(w, problem.NewBadRequest("Request validation failed", problem.ErrorDetail{
			In:       ErrorLocation(r),
			Location: "#/",
			Code:     "invalid",
			Detail:   be.Error(),
		}))
		return
	}

	var p problem.Problem
	if errors.As(err, &p) {
		WriteProblem(w, p)
		return
	}

	slog.ErrorContext(r.Context(), "request mislukt",
		"component", "http_server",
		"operation", "request",
		"method", r.Method,
		"path", r.URL.Path,
		"error", err,
	)
	WriteProblem(w, problem.NewInternalServerError("Internal server error"))
}

// ErrorLocation geeft "query" voor een GET-request en anders "body": waar
// een bindfout volgens de registers vandaan komt.
func ErrorLocation(r *http.Request) string {
	if r.Method == http.MethodGet {
		return "query"
	}
	return "body"
}

// Binder vult de parameters P uit een request. De ResponseWriter is nodig
// voor http.MaxBytesReader.
type Binder[P any] func(http.ResponseWriter, *http.Request, *P) error

// Handler verwerkt een request met gebonden parameters en geeft de
// response-body terug.
type Handler[P, T any] func(http.ResponseWriter, *http.Request, *P) (T, error)

// FromRequest maakt een Binder van een functie die alleen het request nodig
// heeft (query- en padparameters).
func FromRequest[P any](bind func(*http.Request, *P) error) Binder[P] {
	return func(_ http.ResponseWriter, r *http.Request, p *P) error { return bind(r, p) }
}

// NoParams is een Binder voor endpoints zonder parameters.
func NoParams(http.ResponseWriter, *http.Request, *struct{}) error { return nil }

// EndpointOption past een Endpoint aan.
type EndpointOption func(*endpointConfig)

type endpointConfig struct {
	onError ErrorWriter
}

// WithErrorWriter vervangt WriteError voor dit endpoint, bijvoorbeeld om
// validatiefouten per veld te rapporteren.
func WithErrorWriter(fn ErrorWriter) EndpointOption {
	return func(c *endpointConfig) { c.onError = fn }
}

// Endpoint koppelt binding, handler en response aan elkaar, zoals
// tonic.Handler: bind de parameters, roep fn aan en schrijf het resultaat
// als JSON met status. Fouten gaan naar WriteError (of WithErrorWriter).
// Heeft fn zelf al een response geschreven, dan blijft die staan.
func Endpoint[P, T any](status int, bind Binder[P], fn Handler[P, T], opts ...EndpointOption) http.HandlerFunc {
	cfg := endpointConfig{onError: WriteError}
	for _, o := range opts {
		o(&cfg)
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var p P
		if err := bind(w, r, &p); err != nil {
			cfg.onError(w, r, err)
			return
		}
		out, err := fn(w, r, &p)
		if err != nil {
			cfg.onError(w, r, err)
			return
		}
		if rw, ok := w.(*responseWriter); ok && rw.wroteHeader {
			return
		}
		WriteJSON(w, status, out)
	}
}
