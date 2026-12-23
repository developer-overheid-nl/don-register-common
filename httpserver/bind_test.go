package httpserver

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/developer-overheid-nl/don-register-common/v2/problem"
)

type listParams struct {
	Page     int
	PerPage  int
	Query    string
	Ids      *string
	Archived *bool
	Mirror   bool
	Tags     []string
}

func bindList(r *http.Request, p *listParams) error {
	q := NewQuery(r, "ListParams")
	q.Int("page", "Page", &p.Page)
	q.Int("perPage", "PerPage", &p.PerPage)
	q.String("q", "Query", &p.Query)
	q.StringPtr("ids", "Ids", &p.Ids)
	q.BoolPtr("archived", "Archived", &p.Archived)
	q.Bool("mirror", "Mirror", &p.Mirror)
	q.Strings("tag", &p.Tags)
	if err := q.Err(); err != nil {
		return err
	}
	return ValidationError(QueryErrorPrefix, ValidatePaging("ListParams", p.Page, p.PerPage))
}

func TestQueryBinding(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/?page=2&perPage=10&q=api&ids=a,b&archived=true&mirror=1&tag=x&tag=&tag=y,z&page=", nil)
	var p listParams
	if err := bindList(r, &p); err != nil {
		t.Fatal(err)
	}
	if p.Page != 2 || p.PerPage != 10 || p.Query != "api" || *p.Ids != "a,b" || !*p.Archived || !p.Mirror ||
		!reflect.DeepEqual(p.Tags, []string{"x", "y,z"}) {
		t.Fatalf("params = %+v", p)
	}

	var empty listParams
	if err := bindList(httptest.NewRequest(http.MethodGet, "/?page=&archived=&tag=", nil), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.Ids != nil || empty.Archived != nil || empty.Tags != nil || empty.Page != 0 {
		t.Fatalf("params = %+v", empty)
	}
}

func TestQueryBindingErrors(t *testing.T) {
	tests := map[string]string{
		"/?page=abc":                  "expected 'page' to be of type int",
		"/?perPage=1.5":               "expected 'perPage' to be of type int",
		"/?page=99999999999999999999": "expected 'page' to be of type int",
		"/?archived=ja":               "expected 'archived' to be of type bool",
		"/?mirror=nee":                "expected 'mirror' to be of type bool",
		"/?page=1&page=2":             "binding error on field 'Page' of type 'ListParams': multiple values not supported",
		"/?page=x&q=a&q=b":            "expected 'page' to be of type int",
		"/?q=a&q=b&tag=c":             "binding error on field 'Query' of type 'ListParams': multiple values not supported",
		"/?perPage=-1":                "binding error: Key: 'ListParams.PerPage' Error:Field validation for 'PerPage' failed on the 'min' tag",
		"/?page=-1&perPage=101": "binding error: Key: 'ListParams.Page' Error:Field validation for 'Page' failed on the 'min' tag\n" +
			"Key: 'ListParams.PerPage' Error:Field validation for 'PerPage' failed on the 'max' tag",
	}
	for target, want := range tests {
		var p listParams
		err := bindList(httptest.NewRequest(http.MethodGet, target, nil), &p)
		var be BindError
		if !errors.As(err, &be) || be.Error() != want {
			t.Fatalf("%s: err = %v, want %q", target, err, want)
		}
	}

	var p listParams
	err := bindList(httptest.NewRequest(http.MethodGet, "/?page=-1&perPage=101", nil), &p)
	var be BindError
	errors.As(err, &be)
	want := []FieldError{
		{Namespace: "ListParams.Page", Field: "Page", Tag: "min", Param: "1"},
		{Namespace: "ListParams.PerPage", Field: "PerPage", Tag: "max", Param: "100"},
	}
	if !reflect.DeepEqual(be.Fields, want) {
		t.Fatalf("Fields = %+v", be.Fields)
	}
}

func TestValidationErrorEmpty(t *testing.T) {
	if err := ValidationError(BodyErrorPrefix, nil); err != nil {
		t.Fatalf("err = %v", err)
	}
}

type sourceType string

type input struct {
	Type sourceType `json:"type"`
	URL  string     `json:"url"`
	Doc  string     `json:"doc"`
}

func bindInput(w http.ResponseWriter, r *http.Request, p *input) error {
	ok, err := DecodeJSON(w, r, p)
	if err != nil || !ok {
		return err
	}
	var errs []FieldError
	errs = append(errs, OneOf("Input", "Type", p.Type, "a", "b")...)
	errs = append(errs, RequiredURL("Input", "URL", p.URL)...)
	errs = append(errs, OptionalURL("Input", "Doc", p.Doc)...)
	return ValidationError(BodyErrorPrefix, errs)
}

func bodyRequest(method, body string) *http.Request {
	r := httptest.NewRequest(method, "/", strings.NewReader(body))
	if body == "" {
		r.ContentLength = 0
	}
	return r
}

func TestBodyBinding(t *testing.T) {
	var p input
	err := bindInput(httptest.NewRecorder(), bodyRequest(http.MethodPost, `{"type":"a","url":"https://x.nl","doc":"","extra":1}`), &p)
	if err != nil || p.Type != "a" || p.URL != "https://x.nl" {
		t.Fatalf("err %v, p %+v", err, p)
	}

	// Lege body en GET: geen fout, geen validatie.
	for _, r := range []*http.Request{bodyRequest(http.MethodPost, ""), bodyRequest(http.MethodGet, `{"type":5}`)} {
		var p input
		if err := bindInput(httptest.NewRecorder(), r, &p); err != nil {
			t.Fatalf("err = %v", err)
		}
	}
	// Onbekende lengte maar leeg: io.EOF is geen fout.
	r := bodyRequest(http.MethodPost, "")
	r.ContentLength = -1
	if err := bindInput(httptest.NewRecorder(), r, &p); err != nil {
		t.Fatalf("err = %v", err)
	}

	prefix := "binding error: error parsing request body: "
	tests := map[string]string{
		`{"type":`: prefix + "unexpected EOF",
		`[]`:       prefix + "json: cannot unmarshal array into Go value of type httpserver.input",
		`{}`: prefix + "Key: 'Input.Type' Error:Field validation for 'Type' failed on the 'required' tag\n" +
			"Key: 'Input.URL' Error:Field validation for 'URL' failed on the 'required' tag",
		`{"type":"c","url":"geen-url","doc":"https:///pad"}`: prefix + "Key: 'Input.Type' Error:Field validation for 'Type' failed on the 'oneof' tag\n" +
			"Key: 'Input.URL' Error:Field validation for 'URL' failed on the 'url' tag\n" +
			"Key: 'Input.Doc' Error:Field validation for 'Doc' failed on the 'url' tag",
	}
	for body, want := range tests {
		var p input
		err := bindInput(httptest.NewRecorder(), bodyRequest(http.MethodPost, body), &p)
		if err == nil || err.Error() != want {
			t.Fatalf("%s: err = %v, want %q", body, err, want)
		}
	}

	var big input
	err = func() error {
		r := bodyRequest(http.MethodPost, `{"type":"a","x":"`+strings.Repeat("a", int(MaxBodyBytes))+`"}`)
		return bindInput(httptest.NewRecorder(), r, &big)
	}()
	var p413 problem.Problem
	if !errors.As(err, &p413) || p413.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("err = %v, want 413", err)
	}
	rec := httptest.NewRecorder()
	WriteError(rec, bodyRequest(http.MethodPost, ""), err)
	if rec.Code != http.StatusRequestEntityTooLarge || rec.Header().Get("Content-Type") != ContentTypeProblem {
		t.Fatalf("WriteError: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if err := func() error {
		_, err := DecodeJSONLimit(httptest.NewRecorder(), bodyRequest(http.MethodPost, `{"type":"a"}`), &big, 4)
		return err
	}(); err == nil {
		t.Fatal("limiet niet toegepast")
	}
}

func TestOneOfParam(t *testing.T) {
	errs := OneOf("T", "Kind", sourceType("z"), "a", "b")
	if len(errs) != 1 || errs[0].Param != "a b" {
		t.Fatalf("errs = %+v", errs)
	}
	if errs := OneOf("T", "Kind", sourceType("b"), "a", "b"); errs != nil {
		t.Fatalf("errs = %+v", errs)
	}
}

func TestIsURL(t *testing.T) {
	valid := []string{"https://example.nl", "HTTP://EXAMPLE.NL/x", "mailto:a@b.nl", "file:///etc/hosts", "urn:isbn:123", "x://#frag"}
	invalid := []string{"", "geen-url", "https:///pad", "file:///", "/relatief", "://x", "%zz"}
	for _, s := range valid {
		if !IsURL(s) {
			t.Errorf("IsURL(%q) = false", s)
		}
	}
	for _, s := range invalid {
		if IsURL(s) {
			t.Errorf("IsURL(%q) = true", s)
		}
	}
}

func TestWriteError(t *testing.T) {
	tests := []struct {
		name, method string
		err          error
		status       int
		body         string
	}{
		{"bind GET", http.MethodGet, NewBindError("kapot"), 400,
			`{"title":"Request validation failed","status":400,"detail":"kapot","errors":[{"in":"query","location":"#/","code":"invalid","detail":"kapot"}]}`},
		{"bind POST", http.MethodPost, fmt.Errorf("wrap: %w", NewBindError("kapot")), 400,
			`{"title":"Request validation failed","status":400,"detail":"kapot","errors":[{"in":"body","location":"#/","code":"invalid","detail":"kapot"}]}`},
		{"problem", http.MethodGet, fmt.Errorf("wrap: %w", problem.NewNotFound("Weg")), 404,
			`{"title":"Weg","status":404,"detail":"Weg"}`},
		{"anders", http.MethodGet, errors.New("db"), 500,
			`{"title":"Internal server error","status":500,"detail":"Internal server error"}`},
	}
	for _, tc := range tests {
		rec := httptest.NewRecorder()
		WriteError(rec, httptest.NewRequest(tc.method, "/", nil), tc.err)
		if rec.Code != tc.status || rec.Body.String() != tc.body || rec.Header().Get("Content-Type") != ContentTypeProblem {
			t.Fatalf("%s: %d %q %q", tc.name, rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"))
		}
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusOK, map[string]string{"a": "<&>"})
	if rec.Body.String() != `{"a":"\u003c\u0026\u003e"}` || rec.Header().Get("Content-Type") != ContentTypeJSON {
		t.Fatalf("%q %q", rec.Body.String(), rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	WriteJSON(rec, http.StatusNoContent, map[string]string{"a": "b"})
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, func() {})
	if rec.Code != http.StatusInternalServerError ||
		rec.Header().Get("Content-Type") != ContentTypeProblem ||
		!strings.Contains(rec.Body.String(), `"status":500`) {
		t.Fatalf("%d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
}

type out struct {
	ID string `json:"id"`
}

func TestEndpoint(t *testing.T) {
	rt := New("v1", Options{})
	rt.Handle(http.MethodGet, "/items", Endpoint(http.StatusOK, FromRequest(bindList),
		func(_ http.ResponseWriter, _ *http.Request, p *listParams) ([]out, error) {
			if p.Query == "fout" {
				return nil, problem.NewForbidden("Verboden")
			}
			return []out{{ID: p.Query}}, nil
		}))
	rt.Handle(http.MethodPost, "/items", Endpoint(http.StatusCreated, bindInput,
		func(_ http.ResponseWriter, _ *http.Request, p *input) (*out, error) {
			return &out{ID: p.URL}, nil
		},
		WithErrorWriter(func(w http.ResponseWriter, _ *http.Request, err error) {
			var be BindError
			errors.As(err, &be)
			WriteJSON(w, http.StatusUnprocessableEntity, be.Fields)
		})))
	rt.Handle(http.MethodGet, "/raw", Endpoint(http.StatusOK, NoParams,
		func(w http.ResponseWriter, _ *http.Request, _ *struct{}) (any, error) {
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("zelf"))
			return nil, nil
		}))

	rec := serve(rt, http.MethodGet, "/items?q=x", nil)
	if rec.Code != 200 || rec.Body.String() != `[{"id":"x"}]` {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	rec = serve(rt, http.MethodGet, "/items?page=x", nil)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"in":"query"`) {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	rec = serve(rt, http.MethodGet, "/items?q=fout", nil)
	if rec.Code != 403 {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}

	req := httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"type":"a","url":"https://x.nl"}`))
	rec = httptest.NewRecorder()
	rt.ServeHTTP(rec, req)
	if rec.Code != 201 || rec.Body.String() != `{"id":"https://x.nl"}` {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{}`))
	rec = httptest.NewRecorder()
	rt.ServeHTTP(rec, req)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), `"Tag":"required"`) {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}

	rec = serve(rt, http.MethodGet, "/raw", nil)
	if rec.Body.String() != "zelf" || rec.Header().Get("Content-Type") != "text/plain" {
		t.Fatalf("%q %q", rec.Body.String(), rec.Header().Get("Content-Type"))
	}
}
