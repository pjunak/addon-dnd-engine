package rules

import (
	"encoding/json"
	"testing"
)

func TestEvidenceNamesTrainedToolsAndWeapons(t *testing.T) {
	input, source, profile := characterFixture(t)
	records := source.(memoryRecords)
	background := recordByID(records, "background", "artisan")
	background["toolProficiency"] = "brush-set"
	records.byKind["background"]["artisan"] = mustJSON(background)
	class := recordByID(records, "class", "fighter")
	class["startingProficiencies"] = Object{"weapons": []any{"simple", "long-hook"}}
	records.byKind["class"]["fighter"] = mustJSON(class)
	records.byKind["tool"] = map[string]json.RawMessage{"brush-set": mustJSON(Object{"kind": "tool", "id": "brush-set", "name": "Painter's Brushes"})}
	records.byKind["weapon"] = map[string]json.RawMessage{"long-hook": mustJSON(Object{"kind": "weapon", "id": "long-hook", "name": "Long Hook"})}
	result := EvaluateCharacter(input, records, profile)
	names := map[string]string{}
	for _, row := range result.Evidence {
		names[row.Reference.Kind+":"+row.Reference.ID] = row.Name
	}
	if names["tool:brush-set"] != "Painter's Brushes" || names["weapon:long-hook"] != "Long Hook" {
		t.Fatalf("trained with %+v, named %v", result.Sheet.Proficiencies, names)
	}
}
