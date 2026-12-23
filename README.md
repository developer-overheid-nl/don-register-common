# DON Register Common

Gedeelde Go-packages voor de DON register-services.

Deze module bevat infrastructuurcode die zowel door `don-api-register` als
`don-oss-register` gebruikt wordt. De domeinlogica blijft in de afzonderlijke
registers; deze repository bevat alleen generieke helpers en kleine
bouwstenen.

## Packages

- `auth`: OAuth 2.0 `client_credentials` HTTP-client met automatische tokenvernieuwing.
- `database`: Postgres/GORM connectie- en logginghelpers.
- `env`: omgevingsvariabelen lezen met defaults (`String`, `Int`, `Bool`, `Duration`) en lokaal een optioneel `.env` laden (`Load`).
- `filters`: gedeelde filter response-modellen en option builders.
- `httpclient`: HTTP helpers en TOOI organisatielabel lookup.
- `httpserver`: router op `net/http` en `go-chi/chi` met CORS, `API-Version`-header, request-logging, panic recovery en problem+json voor 404/405, plus helpers voor JSON-responses en het binden en valideren van query, pad en body.
- `logging`: JSON-logger en adapters voor cron en line-oriented output.
- `pagination`: pagination model, normalisatie en HTTP response headers.
- `problem`: Problem Details response types.
- `query`: query helpers zoals SQL LIKE escaping en filter counts.
- `shortid`: korte, URL-veilige resource-ID's van 9 tekens (`shortid.New()`), met dezelfde tekens als de bestaande ID's van teris-io/shortid (die waren 9 of 10 tekens).
- `typesense`: Typesense configuratie, base document en upsert helper.

## Gebruik

Voeg de module toe aan een register-service:

```bash
go get github.com/developer-overheid-nl/don-register-common/v2
```

Vanaf v2 is het modulepad `github.com/developer-overheid-nl/don-register-common/v2`;
imports gaan dus via `.../don-register-common/v2/<pakket>`.

Gebruik vanuit register-repos bij voorkeur kleine wrappers of type aliases als
de bestaande package-API stabiel moet blijven.

### Gestructureerde logging

Maak één JSON-logger voor de applicatie, geef die mee aan de router en
installeer de adapters bij het opstarten:

```go
logger, err := logging.NewJSONLogger(os.Stdout, "oss-register", os.Getenv("LOG_LEVEL"))
if err != nil {
    return err
}
slog.SetDefault(logger)
database.ConfigureDefaultLogging(logger)

router := httpserver.New(apiVersion, httpserver.Options{Logger: logger})
database.ConfigureLogging(db, logger)
```

Een lege `LOG_LEVEL` gebruikt `info`. De ondersteunde waarden zijn `debug`,
`info`, `warn` en `error`. De logger voegt het opgegeven `app`-veld toe aan
iedere regel. Applicaties voegen per event minimaal `component` en `operation`
toe. De `httpserver`-router logt per request één event (`method`, `route`,
`path`, `status_code`, `duration_ms`, `response_bytes`): 4xx-responses als
`INFO`, 5xx-responses als `ERROR`, en neemt bewust geen querystring op in
`path`.

### HTTP-server

`httpserver` vervangt gin, fizz, tonic en validator met alleen `net/http`:

```go
rt := httpserver.New(apiVersion, httpserver.Options{
    CORS:   httpserver.CORSOptions{ExposeHeaders: []string{"API-Version", "Link"}},
    Logger: logger,
})
rt.Handle(http.MethodGet, "/v1/apis/{id}",
    httpserver.Endpoint(http.StatusOK, httpserver.FromRequest(bindIdParams), controller.RetrieveApi))
rt.Handle(http.MethodGet, "/v1/openapi.json", serveOAS)
rt.AllowHead("/v1/openapi.json")
```

Onbekende paden geven 404 en een andere methode 405 (met `Allow`), beide als
problem+json. Bind- en validatiefouten worden via `WriteError` een 400
`Request validation failed`; met `WithErrorWriter` kan een register dat per
veld rapporteren (`BindError.Fields`).

## Ontwikkelen

Voer de tests uit met:

```bash
go test ./...
```

Bij wijzigingen in deze module moeten de afhankelijke register-repos hun
`go.mod` bijwerken naar de nieuwe pseudo-version of tag.

## Releasen

Deze module volgt de standaard Go module release-flow: een semver git-tag is de
packageversie. Een GitHub Release is handig voor zichtbaarheid, maar Go gebruikt
de git-tag zelf.

Maak na het mergen naar `main` een tag:

```bash
git checkout main
git pull
git tag v2.0.0
git push origin v2.0.0
```

Een tag met formaat `v*.*.*` triggert de release workflow. Die workflow draait
lint en tests en maakt daarna automatisch een GitHub Release aan.

Werk daarna afhankelijke registers bij naar de tag:

```bash
go get github.com/developer-overheid-nl/don-register-common/v2@v2.0.0
go mod tidy
```

Het modulepad eindigt op `/v2`, zoals Go modules voor major versie 2 vereist.
Bij een volgende major versie (`v3.0.0`) moet het modulepad mee naar `/v3`.
