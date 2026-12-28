package provider

import (
	"bytes"
	"encoding/json"
	"slices"
)

// supplementKind marks records with which one source completes entries another
// source owns, such as a book adding its class to an open spell. The content
// policy withholds them with their book, like every other record.
const supplementKind = "supplement"

type supplement struct {
	Target struct {
		Kind string   `json:"kind"`
		IDs  []string `json:"ids"`
	} `json:"target"`
	Set map[string]json.RawMessage   `json:"set"`
	Add map[string][]json.RawMessage `json:"add"`
}

// supplementsFor returns the supplements of one kind by the entry they change,
// in the order of the given records.
func supplementsFor(records []Record, kind string) (map[string][]supplement, error) {
	byID := make(map[string][]supplement)
	for _, record := range records {
		var value supplement
		if err := json.Unmarshal(record.Value, &value); err != nil || value.Target.Kind == "" ||
			value.Target.Kind == supplementKind || value.changesIdentity() {
			return nil, incompatible("supplement " + record.ID + " in " + record.ProviderAddonID + " is invalid")
		}
		if value.Target.Kind != kind {
			continue
		}
		for _, id := range value.Target.IDs {
			byID[id] = append(byID[id], value)
		}
	}
	return byID, nil
}

func (value supplement) changesIdentity() bool {
	for _, field := range []string{"id", "kind", "book"} {
		if _, set := value.Set[field]; set {
			return true
		}
		if _, added := value.Add[field]; added {
			return true
		}
	}
	return false
}

// withSupplements returns the record with whole top-level fields replaced and
// list entries appended. The record itself keeps its source and identity.
func withSupplements(record Record, supplements []supplement) (Record, error) {
	if len(supplements) == 0 {
		return record, nil
	}
	conflict := incompatible("a supplement does not fit " + record.Kind + "/" + record.ID)
	fields := make(map[string]json.RawMessage)
	if err := json.Unmarshal(record.Value, &fields); err != nil {
		return Record{}, conflict
	}
	for _, supplement := range supplements {
		for field, value := range supplement.Set {
			fields[field] = value
		}
		for field, values := range supplement.Add {
			var list []json.RawMessage
			if current, exists := fields[field]; exists && json.Unmarshal(current, &list) != nil {
				return Record{}, conflict
			}
			for _, value := range values {
				if !slices.ContainsFunc(list, func(have json.RawMessage) bool { return bytes.Equal(have, value) }) {
					list = append(list, value)
				}
			}
			encoded, err := json.Marshal(list)
			if err != nil {
				return Record{}, conflict
			}
			fields[field] = encoded
		}
	}
	value, err := json.Marshal(fields)
	if err != nil {
		return Record{}, conflict
	}
	record.Value = value
	if !validRecord(record) {
		return Record{}, conflict
	}
	return record, nil
}
