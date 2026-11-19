//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"statman/apps/server/qa"
)

func TestAuthLoginSessionAndCSRF(t *testing.T) {
	server := qa.NewTestServer(t)

	owner := server.CreateUser(t, "owner")

	failed := server.Request(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    owner.User.Email,
		"password": "wrong-password",
	}, "")
	assert.Equal(t, http.StatusUnauthorized, failed.Status)
	assert.Contains(t, strings.ToLower(failed.Header.Get("Content-Type")), "application/problem+json")

	session := server.Login(t, owner.User.Email, owner.Password)
	assert.NotEmpty(t, session.CSRFToken)

	me := server.Request(t, http.MethodGet, "/api/v1/auth/me", nil, "")
	require.Equal(t, http.StatusOK, me.Status)
	var mePayload struct {
		User        map[string]any `json:"user"`
		Permissions []string       `json:"permissions"`
		CSRFToken   string         `json:"csrf_token"`
	}
	require.NoError(t, json.Unmarshal(me.Body, &mePayload))
	assert.Equal(t, owner.User.Email, mePayload.User["email"])
	assert.Contains(t, mePayload.Permissions, "*")
	assert.Equal(t, session.CSRFToken, mePayload.CSRFToken)

	withoutCSRF := server.Request(t, http.MethodPost, "/api/v1/monitor-groups", map[string]string{
		"name": "Operations",
	}, "")
	assert.Equal(t, http.StatusForbidden, withoutCSRF.Status)

	created := server.Request(t, http.MethodPost, "/api/v1/monitor-groups", map[string]string{
		"name": "Operations",
	}, session.CSRFToken)
	assert.Equal(t, http.StatusCreated, created.Status, string(created.Body))

	logout := server.Request(t, http.MethodPost, "/api/v1/auth/logout", nil, session.CSRFToken)
	assert.Equal(t, http.StatusNoContent, logout.Status)

	afterLogout := server.Request(t, http.MethodGet, "/api/v1/auth/me", nil, "")
	assert.Equal(t, http.StatusUnauthorized, afterLogout.Status)
}

func TestAuthRBACRejectsViewerWrites(t *testing.T) {
	server := qa.NewTestServer(t)
	viewer := server.CreateUser(t, "viewer")
	session := server.Login(t, viewer.User.Email, viewer.Password)

	read := server.Request(t, http.MethodGet, "/api/v1/monitors", nil, "")
	assert.Equal(t, http.StatusOK, read.Status)

	write := server.Request(t, http.MethodPost, "/api/v1/monitors", map[string]any{
		"name":   "forbidden",
		"type":   "http",
		"config": map[string]any{"url": "https://example.com"},
	}, session.CSRFToken)
	assert.Equal(t, http.StatusForbidden, write.Status)

	logout := server.Request(t, http.MethodPost, "/api/v1/auth/logout", nil, session.CSRFToken)
	require.Equal(t, http.StatusNoContent, logout.Status)

	unauthenticated := server.Request(t, http.MethodGet, "/api/v1/monitors", nil, "")
	assert.Equal(t, http.StatusUnauthorized, unauthenticated.Status)
}

func TestAuthSessionCookieIsHttpOnly(t *testing.T) {
	server := qa.NewTestServer(t)
	owner := server.CreateUser(t, "owner")

	response := server.Request(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    owner.User.Email,
		"password": owner.Password,
	}, "")
	require.Equal(t, http.StatusOK, response.Status)

	cookies := response.Header.Values("Set-Cookie")
	require.NotEmpty(t, cookies)
	assert.Contains(t, strings.ToLower(cookies[0]), "httponly")
	assert.Contains(t, cookies[0], "statman_session=")
	assert.Contains(t, strings.ToLower(cookies[0]), "samesite=lax")
}
