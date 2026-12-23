package env

import (
	"fmt"
	"strings"
)

// parse leest de inhoud van een .env-bestand. Ondersteund, zoals godotenv:
//   - KEY=waarde en KEY: waarde, met optioneel "export " ervoor;
//   - lege regels en regels die met # beginnen;
//   - waarden tussen enkele quotes (letterlijk) of dubbele quotes (met \n,
//     \r, \t, \", \\ en over meerdere regels);
//   - commentaar na een waarde zonder quotes, als er een spatie voor de #
//     staat.
//
// Variabelen als ${VAR} worden niet ingevuld.
func parse(src string) ([][2]string, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.TrimPrefix(src, "\ufeff")

	var vars [][2]string

	line := 0
	for len(src) > 0 {
		line++

		var cur string

		cur, src = cutLine(src)
		trimmed := strings.TrimSpace(cur)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		trimmed = strings.TrimPrefix(trimmed, "export ")

		sep := strings.IndexAny(trimmed, "=:")
		if sep <= 0 {
			return nil, fmt.Errorf("regel %d: geen KEY=waarde", line)
		}

		key := strings.TrimSpace(trimmed[:sep])
		if strings.ContainsAny(key, " \t") {
			return nil, fmt.Errorf("regel %d: ongeldige naam %q", line, key)
		}

		rest := strings.TrimLeft(trimmed[sep+1:], " \t")

		var (
			value string
			err   error
		)

		switch {
		case strings.HasPrefix(rest, "'"), strings.HasPrefix(rest, `"`):
			value, src, line, err = quoted(rest, src, line)
			if err != nil {
				return nil, err
			}
		default:
			if i := strings.Index(rest, " #"); i >= 0 {
				rest = rest[:i]
			}

			value = strings.TrimSpace(rest)
		}

		vars = append(vars, [2]string{key, value})
	}

	return vars, nil
}

// quoted leest een waarde die met een quote begint; die mag bij dubbele
// quotes doorlopen op volgende regels.
func quoted(rest, src string, line int) (string, string, int, error) {
	q := rest[0]
	body := rest[1:]
	start := line

	for {
		if end := closingQuote(body, q); end >= 0 {
			value := body[:end]
			if q == '"' {
				value = unescape(value)
			}

			return value, src, line, nil
		}

		if q == '\'' || len(src) == 0 {
			return "", src, line, fmt.Errorf("regel %d: quote niet gesloten", start)
		}

		var next string

		next, src = cutLine(src)
		line++
		body += "\n" + next
	}
}

func closingQuote(s string, q byte) int {
	for i := 0; i < len(s); i++ {
		switch {
		case q == '"' && s[i] == '\\':
			i++
		case s[i] == q:
			return i
		}
	}

	return -1
}

func unescape(s string) string {
	var b strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])

			continue
		}

		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case '"', '\\':
			b.WriteByte(s[i])
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}

	return b.String()
}

func cutLine(s string) (string, string) {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i], s[i+1:]
	}

	return s, ""
}
