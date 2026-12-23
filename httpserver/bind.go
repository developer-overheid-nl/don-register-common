package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/developer-overheid-nl/don-register-common/v2/problem"
)

// Voorvoegsels van validatiefouten, gelijk aan die van tonic.
const (
	QueryErrorPrefix = "binding error: "
	BodyErrorPrefix  = "binding error: error parsing request body: "
)

// MaxBodyBytes is de standaard maximale grootte van een JSON request body.
const MaxBodyBytes int64 = 256 * 1024

// BindError is een fout bij het inlezen of valideren van een request. Bij
// een validatiefout staan de afzonderlijke regels in Fields; de melding is
// gelijk aan die van tonic en go-playground/validator.
type BindError struct {
	Message string
	Fields  []FieldError
}

func (e BindError) Error() string { return e.Message }

// NewBindError maakt een BindError met een vaste melding.
func NewBindError(msg string) BindError { return BindError{Message: msg} }

// FieldError is één mislukte validatieregel. Namespace is "Type.Veld", Tag
// de regel ("required", "url", "min", ...) en Param de waarde ervan.
type FieldError struct {
	Namespace string
	Field     string
	Tag       string
	Param     string
}

// Error geeft de melding zoals go-playground/validator hem maakte.
func (e FieldError) Error() string {
	return fmt.Sprintf("Key: '%s' Error:Field validation for '%s' failed on the '%s' tag", e.Namespace, e.Field, e.Tag)
}

// ValidationError bundelt fields tot een BindError met prefix voor de
// regels (QueryErrorPrefix of BodyErrorPrefix). Zonder fields is het nil.
func ValidationError(prefix string, fields []FieldError) error {
	if len(fields) == 0 {
		return nil
	}
	lines := make([]string, len(fields))
	for i, f := range fields {
		lines[i] = f.Error()
	}
	return BindError{Message: prefix + strings.Join(lines, "\n"), Fields: fields}
}

// ---- Query parameters ----

// Query leest query parameters zoals tonic dat deed: lege waarden tellen niet
// mee en een parameter mag (behalve bij lijsten) maar één keer voorkomen.
// De eerste fout blijft staan; volgende aanroepen doen dan niets.
type Query struct {
	values url.Values
	typ    string
	err    error
}

// NewQuery leest de query van r. typ is de naam van het Go-type van de
// parameters, voor de foutmeldingen.
func NewQuery(r *http.Request, typ string) *Query {
	return &Query{values: r.URL.Query(), typ: typ}
}

// Err geeft de eerste fout.
func (q *Query) Err() error { return q.err }

func (q *Query) list(name string) []string {
	var out []string
	for _, v := range q.values[name] {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func (q *Query) single(name, field string) (string, bool) {
	if q.err != nil {
		return "", false
	}
	vals := q.list(name)
	switch len(vals) {
	case 0:
		return "", false
	case 1:
		return vals[0], true
	default:
		q.err = NewBindError(fmt.Sprintf("binding error on field '%s' of type '%s': multiple values not supported", field, q.typ))
		return "", false
	}
}

func (q *Query) typeError(name, kind string) {
	q.err = NewBindError(fmt.Sprintf("expected '%s' to be of type %s", name, kind))
}

// Int leest parameter name in dst; field is de naam van het struct-veld.
func (q *Query) Int(name, field string, dst *int) {
	v, ok := q.single(name, field)
	if !ok {
		return
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		q.typeError(name, "int")
		return
	}
	*dst = int(n)
}

// String leest parameter name in dst.
func (q *Query) String(name, field string, dst *string) {
	if v, ok := q.single(name, field); ok {
		*dst = v
	}
}

// StringPtr leest parameter name in dst; zonder waarde blijft dst nil.
func (q *Query) StringPtr(name, field string, dst **string) {
	if v, ok := q.single(name, field); ok {
		*dst = &v
	}
}

// Bool leest parameter name in dst (strconv.ParseBool).
func (q *Query) Bool(name, field string, dst *bool) {
	var p *bool
	q.BoolPtr(name, field, &p)
	if p != nil {
		*dst = *p
	}
}

// BoolPtr leest parameter name in dst; zonder waarde blijft dst nil.
func (q *Query) BoolPtr(name, field string, dst **bool) {
	v, ok := q.single(name, field)
	if !ok {
		return
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		q.typeError(name, "bool")
		return
	}
	*dst = &b
}

// Strings leest alle niet-lege waarden van parameter name in dst. Komma's
// worden niet gesplitst.
func (q *Query) Strings(name string, dst *[]string) {
	if q.err != nil {
		return
	}
	if vals := q.list(name); len(vals) > 0 {
		*dst = vals
	}
}

// ---- Body ----

// DecodeJSON leest een JSON body van hooguit MaxBodyBytes in dst. Een lege
// body is geen fout: dan blijft dst leeg en geeft DecodeJSON false terug,
// zodat de aanroeper niet valideert (zoals tonic).
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) (bool, error) {
	return DecodeJSONLimit(w, r, dst, MaxBodyBytes)
}

// BodyTooLarge is de fout voor een body groter dan limit bytes: 413
// problem+json. Gebruik hem ook bij een eigen http.MaxBytesReader.
func BodyTooLarge(limit int64) problem.Problem {
	return problem.NewWithDetail(http.StatusRequestEntityTooLarge, "Request body too large",
		fmt.Sprintf("The request body must not exceed %d bytes.", limit))
}

// DecodeJSONLimit is DecodeJSON met een eigen maximale grootte. Een te
// grote body geeft BodyTooLarge (413).
func DecodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) (bool, error) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if r.ContentLength == 0 || r.Method == http.MethodGet {
		return false, nil
	}
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return false, BodyTooLarge(tooLarge.Limit)
		}
		return false, NewBindError(BodyErrorPrefix + err.Error())
	}
	return true, nil
}

// ---- Validatie ----

// MaxPerPage is de grootste perPage die ValidatePaging toestaat.
const MaxPerPage = 100

// ValidatePaging controleert page ("omitempty,min=1") en perPage
// ("omitempty,min=1,max=100"); 0 betekent "niet opgegeven". typ is de naam
// van het parametertype.
func ValidatePaging(typ string, page, perPage int) []FieldError {
	var errs []FieldError
	if page < 0 {
		errs = append(errs, FieldError{typ + ".Page", "Page", "min", "1"})
	}
	switch {
	case perPage < 0:
		errs = append(errs, FieldError{typ + ".PerPage", "PerPage", "min", "1"})
	case perPage > MaxPerPage:
		errs = append(errs, FieldError{typ + ".PerPage", "PerPage", "max", strconv.Itoa(MaxPerPage)})
	}
	return errs
}

// Required geeft een "required"-fout als value leeg is.
func Required(typ, field, value string) []FieldError {
	if value == "" {
		return []FieldError{{Namespace: typ + "." + field, Field: field, Tag: "required"}}
	}
	return nil
}

// RequiredURL is "required,url": verplicht en een geldige URL.
func RequiredURL(typ, field, value string) []FieldError {
	if errs := Required(typ, field, value); errs != nil {
		return errs
	}
	return OptionalURL(typ, field, value)
}

// OptionalURL is "omitempty,url": leeg of een geldige URL.
func OptionalURL(typ, field, value string) []FieldError {
	if value != "" && !IsURL(value) {
		return []FieldError{{Namespace: typ + "." + field, Field: field, Tag: "url"}}
	}
	return nil
}

// OneOf is "required,oneof=...": verplicht en een van allowed.
func OneOf[S ~string](typ, field string, value S, allowed ...S) []FieldError {
	if errs := Required(typ, field, string(value)); errs != nil {
		return errs
	}
	if !slices.Contains(allowed, value) {
		params := make([]string, len(allowed))
		for i, a := range allowed {
			params[i] = string(a)
		}
		return []FieldError{{Namespace: typ + "." + field, Field: field, Tag: "oneof", Param: strings.Join(params, " ")}}
	}
	return nil
}

// IsURL volgt de url-regel van go-playground/validator: een schema plus een
// host, fragment of opaque deel (bij file: een pad).
func IsURL(s string) bool {
	s = strings.ToLower(s)
	if s == "" {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return false
	}
	if u.Scheme == "file" {
		return u.Path != "" && u.Path != "/"
	}
	return u.Host != "" || u.Fragment != "" || u.Opaque != ""
}
