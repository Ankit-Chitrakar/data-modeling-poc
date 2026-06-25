package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
)

// identifierRe whitelists SQL-safe identifiers. Never interpolate a
// user-supplied identifier into SQL without passing this first.
var identifierRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func validateIdentifier(s, label string) error {
	if !identifierRe.MatchString(s) {
		return apperrors.NewValidationError(
			fmt.Sprintf("invalid %s %q: only letters, digits, and underscores allowed", label, s))
	}
	return nil
}

var validDataTypes = map[string]bool{
	"string": true, "date": true, "boolean": true, "number": true,
}

// normalizeFieldRules validates user-supplied rules against the field type and
// returns a clean value (zero value when req is nil).
func normalizeFieldRules(req *domain.FieldRules, dataType string) (domain.FieldRules, error) {
	if req == nil {
		return domain.FieldRules{}, nil
	}
	r := *req
	if r.Regex != "" {
		if dataType != "string" {
			return r, apperrors.NewValidationError("rules.regex only applies to string fields")
		}
		if _, err := regexp.Compile(r.Regex); err != nil {
			return r, apperrors.NewValidationError("rules.regex is not a valid regular expression: " + err.Error())
		}
	}
	if (r.Min != nil || r.Max != nil) && dataType != "number" {
		return r, apperrors.NewValidationError("rules.min/max only apply to number fields")
	}
	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		return r, apperrors.NewValidationError("rules.min cannot be greater than rules.max")
	}
	return r, nil
}

// modelTypeToPG maps an abstract model field type to a Postgres column type.
func modelTypeToPG(t string) string {
	switch strings.ToLower(t) {
	case "number":
		return "DOUBLE PRECISION"
	case "boolean":
		return "BOOLEAN"
	case "date":
		return "DATE"
	default:
		return "TEXT"
	}
}

// junkIdentityValues are treated as "no identity" and filtered out during load.
var junkIdentityValues = map[string]bool{
	"": true, "na": true, "null": true, "n/a": true, "none": true, "0": true,
}

func isJunkIdentity(v interface{}) bool {
	if v == nil {
		return true
	}
	return junkIdentityValues[strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", v)))]
}

// coerceValue converts a raw source value (often a string from CSV) into a Go
// value matching the model field's type, so it loads cleanly into the gold
// column. Unparseable / empty values become nil (data cleaning).
func coerceValue(modelType string, v interface{}) interface{} {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(fmt.Sprintf("%v", v))
	if s == "" {
		return nil
	}
	switch strings.ToLower(modelType) {
	case "number":
		switch n := v.(type) { // already-typed values from Postgres
		case float64:
			return n
		case float32:
			return float64(n)
		case int:
			return float64(n)
		case int32:
			return float64(n)
		case int64:
			return float64(n)
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil
		}
		return f
	case "boolean":
		if b, ok := v.(bool); ok {
			return b
		}
		b, err := strconv.ParseBool(s)
		if err != nil {
			return nil
		}
		return b
	case "date":
		if t, ok := v.(time.Time); ok { // Postgres DATE already decodes to time.Time
			return t
		}
		for _, layout := range []string{"2006-01-02", time.RFC3339, "2006/01/02", "01/02/2006"} {
			if t, err := time.Parse(layout, s); err == nil {
				return t
			}
		}
		return nil
	default: // string
		// pass through original typed value when already a string; else stringify
		if str, ok := v.(string); ok {
			return str
		}
		return s
	}
}
