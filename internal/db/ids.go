package db

import (
	"crypto/rand"
)

const (
	defaultIDLength = 7
	base36Alphabet  = "0123456789abcdefghijklmnopqrstuvwxyz"
)

// GenerateBase36ID returns a cryptographically random lowercase base36 ID.
func GenerateBase36ID() (string, error) {
	result := make([]byte, defaultIDLength)
	for i := range result {
		var b [1]byte
		for {
			_, err := rand.Read(b[:])
			if err != nil {
				return "", err
			}
			// 252 is the largest multiple of 36 below 256. Rejecting the
			// remaining bytes avoids modulo bias.
			if b[0] < 252 {
				result[i] = base36Alphabet[int(b[0])%len(base36Alphabet)]
				break
			}
		}
	}
	return string(result), nil
}
