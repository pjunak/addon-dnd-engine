package rules

import (
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strconv"
)

type Object map[string]any

type Records interface {
	Value(kind, id string) (json.RawMessage, bool)
	Values(kind string) []json.RawMessage
}

func DecodeObject(body json.RawMessage) (Object, bool) {
	var value Object
	if len(body) == 0 || json.Unmarshal(body, &value) != nil || value == nil {
		return nil, false
	}
	return value, true
}

func recordByID(records Records, kind, id string) Object {
	if records == nil || id == "" {
		return nil
	}
	if cached, ok := records.(interface{ recordObject(string, string) Object }); ok {
		return cached.recordObject(kind, id)
	}
	body, exists := records.Value(kind, id)
	if !exists {
		return nil
	}
	value, _ := DecodeObject(body)
	return value
}

// recordView lends an immutable record within this calculation, like
// recordCatalog. Callers must copy any nested values they put in mutable output;
// calculations that change a source record must keep using recordByID.
func recordView(records Records, kind, id string) Object {
	if records == nil || id == "" {
		return nil
	}
	if cached, ok := records.(interface{ recordView(string, string) Object }); ok {
		return cached.recordView(kind, id)
	}
	return recordByID(records, kind, id)
}

func recordList(records Records, kind string) []Object {
	if records == nil {
		return []Object{}
	}
	result := make([]Object, 0)
	for _, body := range records.Values(kind) {
		if value, valid := DecodeObject(body); valid {
			result = append(result, value)
		}
	}
	return result
}

// recordCatalog lends read-only records for catalog scans. Within an
// evaluation the list is shared and sorted by ID; callers copy before changing.
func recordCatalog(records Records, kind string) []Object {
	if cached, ok := records.(interface{ recordCatalog(string) []Object }); ok {
		return cached.recordCatalog(kind)
	}
	return recordList(records, kind)
}

// classFeatures lends the feature records of a class, and without an
// evaluation's cache every feature record.
func classFeatures(records Records, classID string) []Object {
	if cached, ok := records.(interface{ classFeatures(string) []Object }); ok {
		return cached.classFeatures(classID)
	}
	return recordCatalog(records, "feature")
}

// acquiredFeatures lists the features a class and its subclass have granted by
// a level. Option features, which have a category, are only acquired when a
// choice picks them.
func acquiredFeatures(classID string, level int, subclassID string, records Records) []Object {
	features := classFeatures(records, classID)
	result := make([]Object, 0, len(features))
	for _, feature := range features {
		if text(feature["classId"]) != classID || text(feature["category"]) != "" || integer(feature["level"], 0) > level {
			continue
		}
		if owner := text(feature["subclassId"]); owner != "" && owner != subclassID {
			continue
		}
		result = append(result, feature)
	}
	return result
}

func object(value any) Object {
	switch current := value.(type) {
	case Object:
		return current
	case map[string]any:
		return Object(current)
	default:
		return nil
	}
}

func objects(value any) []Object {
	items := values(value)
	if items == nil {
		return nil
	}
	result := make([]Object, 0, len(items))
	for _, item := range items {
		if current := object(item); current != nil {
			result = append(result, current)
		}
	}
	return result
}

func values(value any) []any {
	switch current := value.(type) {
	case []any:
		return current
	case []string:
		return anyStrings(current)
	case []Object:
		result := make([]any, len(current))
		for index := range current {
			result[index] = current[index]
		}
		return result
	default:
		return nil
	}
}

func stringsOf(value any) []string {
	items := values(value)
	if items == nil {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if current, ok := item.(string); ok {
			result = append(result, current)
		}
	}
	return result
}

func number(value any, fallback float64) float64 {
	var result float64
	switch current := value.(type) {
	case float64:
		result = current
	case float32:
		result = float64(current)
	case int:
		result = float64(current)
	case int64:
		result = float64(current)
	case json.Number:
		parsed, err := current.Float64()
		if err != nil {
			return fallback
		}
		result = parsed
	default:
		return fallback
	}
	if math.IsNaN(result) || math.IsInf(result, 0) {
		return fallback
	}
	return result
}

func integer(value any, fallback int) int {
	return int(math.Floor(number(value, float64(fallback))))
}

func text(value any) string {
	result, _ := value.(string)
	return result
}

func truth(value any) bool {
	result, _ := value.(bool)
	return result
}

// sortedKeys gives map-driven checks a stable order, so issue lists are
// deterministic.
func sortedKeys[V any](values map[string]V) []string {
	return slices.Sorted(maps.Keys(values))
}

func contains(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

func unique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// wholeNumber reads a whole number written as text, such as a level map key
// or a number matched in a string, or returns fallback.
func wholeNumber(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
