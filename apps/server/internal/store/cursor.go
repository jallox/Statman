package store

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
)

const cursorSeparator = "|"

type pageCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func EncodeCursor(createdAt time.Time, id uuid.UUID) string {
	raw := createdAt.UTC().Format(time.RFC3339Nano) + cursorSeparator + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func EncodeIDCursor(id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}

func decodePageCursor(value string) (*pageCursor, error) {
	if value == "" {
		return nil, nil
	}

	if decoded, err := base64.RawURLEncoding.DecodeString(value); err == nil {
		parts := strings.SplitN(string(decoded), cursorSeparator, 2)
		if len(parts) == 2 {
			createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
			if err != nil {
				return nil, fmt.Errorf("%w: invalid cursor timestamp", domain.ErrValidation)
			}
			id, err := uuid.Parse(parts[1])
			if err != nil {
				return nil, fmt.Errorf("%w: invalid cursor id", domain.ErrValidation)
			}
			return &pageCursor{CreatedAt: createdAt, ID: id}, nil
		}
	}

	id, err := uuid.Parse(value)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid cursor", domain.ErrValidation)
	}
	return &pageCursor{ID: id}, nil
}

func decodeIDCursor(value string) (*int64, error) {
	if value == "" {
		return nil, nil
	}

	candidates := []string{value}
	if decoded, err := base64.RawURLEncoding.DecodeString(value); err == nil {
		candidates = append([]string{string(decoded)}, candidates...)
	}

	for _, candidate := range candidates {
		id, err := strconv.ParseInt(candidate, 10, 64)
		if err == nil && id > 0 {
			return &id, nil
		}
	}
	return nil, fmt.Errorf("%w: invalid cursor", domain.ErrValidation)
}
