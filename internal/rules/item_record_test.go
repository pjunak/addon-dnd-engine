package rules

import (
	"slices"
	"testing"

	"github.com/pjunak/addon-dnd-engine/character"
)

// itemPartsFixture is a level 1 human with the given items and scores of 10.
func itemPartsFixture(t *testing.T, items []Object, inventory ...character.Item) (character.Inputs, memoryRecords, Ruleset) {
	t.Helper()
	input, records, profile := itemGrantFixture(t)
	for id, body := range newMemoryRecords(items).byKind["magic-item"] {
		records.byKind["magic-item"][id] = body
	}
	input.Play.Inventory = inventory
	return input, records, profile
}

func TestAPickedVariantGivesItsEffects(t *testing.T) {
	stone := Object{"kind": "magic-item", "id": "stone", "name": "Stone", "characterMechanics": "complete", "grants": Object{"languages": []any{"stonetalk"}}, "variants": []any{
		Object{"id": "swift", "name": "Swift", "characterEffects": []any{Object{"target": "abilityScore", "key": "DEX", "mode": "add", "value": 2, "limit": 20}}},
		Object{"id": "warm", "name": "Warm", "grants": Object{"resistances": []any{"cold"}, "languages": []any{"flametalk"}}},
		Object{"id": "hard", "name": "Hard", "characterEffects": []any{Object{"target": "armorClass", "mode": "add", "value": 1}}},
	}}
	first, second := itemCard("a", "A", "stone"), itemCard("b", "B", "stone")
	input, records, profile := itemPartsFixture(t, []Object{stone}, first, second)
	plain := EvaluateCharacter(input, records, profile)
	if !hasChoiceIssue(plain, "item-variant:a") || contains(stringsOf(view(plain.Sheet)["resistances"]), "cold") {
		t.Fatal("an unpicked kind must ask without applying anything", plain.Issues)
	}
	input.Play.Inventory[0].VariantID, input.Play.Inventory[1].VariantID = "swift", "warm"
	picked := EvaluateCharacter(input, records, profile)
	if hasChoiceIssue(picked, "item-variant:a") || picked.Sheet.Abilities["DEX"].Score != plain.Sheet.Abilities["DEX"].Score+2 {
		t.Fatal("the picked kind's ability increase is missing", picked.Issues, picked.Sheet.Abilities["DEX"])
	}
	languages := stringsOf(view(picked.Sheet)["languages"])
	if !contains(stringsOf(view(picked.Sheet)["resistances"]), "cold") || !contains(languages, "stonetalk") || !contains(languages, "flametalk") {
		t.Fatal("a different kind of the same item applies beside it, with the record's own grants", view(picked.Sheet)["resistances"], languages)
	}
	guidance := picked.Guidance.Equipment["a"].Variants
	if len(guidance) != 3 || guidance[0] != (character.Option{ID: "swift", Label: "Swift"}) {
		t.Fatal("the kinds are offered in the record's order", guidance)
	}
	input.Play.Inventory[1].VariantID = "swift"
	if score := EvaluateCharacter(input, records, profile).Sheet.Abilities["DEX"].Score; score != picked.Sheet.Abilities["DEX"].Score {
		t.Fatal("two copies of one kind do not stack", score)
	}
	input.Play.Inventory[1].VariantID = "unknown"
	if result := EvaluateCharacter(input, records, profile); !hasChoiceIssue(result, "item-variant:b") || result.Ready {
		t.Fatal("a kind the record does not offer blocks", result.Issues)
	}
}

func TestALimitedIncreaseNeverLowersAScore(t *testing.T) {
	for _, row := range []struct{ base, want int }{{17, 19}, {19, 20}, {20, 20}, {24, 24}} {
		result := character.Result{}
		sources := []characterEffectSource{{Active: true, Effects: []character.Effect{{Target: character.TargetAbilityScore, Key: "CON", Mode: character.ModeAdd, Value: 2, Limit: 20}}}}
		if score := effectNumber(row.base, character.TargetAbilityScore, "CON", sources, &result); score != row.want {
			t.Errorf("%d became %d, not %d", row.base, score, row.want)
		}
	}
	for _, effect := range []character.Effect{
		{Target: character.TargetArmorClass, Mode: character.ModeAdd, Value: 1, Limit: 20},
		{Target: character.TargetAbilityScore, Key: "CON", Mode: character.ModeMinimum, Value: 19, Limit: 20},
		{Target: character.TargetAbilityScore, Key: "CON", Mode: character.ModeAdd, Value: -2, Limit: 20},
	} {
		if validCharacterEffect(effect) {
			t.Error("a limit needs a positive ability score addition", effect)
		}
	}
}

func TestAnItemGivesWhatItsWearersSpeciesGains(t *testing.T) {
	belt := Object{"kind": "magic-item", "id": "belt", "name": "Belt", "characterMechanics": "complete", "byWearer": []any{
		Object{"notSpecies": []any{"stonefolk"}, "grants": Object{"senses": Object{"darkvision": 60}}},
		Object{"species": []any{"stonefolk"}, "grants": Object{"resistances": []any{"poison"}}},
	}}
	input, records, profile := itemPartsFixture(t, []Object{belt}, itemCard("belt", "Belt", "belt"))
	input.Build.Species = "human"
	result := EvaluateCharacter(input, records, profile)
	if result.Sheet.Senses["darkvision"] != 60 || contains(stringsOf(view(result.Sheet)["resistances"]), "poison") {
		t.Fatal("a human gains only the part for other species", result.Sheet.Senses, view(result.Sheet)["resistances"])
	}
	if parts, valid := itemWearerParts(belt, "stonefolk"); !valid || len(parts) != 1 || object(parts[0]["grants"])["resistances"] == nil {
		t.Fatal("the species' own part applies to it", parts)
	}
	if parts, valid := itemWearerParts(belt, ""); !valid || len(parts) != 0 {
		t.Fatal("no species is not another species", parts)
	}
}

func TestMalformedItemPartsBlock(t *testing.T) {
	kind := Object{"id": "one", "name": "One"}
	for name, fields := range map[string]Object{
		"one variant":       {"variants": []any{kind}},
		"repeated variant":  {"variants": []any{kind, kind}},
		"nameless variant":  {"variants": []any{kind, Object{"id": "two"}}},
		"unknown field":     {"variants": []any{kind, Object{"id": "two", "name": "Two", "attunement": true}}},
		"both conditions":   {"byWearer": []any{Object{"species": []any{"a"}, "notSpecies": []any{"b"}}}},
		"no condition":      {"byWearer": []any{Object{"grants": Object{}}}},
		"malformed effects": {"byWearer": []any{Object{"notSpecies": []any{"a"}, "characterEffects": "strong"}}},
		"malformed grants":  {"byWearer": []any{Object{"notSpecies": []any{"a"}, "grants": []any{}}}},
	} {
		item := Object{"kind": "magic-item", "id": "broken", "name": "Broken", "characterMechanics": "complete"}
		for field, value := range fields {
			item[field] = value
		}
		input, records, profile := itemPartsFixture(t, []Object{item}, itemCard("broken", "Broken", "broken"))
		input.Build.Species = "human"
		if result := EvaluateCharacter(input, records, profile); !hasChoiceIssue(result, "item-effects:broken") {
			t.Errorf("%s: accepted %v", name, fields)
		}
	}
}

func TestChargesCastSpellsAndReturnAtDawn(t *testing.T) {
	wand := Object{"kind": "magic-item", "id": "wand", "name": "Wand", "characterMechanics": "complete", "grants": Object{
		"resources": []any{Object{"key": "charges", "name": "Charges", "fixed": 7, "recharge": []any{Object{"on": "dawn", "amount": Object{"roll": "1d6+1"}}}}},
		"spells": []any{
			Object{"ids": []any{"blessing"}, "resource": "charges", "saveDC": 15},
			Object{"ids": []any{"blessing"}, "resource": Object{"key": "charges", "cost": 2}, "castAtLevel": 2, "saveDC": 15},
		}}}
	input, records, profile := itemPartsFixture(t, []Object{wand}, itemCard("wand", "Wand", "wand"))
	result := EvaluateCharacter(input, records, profile)
	granted := result.SpellOptions.Granted
	if len(granted) != 2 || granted[0].Key != "item:wand:blessing" || granted[1].Key != "item:wand:blessing@2" || granted[1].SaveDC != 15 || granted[1].CastResourceCost != 2 {
		t.Fatal("each level the wand casts is its own spell", granted)
	}
	at := slices.IndexFunc(result.Sheet.Resources, func(resource character.Resource) bool { return resource.Key == "item:wand:charges" })
	if at < 0 || result.Sheet.Resources[at].Recharge[0] != (character.Recharge{On: character.RechargeDawn, Amount: character.RechargeAmount{Roll: "1d6+1"}}) {
		t.Fatal("the charges say how they return", result.Sheet.Resources)
	}
	decisions := decisionsFrom(Object{"resourceUses": Object{"item:wand:charges": 3}})
	applyRest(decisions, result.Sheet.Calculation, character.RestLong)
	if remaining := decisions.ResourceUses["item:wand:charges"]; remaining != 3 {
		t.Fatal("a rest is not dawn", remaining)
	}
}

func TestAnItemRaisesTheProficiencyBonus(t *testing.T) {
	prism := Object{"kind": "magic-item", "id": "prism", "name": "Prism", "characterMechanics": "complete",
		"characterEffects": []any{Object{"target": "proficiencyBonus", "mode": "add", "value": 1}}}
	input, records, profile := itemPartsFixture(t, []Object{prism}, itemCard("prism", "Prism", "prism"))
	plain := input
	plain.Play.Inventory = nil
	before, after := EvaluateCharacter(plain, records, profile).Sheet, EvaluateCharacter(input, records, profile).Sheet
	if after.Derived.ProficiencyBonus != before.Derived.ProficiencyBonus+1 || after.Spellcasting.PerClass[0].SaveDC != before.Spellcasting.PerClass[0].SaveDC+1 {
		t.Fatal("the bonus and what uses it rise by one", after.Derived.ProficiencyBonus, after.Spellcasting.PerClass)
	}
}
