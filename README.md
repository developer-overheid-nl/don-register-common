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
- `httpserver`: router op `net/http` met CORS, `API-Version`-header, request-logging, panic recovery en problem+json voor 404/405, plus helpers voor JSON-responses en het binden en valideren van query, pad en body.
- `logging`: JSON-logger en adapters voor Gin, cron en line-oriented output.
- `pagination`: pagination model, normalisatie en HTTP response headers.
- `problem`: Problem Details response types.
- `query`: query helpers zoals SQL LIKE escaping en filter counts.
- `router`: Gin/CORS/API-version bootstrap.
- `shortid`: korte, URL-veilige resource-ID's van 9 tekens (`shortid.New()`), met dezelfde tekens als de bestaande ID's van teris-io/shortid (die waren 9 of 10 tekens).
- `typesense`: Typesense configuratie, base document en upsert helper.

## Gebruik

Voeg de module toe aan een register-service:

```bash
go get github.com/developer-overheid-nl/don-register-common
```

Gebruik vanuit register-repos bij voorkeur kleine wrappers of type aliases als
de bestaande package-API stabiel moet blijven.

### Gestructureerde logging

Maak één JSON-logger voor de applicatie en installeer de adapters bij het
opstarten:

```go
logger, err := logging.NewJSONLogger(os.Stdout, "oss-register", os.Getenv("LOG_LEVEL"))
if err != nil {
    return err
}
slog.SetDefault(logger)
database.ConfigureDefaultLogging(logger)

engine.Use(logging.NewGinMiddleware(logger))
database.ConfigureLogging(db, logger)
```

Een lege `LOG_LEVEL` gebruikt `info`. De ondersteunde waarden zijn `debug`,
`info`, `warn` en `error`. De logger voegt het opgegeven `app`-veld toe aan
iedere regel. Applicaties voegen per event minimaal `component` en `operation`
toe. De Gin-middleware logt 4xx-responses als `INFO`, 5xx-responses als
`ERROR`, en neemt bewust geen querystring op in `path`.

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
git tag v0.1.0
git push origin v0.1.0
```

Een tag met formaat `v*.*.*` triggert de release workflow. Die workflow draait
lint en tests en maakt daarna automatisch een GitHub Release aan.

Werk daarna afhankelijke registers bij naar de tag:

```bash
go get github.com/developer-overheid-nl/don-register-common@v0.1.0
go mod tidy
```

Gebruik voor major versie 2 of hoger pas een tag zoals `v2.0.0` nadat ook het
modulepad volgens Go modules is aangepast naar `/v2`.
