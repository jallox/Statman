package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

const randomTokenBytes = 32

func newSessionCredentials() (token, csrf string, err error) {
	token, err = randomToken()
	if err != nil {
		return "", "", err
	}
	return token, csrfTokenForSession(token), nil
}

func newAPIToken() (raw, prefix string, err error) {
	secret, err := randomToken()
	if err != nil {
		return "", "", err
	}
	prefix = secret[:8]
	return "stm_" + prefix + "_" + secret, prefix, nil
}

func randomToken() (string, error) {
	bytes := make([]byte, randomTokenBytes)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return base64.RawStdEncoding.EncodeToString(sum[:])
}

func csrfTokenForSession(sessionToken string) string {
	sum := sha256.Sum256([]byte("csrf:" + sessionToken))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func validAPIToken(raw string) bool {
	const apiTokenLength = len("stm_") + 8 + len("_") + 43
	return len(raw) == apiTokenLength && strings.HasPrefix(raw, "stm_") && raw[12] == '_'
}
