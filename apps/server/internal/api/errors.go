package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"statman/apps/server/internal/domain"
)

const maxBodyBytes = 1 << 20

type problem struct {
	Type     string `json:"type"`
	Title    string `json:"title"`
	Status   int    `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Instance string `json:"instance,omitempty"`
}

// WriteProblem writes err as an RFC 7807 problem document without leaking internal details.
func WriteProblem(w http.ResponseWriter, r *http.Request, err error) {
	status, title := classify(err)
	if status == http.StatusInternalServerError {
		slog.Error("request failed",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.String("error", err.Error()),
		)
	}
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	detail := ""
	if status == http.StatusUnprocessableEntity {
		detail = strings.TrimSpace(strings.TrimPrefix(err.Error(), domain.ErrValidation.Error()+":"))
	}
	writeProblemDetail(w, r, status, title, detail)
}

// WriteProblemStatus writes a problem document for an explicit HTTP status.
func WriteProblemStatus(w http.ResponseWriter, r *http.Request, status int, title, detail string) {
	writeProblemDetail(w, r, status, title, detail)
}

func writeProblemDetail(w http.ResponseWriter, r *http.Request, status int, title, detail string) {
	body := problem{
		Type:     problemType(status),
		Title:    title,
		Status:   status,
		Detail:   detail,
		Instance: r.URL.Path,
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func classify(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return http.StatusUnprocessableEntity, "Validation failed"
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized, "Unauthorized"
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, "Forbidden"
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "Not found"
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, "Conflict"
	case errors.Is(err, domain.ErrRateLimited):
		return http.StatusTooManyRequests, "Too many requests"
	default:
		return http.StatusInternalServerError, "Internal server error"
	}
}

func problemType(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "https://statman.dev/errors/bad-request"
	case http.StatusUnauthorized:
		return "https://statman.dev/errors/unauthorized"
	case http.StatusForbidden:
		return "https://statman.dev/errors/forbidden"
	case http.StatusNotFound:
		return "https://statman.dev/errors/not-found"
	case http.StatusMethodNotAllowed:
		return "https://statman.dev/errors/method-not-allowed"
	case http.StatusConflict:
		return "https://statman.dev/errors/conflict"
	case http.StatusUnprocessableEntity:
		return "https://statman.dev/errors/validation"
	case http.StatusTooManyRequests:
		return "https://statman.dev/errors/rate-limited"
	case http.StatusNotImplemented:
		return "https://statman.dev/errors/not-implemented"
	default:
		return "https://statman.dev/errors/internal"
	}
}

// DecodeJSON decodes a single strict JSON value with a bounded body size.
func DecodeJSON(r *http.Request, target any) error {
	_, err := decodeJSONBody(r, target)
	return err
}

func decodeJSONBody(r *http.Request, target any) ([]byte, error) {
	if r.Body == nil {
		return nil, fmt.Errorf("%w: request body is required", domain.ErrValidation)
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: unable to read request body", domain.ErrValidation)
	}
	if len(body) > maxBodyBytes {
		return nil, fmt.Errorf("%w: request body exceeds %d bytes", domain.ErrValidation, maxBodyBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return nil, fmt.Errorf("%w: invalid JSON body", domain.ErrValidation)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("%w: request body must contain a single JSON value", domain.ErrValidation)
	}
	return body, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
