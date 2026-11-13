package domain

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MinIntervalSeconds = 10
	MinTimeoutMS       = 1
	MaxEmailLength     = 254
	MaxSlugLength      = 64
	MaxTagLength       = 64
	MaxTags            = 50
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func ValidateEmail(email string) error {
	normalized := NormalizeEmail(email)
	if normalized == "" {
		return fmt.Errorf("%w: email is required", ErrValidation)
	}
	if len(normalized) > MaxEmailLength {
		return fmt.Errorf("%w: email exceeds %d characters", ErrValidation, MaxEmailLength)
	}
	parsed, err := mail.ParseAddress(normalized)
	if err != nil || parsed.Address != normalized {
		return fmt.Errorf("%w: invalid email", ErrValidation)
	}
	return nil
}

func ValidateSlug(slug string) error {
	if slug == "" {
		return fmt.Errorf("%w: slug is required", ErrValidation)
	}
	if len(slug) > MaxSlugLength {
		return fmt.Errorf("%w: slug exceeds %d characters", ErrValidation, MaxSlugLength)
	}
	if !slugPattern.MatchString(slug) {
		return fmt.Errorf("%w: slug must contain only lowercase letters, digits and single hyphens", ErrValidation)
	}
	return nil
}

func ValidateIntervalSeconds(seconds int) error {
	if seconds < MinIntervalSeconds {
		return fmt.Errorf("%w: interval_seconds must be >= %d", ErrValidation, MinIntervalSeconds)
	}
	return nil
}

func ValidateTimeoutMS(timeoutMS int) error {
	if timeoutMS < MinTimeoutMS {
		return fmt.Errorf("%w: timeout_ms must be >= %d", ErrValidation, MinTimeoutMS)
	}
	return nil
}

func NormalizeTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	normalized := make([]string, 0, len(tags))
	for _, tag := range tags {
		trimmed := strings.TrimSpace(tag)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		normalized = append(normalized, trimmed)
	}
	return normalized
}

func ValidateTags(tags []string) error {
	normalized := NormalizeTags(tags)
	if len(normalized) > MaxTags {
		return fmt.Errorf("%w: at most %d tags are allowed", ErrValidation, MaxTags)
	}
	for _, tag := range normalized {
		if utf8.RuneCountInString(tag) > MaxTagLength {
			return fmt.Errorf("%w: tag %q exceeds %d characters", ErrValidation, tag, MaxTagLength)
		}
	}
	return nil
}
