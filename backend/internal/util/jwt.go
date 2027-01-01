package util

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	MinSecretLen = 32
	tokenTTL     = time.Hour
)

type Tokens struct{ key []byte }

func NewTokens(secret string) (*Tokens, error) {
	if len(secret) < MinSecretLen {
		return nil, errors.New("JWT_SECRET must be at least 32 bytes")
	}
	return &Tokens{key: []byte(secret)}, nil
}

func (t *Tokens) Issue(username string) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   username,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(tokenTTL)),
	}).SignedString(t.key)
}

// Verify returns the username a valid token was issued to.
func (t *Tokens) Verify(token string) (string, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired())
	if err != nil {
		return "", err
	}
	if claims.Subject == "" {
		return "", errors.New("token has no subject")
	}
	return claims.Subject, nil
}
