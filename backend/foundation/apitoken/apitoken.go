// Package apitoken is the format of the API tokens outside programs send as
// "Authorization: Bearer gee_<token id>_<secret>" (table 2000000160 API Token). The token ID
// finds the token's row; only the SHA-256 of the secret is stored, so the token cannot be read
// back from the database.
package apitoken

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// Prefix starts every token
const Prefix = "gee_"

// idBytes / secretBytes: the random bytes of the token ID (base32, 16 characters) and of the
// secret (base64url without padding, 43 characters)
const (
	idBytes     = 10
	secretBytes = 32
)

var idEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// New makes a token: its ID, the token to give to the user (once) and the hash to store
func New() (id, token, hash string, err error) {
	raw := make([]byte, idBytes+secretBytes)
	_, err = rand.Read(raw)
	if err != nil {
		return "", "", "", err
	}
	id = idEncoding.EncodeToString(raw[:idBytes])
	secret := base64.RawURLEncoding.EncodeToString(raw[idBytes:])
	return id, Prefix + id + "_" + secret, Hash(secret), nil
}

// Hash is the stored form of a secret: its SHA-256, hex
func Hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Parse splits a token into its ID and secret; ok false when it does not have the format
func Parse(token string) (id, secret string, ok bool) {
	rest, found := strings.CutPrefix(token, Prefix)
	if !found {
		return "", "", false
	}
	id, secret, found = strings.Cut(rest, "_")
	if !found || len(id) != idEncoding.EncodedLen(idBytes) || len(secret) != base64.RawURLEncoding.EncodedLen(secretBytes) {
		return "", "", false
	}
	_, err := idEncoding.DecodeString(id)
	if err != nil {
		return "", "", false
	}
	_, err = base64.RawURLEncoding.DecodeString(secret)
	if err != nil {
		return "", "", false
	}
	return id, secret, true
}

// Matches compares a secret with a stored hash in constant time
func Matches(secret, hash string) bool {
	return subtle.ConstantTimeCompare([]byte(Hash(secret)), []byte(strings.ToLower(hash))) == 1
}

// FromHeader takes the token from an Authorization header ("Bearer gee_…"); ok false when the
// header is not a bearer token of this kind (then the request is not a token request)
func FromHeader(header string) (token string, ok bool) {
	scheme, value, found := strings.Cut(strings.TrimSpace(header), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, Prefix) {
		return "", false
	}
	return value, true
}
