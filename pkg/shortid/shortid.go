// Package shortid generates short, URL-safe, unguessable identifiers.
package shortid

import (
	"crypto/rand"
	"errors"
)

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// DefaultLength gives 62^12 ≈ 3·10^21 combinations.
const DefaultLength = 12

// New returns a random base62 string of length n.
// It uses rejection sampling so every character is equally likely.
func New(n int) (string, error) {
	if n <= 0 {
		return "", errors.New("shortid: length must be positive")
	}
	const limit = 256 - 256%len(alphabet) // 248: largest multiple of 62 below 256
	out := make([]byte, 0, n)
	buf := make([]byte, n*2)
	for len(out) < n {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if int(b) < limit {
				out = append(out, alphabet[int(b)%len(alphabet)])
				if len(out) == n {
					break
				}
			}
		}
	}
	return string(out), nil
}

// Valid reports whether s looks like an id produced by New.
func Valid(s string) bool {
	if len(s) < 6 || len(s) > 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isAlnum(s[i]) {
			return false
		}
	}
	return true
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}
