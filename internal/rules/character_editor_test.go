package rules

import (
	"fmt"
	"github.com/pjunak/addon-dnd-engine/character"
	"slices"
	"strings"
	"testing"
)

func TestIncrementalBuildCanSaveWithoutAllowingInvalidValues(t *testing.T) {
	_, records, profile := characterFixture(t)
	input := character.Blank()
	check := func(want bool) {
		t.Helper()
		result := EvaluateCharacter(input, records, profile)
		if (len(result.Guidance.SaveIssues) == 0) != want {
			t.Fatalf("save issues do not match save eligibility: %+v", result.Guidance)
		}
		if truth(view(result.Guidance)["canSave"]) != want {
			t.Fatalf("canSave=%v; issues=%+v", view(result.Guidance)["canSave"], result.Issues)
		}
	}
	check(true)
	input.Build.BaseScores["STR"] = profile.Constants.PointBuy.Min
	check(true)
	input.Build.BaseScores["STR"] = profile.Constants.PointBuy.Max + 1
	check(false)
	for _, ability := range Abilities {
		input.Build.BaseScores[ability] = profile.Constants.PointBuy.Max
	}
	check(false)
	input.Build.Method = "array"
	input.Build.BaseScores = map[string]int{"STR": 15}
	check(true)
	input.Build.BaseScores["DEX"] = 15
	check(false)
}

func TestClassOptionsRespectMulticlassPrerequisites(t *testing.T) {
	input, source, profile := characterFixture(t)
	records := source.(memoryRecords)
	records.byKind["class"]["mage"] = mustJSON(Object{"kind": "class", "id": "mage", "name": "Mage", "hitDie": "d6", "multiclassRequirements": Object{"INT": 13}})
	fighter := recordByID(records, "class", "fighter")
	fighter["multiclassRequirements"] = Object{"STR|DEX": 13}
	records.byKind["class"]["fighter"] = mustJSON(fighter)
	result := EvaluateCharacter(input, records, profile)
	for _, option := range objects(view(result.Guidance)["classOptions"]) {
		if text(option["id"]) == "mage" {
			t.Fatal("offered unqualified multiclass")
		}
	}
	input.Build.Method = "point-buy"
	input.Build.BaseScores["INT"] = 13
	result = EvaluateCharacter(input, records, profile)
	found := false
	for _, option := range objects(view(result.Guidance)["classOptions"]) {
		found = found || text(option["id"]) == "mage"
	}
	if !found {
		t.Fatal("qualified class absent", view(result.Guidance)["classOptions"])
	}
}

func TestEquipmentControlsRespectAvailabilityAndAttunement(t *testing.T) {
	input, source, profile := characterFixture(t)
	records := source.(memoryRecords)
	extra := newMemoryRecords([]Object{
		{"kind": "magic-item", "id": "amulet", "name": "Amulet", "attunement": true, "characterMechanics": "complete", "characterEffects": []any{}},
		{"kind": "magic-item", "id": "unknown", "name": "Item with a wrong effect", "characterEffects": []any{Object{"target": "luck", "mode": "add", "value": 1}}},
		{"kind": "magic-item", "id": "plain", "name": "Item described in text"},
		{"kind": "weapon", "id": "dagger", "name": "Dagger"},
	})
	for kind, rows := range extra.byKind {
		records.byKind[kind] = rows
	}
	ref := &character.Reference{Kind: "magic-item", ID: "amulet"}
	input.Play.Inventory = []character.Item{
		{ID: "first", Reference: ref, Name: "Amulet", Quantity: 1, Location: "carried", Attuned: true},
		{ID: "second", Reference: ref, Name: "Spare amulet", Quantity: 1, Location: "carried"},
		{ID: "empty", Reference: &character.Reference{Kind: "weapon", ID: "dagger"}, Name: "Dagger", Quantity: 0, Location: "carried"},
		{ID: "weapon", Reference: &character.Reference{Kind: "weapon", ID: "dagger"}, Name: "Dagger", Quantity: 1, Location: "carried"},
		{ID: "unknown", Reference: &character.Reference{Kind: "magic-item", ID: "unknown"}, Name: "Unknown", Quantity: 1, Location: "carried"},
		{ID: "plain", Reference: &character.Reference{Kind: "magic-item", ID: "plain"}, Name: "Plain", Quantity: 1, Location: "carried"},
	}
	profile.Constants.Character.UniqueAttunement = true
	result := EvaluateCharacter(input, records, profile)
	guidance := object(view(result.Guidance)["equipment"])
	if truth(object(guidance["second"])["canAttune"]) || truth(object(guidance["empty"])["canEquip"]) || truth(object(guidance["unknown"])["canEquip"]) || truth(object(guidance["weapon"])["canAttune"]) || !truth(object(guidance["weapon"])["canEquip"]) || !truth(object(guidance["plain"])["canEquip"]) {
		t.Fatal("offered invalid equipment action", guidance)
	}
	input.Play.Inventory[0].Attuned = false
	guidance = object(view(EvaluateCharacter(input, records, profile).Guidance)["equipment"])
	if !truth(object(guidance["second"])["canAttune"]) {
		t.Fatal("available attunement option missing", guidance)
	}
	view(result.Sheet)["attunement"] = Object{"count": 3, "limit": 3}
	if truth(object(characterEquipmentOptions(input, records, profile, &result)["second"])["canAttune"]) {
		t.Fatal("offered attunement beyond capacity")
	}
}

func TestSaveBlockersIncludeUnknownScoresAndUnavailableOrigins(t *testing.T) {
	for _, partial := range []bool{false, true} {
		for _, field := range []string{"ability", "species", "background"} {
			t.Run(fmt.Sprintf("%s/partial=%t", field, partial), func(t *testing.T) {
				input, records, profile := characterFixture(t)
				if partial {
					input = character.Blank()
				}
				var id string
				switch field {
				case "ability":
					input.Build.BaseScores["LUCK"] = 10
					id = "unknown-ability:LUCK"
				case "species":
					input.Build.Species = "unavailable"
					id = "unavailable-species"
				case "background":
					input.Build.Background = "unavailable"
					id = "unavailable-background"
				}
				result := EvaluateCharacter(input, records, profile)
				found := false
				for _, issue := range result.Guidance.SaveIssues {
					found = found || issue.ID == id
				}
				if result.Ready || truth(view(result.Guidance)["canSave"]) || !found {
					t.Fatal("invalid supplied value must block both saving and play with a reason", result.Ready, result.Issues, view(result.Guidance)["saveIssues"])
				}
			})
		}
	}
}

func TestMapDrivenIssuesKeepAStableOrder(t *testing.T) {
	input, records, profile := characterFixture(t)
	input.Play.Currency = map[string]float64{"dd": 1, "aa": 1, "cc": 1, "bb": 1}
	want := []string{"currency:aa", "currency:bb", "currency:cc", "currency:dd"}
	for range 20 {
		var got []string
		for _, issue := range EvaluateCharacter(input, records, profile).Issues {
			if strings.HasPrefix(issue.ID, "currency:") {
				got = append(got, issue.ID)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("currency issues = %v, want %v", got, want)
		}
	}
}
