// Package env leest configuratie uit omgevingsvariabelen en laadt lokaal een
// optioneel .env-bestand.
package env

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Load laadt de opgegeven .env-bestanden (standaard ".env") in de omgeving.
// Een ontbrekend bestand is geen fout: in een container komt de configuratie
// uit echte omgevingsvariabelen. Variabelen die al gezet zijn, worden niet
// overschreven.
func Load(paths ...string) error {
	if len(paths) == 0 {
		paths = []string{".env"}
	}

	for _, path := range paths {
		err := loadFile(path)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			continue
		}

		return fmt.Errorf("env: %s laden: %w", path, err)
	}

	return nil
}

func loadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	vars, err := parse(string(data))
	if err != nil {
		return err
	}

	for _, kv := range vars {
		if _, set := os.LookupEnv(kv[0]); set {
			continue
		}

		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return err
		}
	}

	return nil
}

// IsSet meldt of de variabele gezet is en niet leeg is.
func IsSet(key string) bool {
	_, ok := lookup(key)

	return ok
}

// String geeft de waarde van key, of def als die niet gezet of leeg is.
func String(key, def string) string {
	if value, ok := lookup(key); ok {
		return value
	}

	return def
}

// Int geeft de waarde van key als int, of def als die niet gezet of leeg is.
func Int(key string, def int) (int, error) {
	value, ok := lookup(key)
	if !ok {
		return def, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return def, fmt.Errorf("env: %s is geen geheel getal: %q", key, value)
	}

	return parsed, nil
}

// Bool geeft de waarde van key als bool, of def als die niet gezet of leeg is.
// Geldige waarden zijn die van strconv.ParseBool (1, t, true, 0, f, false, ...).
func Bool(key string, def bool) (bool, error) {
	value, ok := lookup(key)
	if !ok {
		return def, nil
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return def, fmt.Errorf("env: %s is geen boolean: %q", key, value)
	}

	return parsed, nil
}

// Duration geeft de waarde van key als time.Duration (bijv. "30s"), of def als
// die niet gezet of leeg is.
func Duration(key string, def time.Duration) (time.Duration, error) {
	value, ok := lookup(key)
	if !ok {
		return def, nil
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return def, fmt.Errorf("env: %s is geen duur: %q", key, value)
	}

	return parsed, nil
}

func lookup(key string) (string, bool) {
	value, ok := os.LookupEnv(key)
	value = strings.TrimSpace(value)

	return value, ok && value != ""
}
