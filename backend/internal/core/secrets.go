package core

import (
	"crypto/rand"
	"crypto/sha256"
	"strings"
)

const (
	keyPrefix = "voc_live_"
	// Letters and digits that cannot be mistaken for each other when read aloud or typed.
	codeLetters = "ABCDEFGHJKMNPQRSTVWXYZ23456789"
)

// Only hashes are stored. The secrets are long and random, so a fast hash is enough.
func hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func newKey() string { return keyPrefix + rand.Text() + rand.Text() }

// newCode looks like VOC-K7QM-2XRT-9HBD: easy to type, and about 59 bits of chance.
func newCode() string {
	code := []byte("VOC")
	for len(code) < 18 {
		if (len(code)-3)%5 == 0 {
			code = append(code, '-')
		}
		var b [1]byte
		_, _ = rand.Read(b[:])
		// Skipping the last few values keeps every letter equally likely.
		if limit := 256 - 256%len(codeLetters); int(b[0]) < limit {
			code = append(code, codeLetters[int(b[0])%len(codeLetters)])
		} else if code[len(code)-1] == '-' {
			code = code[:len(code)-1]
		}
	}
	return string(code)
}

// tidyCode forgives spaces, missing dashes and small letters.
func tidyCode(typed string) string {
	var letters []byte
	for _, b := range []byte(strings.ToUpper(typed)) {
		if b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' {
			letters = append(letters, b)
		}
	}
	if len(letters) != 15 {
		return ""
	}
	return string(letters[:3]) + "-" + string(letters[3:7]) + "-" + string(letters[7:11]) + "-" + string(letters[11:])
}
