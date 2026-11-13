package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateEmail(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		wantErr bool
	}{
		{name: "valid", email: "user@example.com"},
		{name: "valid normalized", email: " User@Example.COM "},
		{name: "empty", email: "", wantErr: true},
		{name: "missing at", email: "user.example.com", wantErr: true},
		{name: "missing domain", email: "user@", wantErr: true},
		{name: "display name", email: "User <user@example.com>", wantErr: true},
		{name: "too long", email: strings.Repeat("a", MaxEmailLength) + "@example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEmail(tt.email)
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrValidation)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestNormalizeEmail(t *testing.T) {
	assert.Equal(t, "user@example.com", NormalizeEmail("  User@Example.COM  "))
}

func TestValidateSlug(t *testing.T) {
	tests := []struct {
		name    string
		slug    string
		wantErr bool
	}{
		{name: "valid", slug: "status-page"},
		{name: "valid digits", slug: "page2"},
		{name: "empty", slug: "", wantErr: true},
		{name: "uppercase", slug: "Status", wantErr: true},
		{name: "leading hyphen", slug: "-status", wantErr: true},
		{name: "double hyphen", slug: "status--page", wantErr: true},
		{name: "underscore", slug: "status_page", wantErr: true},
		{name: "too long", slug: strings.Repeat("a", MaxSlugLength+1), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateSlug(tt.slug)
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrValidation)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidateIntervalSeconds(t *testing.T) {
	assert.NoError(t, ValidateIntervalSeconds(MinIntervalSeconds))
	assert.ErrorIs(t, ValidateIntervalSeconds(MinIntervalSeconds-1), ErrValidation)
}

func TestValidateTimeoutMS(t *testing.T) {
	assert.NoError(t, ValidateTimeoutMS(MinTimeoutMS))
	assert.ErrorIs(t, ValidateTimeoutMS(-1), ErrValidation)
}

func TestNormalizeTags(t *testing.T) {
	assert.Equal(t, []string{"api", "prod"}, NormalizeTags([]string{" api ", "", "prod", "api", "  "}))
}

func TestValidateTags(t *testing.T) {
	assert.NoError(t, ValidateTags([]string{"api", "prod"}))
	assert.NoError(t, ValidateTags([]string{"  ", "api"}))
	assert.ErrorIs(t, ValidateTags([]string{strings.Repeat("a", MaxTagLength+1)}), ErrValidation)

	tooMany := make([]string, MaxTags+1)
	for i := range tooMany {
		tooMany[i] = strings.Repeat("a", i+1)
	}
	assert.ErrorIs(t, ValidateTags(tooMany), ErrValidation)
}

func TestDomainErrors(t *testing.T) {
	assert.True(t, errors.Is(ErrNotFound, ErrNotFound))
	assert.NotErrorIs(t, ErrConflict, ErrValidation)
}
