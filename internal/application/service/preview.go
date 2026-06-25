package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
)

// PreviewModel runs the same Extract→merge the materialize pipeline does, but
// entirely in memory: it returns the unified rows plus a validation report and
// never writes a gold table. This powers the "Generate / Preview" button.
func (s *MaterializationService) PreviewModel(ctx context.Context, modelID uuid.UUID, req *dto.PreviewRequest) (*dto.PreviewResponse, error) {
	fields, err := s.modelRepo.ListModelFieldsByModelID(ctx, modelID)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return nil, apperrors.NewValidationError("model has no fields yet")
	}

	fieldType := make(map[string]string, len(fields))
	for _, f := range fields {
		fieldType[f.Name] = f.DataType
	}

	identityKey, err := resolveIdentityKey(fields, req.IdentityKey)
	if err != nil {
		return nil, err
	}

	catalog, err := s.mappingRepo.GetCatalogMappingsByModelID(ctx, modelID)
	if err != nil {
		return nil, err
	}
	if len(catalog) == 0 {
		return nil, apperrors.NewValidationError("no field mappings found — map at least one source column first")
	}

	goldCols, groups, err := s.planGroups(ctx, catalog, identityKey)
	if err != nil {
		return nil, err
	}
	columns := make([]string, len(goldCols))
	for i, c := range goldCols {
		columns[i] = c.Name
	}

	// Phase A — parallel extract every source group (read-only).
	results := make([]extractResult, len(groups))
	connCache := newConnCache(s.connRepo)
	var (
		mu       sync.Mutex
		firstErr error
		wg       sync.WaitGroup
		sem      = make(chan struct{}, extractConcurrency)
	)
	for i, g := range groups {
		wg.Add(1)
		go func(i int, g sourceGroup) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res, err := s.extractGroup(ctx, connCache, g, identityKey, fieldType)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			results[i] = res
		}(i, g)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	// Merge in memory: COALESCE non-null values across sources, keyed by identity.
	merged, skipped := mergeResults(results, columns, identityKey)

	// Validate every merged row against the user-defined field rules.
	violations := validateRows(fields, merged, identityKey)

	rowCount := len(merged)
	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := merged
	if len(out) > limit {
		out = out[:limit]
	}

	return &dto.PreviewResponse{
		ModelID:        modelID.String(),
		IdentityKey:    identityKey,
		Columns:        columns,
		SourcesMerged:  len(results) - skipped,
		SourcesSkipped: skipped,
		RowCount:       rowCount,
		ValidRows:      rowCount - distinctViolationRows(violations),
		ViolationCount: len(violations),
		Violations:     violations,
		Rows:           out,
	}, nil
}

// resolveIdentityKey picks the primary key: the explicit request value (must be
// flagged is_identity_key) or the single field flagged as the key.
func resolveIdentityKey(fields []*domain.ModelField, requested string) (string, error) {
	var keys []string
	for _, f := range fields {
		if f.IsIdentityKey != nil && *f.IsIdentityKey {
			keys = append(keys, f.Name)
		}
	}
	if requested != "" {
		for _, k := range keys {
			if k == requested {
				return requested, nil
			}
		}
		return "", apperrors.NewValidationError(
			fmt.Sprintf("identity_key %q is not a field flagged is_identity_key", requested))
	}
	switch len(keys) {
	case 0:
		return "", apperrors.NewValidationError("no primary key set — flag one field with is_identity_key=true")
	case 1:
		return keys[0], nil
	default:
		return "", apperrors.NewValidationError(
			"multiple identity keys found; pass identity_key to choose one: " + strings.Join(keys, ", "))
	}
}

// mergeResults folds all source groups into one row per identity value, with
// later non-null values overwriting nulls (the in-memory COALESCE merge).
func mergeResults(results []extractResult, columns []string, identityKey string) ([]map[string]interface{}, int) {
	order := make([]string, 0)
	byID := make(map[string]map[string]interface{})
	skipped := 0

	for _, res := range results {
		if res.skipped {
			skipped++
			continue
		}
		for _, row := range res.rows {
			idv := row[identityKey]
			if idv == nil {
				continue
			}
			key := fmt.Sprintf("%v", idv)
			acc, ok := byID[key]
			if !ok {
				acc = make(map[string]interface{}, len(columns))
				for _, c := range columns {
					acc[c] = nil
				}
				byID[key] = acc
				order = append(order, key)
			}
			for _, c := range columns {
				if v, present := row[c]; present && v != nil {
					acc[c] = v // non-null incoming wins
				}
			}
		}
	}

	out := make([]map[string]interface{}, 0, len(order))
	for _, k := range order {
		out = append(out, byID[k])
	}
	return out, skipped
}

// validateRows applies each field's rules across all merged rows.
func validateRows(fields []*domain.ModelField, rows []map[string]interface{}, identityKey string) []dto.PreviewViolation {
	var violations []dto.PreviewViolation
	seen := make(map[string]map[string]int) // field -> value -> first row index

	regexCache := map[string]*regexp.Regexp{}

	for i, row := range rows {
		identity := row[identityKey]
		for _, f := range fields {
			isPK := f.IsIdentityKey != nil && *f.IsIdentityKey
			notNull := f.Rules.NotNull || f.IsRequired || isPK
			unique := f.Rules.Unique || isPK

			v := row[f.Name]
			empty := isEmptyValue(v)

			if notNull && empty {
				violations = append(violations, dto.PreviewViolation{
					RowIndex: i, Identity: identity, Field: f.Name, Rule: "not_null",
					Value: v, Message: "value is required but null/empty",
				})
				continue // skip further checks on a missing value
			}
			if empty {
				continue
			}

			if unique {
				if seen[f.Name] == nil {
					seen[f.Name] = map[string]int{}
				}
				sv := fmt.Sprintf("%v", v)
				if first, dup := seen[f.Name][sv]; dup {
					violations = append(violations, dto.PreviewViolation{
						RowIndex: i, Identity: identity, Field: f.Name, Rule: "unique",
						Value: v, Message: fmt.Sprintf("duplicate value (first seen at row %d)", first),
					})
				} else {
					seen[f.Name][sv] = i
				}
			}

			if f.Rules.Min != nil || f.Rules.Max != nil {
				if fv, ok := toFloat(v); ok {
					if f.Rules.Min != nil && fv < *f.Rules.Min {
						violations = append(violations, dto.PreviewViolation{
							RowIndex: i, Identity: identity, Field: f.Name, Rule: "min",
							Value: v, Message: fmt.Sprintf("value %v below minimum %v", v, *f.Rules.Min),
						})
					}
					if f.Rules.Max != nil && fv > *f.Rules.Max {
						violations = append(violations, dto.PreviewViolation{
							RowIndex: i, Identity: identity, Field: f.Name, Rule: "max",
							Value: v, Message: fmt.Sprintf("value %v above maximum %v", v, *f.Rules.Max),
						})
					}
				}
			}

			if f.Rules.Regex != "" {
				re := regexCache[f.Rules.Regex]
				if re == nil {
					re, _ = regexp.Compile(f.Rules.Regex)
					regexCache[f.Rules.Regex] = re
				}
				if re != nil && !re.MatchString(fmt.Sprintf("%v", v)) {
					violations = append(violations, dto.PreviewViolation{
						RowIndex: i, Identity: identity, Field: f.Name, Rule: "regex",
						Value: v, Message: "value does not match pattern " + f.Rules.Regex,
					})
				}
			}

			if len(f.Rules.Enum) > 0 {
				sv := fmt.Sprintf("%v", v)
				allowed := false
				for _, e := range f.Rules.Enum {
					if e == sv {
						allowed = true
						break
					}
				}
				if !allowed {
					violations = append(violations, dto.PreviewViolation{
						RowIndex: i, Identity: identity, Field: f.Name, Rule: "enum",
						Value: v, Message: "value not in allowed set " + strings.Join(f.Rules.Enum, ","),
					})
				}
			}
		}
	}
	return violations
}

func distinctViolationRows(violations []dto.PreviewViolation) int {
	rows := map[int]bool{}
	for _, v := range violations {
		rows[v.RowIndex] = true
	}
	return len(rows)
}

func isEmptyValue(v interface{}) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}

func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
