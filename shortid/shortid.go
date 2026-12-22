// Package shortid maakt korte, URL-veilige ID's voor resources, in hetzelfde
// formaat als de ID's die de registers tot nu toe met teris-io/shortid maakten
// (bijv. "a2amj_gDg").
package shortid

import "crypto/rand"

// Length is het aantal tekens van een ID.
const Length = 9

// alphabet bevat precies 64 URL-veilige tekens, zodat elke willekeurige byte
// zonder afwijking op een teken valt (byte & 63).
const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ_-"

// New geeft een nieuw willekeurig ID van Length tekens (54 bits entropie).
func New() string {
	buf := make([]byte, Length)
	// crypto/rand.Read faalt volgens de documentatie nooit (sinds Go 1.24).
	_, _ = rand.Read(buf)

	for i, b := range buf {
		buf[i] = alphabet[b&63]
	}

	return string(buf)
}
