package rules

import (
	"reflect"
	"testing"

	"github.com/pjunak/addon-dnd-engine/character"
)

func ammunitionFixture(t *testing.T) (character.Inputs, memoryRecords, Ruleset) {
	t.Helper()
	input, records, profile := magicGearFixture(t)
	for kind, entries := range newMemoryRecords([]Object{
		{"kind": "weapon", "id": "longbow", "name": "Longbow", "category": "martial", "range": "ranged", "damage": "1d8", "damageType": "piercing", "properties": []any{"ammunition", "two-handed"}, "ammunitionType": "Arrow"},
		{"kind": "gear", "id": "arrows", "name": "Arrows", "ammunitionType": "Arrow", "weightLb": 0.05},
		{"kind": "gear", "id": "bolts", "name": "Bolts", "ammunitionType": "Bolt"},
		{"kind": "gear", "id": "quiver", "name": "Quiver"},
		{"kind": "magic-item", "id": "plus-ammunition", "name": "Ammunition, +1, +2, or +3", "characterMechanics": "complete", "baseItem": Object{"kind": "ammunition", "bonus": []any{1, 2, 3}}},
		{"kind": "magic-item", "id": "burning", "name": "Burning Arrow", "characterMechanics": "complete", "baseItem": Object{"kind": "ammunition", "ids": []any{"arrows"}, "extraDamage": []any{Object{"damage": "1d6", "damageType": "fire"}}}},
		{"kind": "magic-item", "id": "story", "name": "Story Arrow", "characterMechanics": "narrative", "baseItem": Object{"kind": "ammunition", "ids": []any{"arrows"}}},
		{"kind": "magic-item", "id": "plus-longbow", "name": "+1 Longbow", "characterMechanics": "complete", "baseItem": Object{"kind": "weapon", "ids": []any{"longbow"}, "bonus": 1}},
	}).byKind {
		for id, entry := range entries {
			if records.byKind[kind] == nil {
				records.byKind[kind] = entries
			}
			records.byKind[kind][id] = entry
		}
	}
	return input, records, profile
}

func stackOf(id, kind, ref, location string, quantity int) character.Item {
	item := plainItem(id, kind, ref)
	item.Location, item.Quantity = location, quantity
	return item
}

func TestWeaponListsTheAmmunitionItShoots(t *testing.T) {
	input, records, profile := ammunitionFixture(t)
	magic := stackOf("magic", "magic-item", "plus-ammunition", "carried", 3)
	magic.BaseItemID, magic.Bonus = "arrows", 2
	input.Play.Inventory = []character.Item{
		plainItem("bow", "magic-item", "plus-longbow"), plainItem("other", "weapon", "blade"),
		stackOf("plain", "gear", "arrows", "carried", 18), magic,
		stackOf("fire", "magic-item", "burning", "equipped", 1), stackOf("tale", "magic-item", "story", "carried", 2),
		stackOf("bolts", "gear", "bolts", "carried", 20), stackOf("quiver", "gear", "quiver", "carried", 1),
		stackOf("home", "gear", "arrows", "stored", 40), stackOf("spent", "gear", "arrows", "carried", 0),
	}
	result := EvaluateCharacter(input, records, profile)
	if !result.Ready {
		t.Fatal(result.Issues)
	}
	attacks := map[string]character.Attack{}
	for _, attack := range result.Sheet.Weapons {
		attacks[attack.ItemID] = attack
	}
	bow := attacks["bow"]
	if attacks["other"].Ammunition != nil || len(bow.Ammunition) != 4 {
		t.Fatalf("ammunition rows: %+v %+v", attacks["other"].Ammunition, bow.Ammunition)
	}
	if bow.ExtraDamage != nil || len(bow.Modifiers) != 1 {
		t.Fatal("ammunition changed the weapon's own row", bow)
	}
	plus := character.Ammunition{ItemID: "magic", Name: "magic", Quantity: 3, AttackBonus: bow.AttackBonus + 2, Damage: withModifier("1d8", result.Sheet.Abilities["DEX"].Mod+3)}
	want := []character.Ammunition{
		{ItemID: "plain", Name: "plain", Quantity: 18, AttackBonus: bow.AttackBonus, Damage: bow.Damage}, plus,
		{ItemID: "fire", Name: "fire", Quantity: 1, AttackBonus: bow.AttackBonus, Damage: bow.Damage, ExtraDamage: []character.ExtraDamage{{Damage: "1d6", DamageType: "fire"}}},
		{ItemID: "tale", Name: "tale", Quantity: 2, AttackBonus: bow.AttackBonus, Damage: bow.Damage},
	}
	if !reflect.DeepEqual(bow.Ammunition, want) {
		t.Fatalf("ammunition\n got %+v\nwant %+v", bow.Ammunition, want)
	}
}

func TestCarriedMagicAmmunitionAsksWhatItIs(t *testing.T) {
	input, records, profile := ammunitionFixture(t)
	input.Play.Inventory = []character.Item{plainItem("bow", "weapon", "longbow"), stackOf("magic", "magic-item", "plus-ammunition", "carried", 3)}
	result := EvaluateCharacter(input, records, profile)
	if severityOf(result, "item-base:magic") != character.SeverityWarning || severityOf(result, "item-bonus:magic") != character.SeverityWarning {
		t.Fatal("carried ammunition did not ask for its picks", result.Issues)
	}
	options := result.Guidance.Equipment["magic"]
	if want := []character.Option{{ID: "arrows", Label: "Arrows"}, {ID: "bolts", Label: "Bolts"}}; !reflect.DeepEqual(options.BaseItems, want) || !reflect.DeepEqual(options.Bonuses, []int{1, 2, 3}) {
		t.Fatal("ammunition options", options)
	}
	for _, attack := range result.Sheet.Weapons {
		if attack.Ammunition != nil {
			t.Fatal("ammunition of no known type is shot", attack)
		}
	}
	input.Play.Inventory[1].Location = "stored"
	if result := EvaluateCharacter(input, records, profile); severityOf(result, "item-base:magic") != "" {
		t.Fatal("stored ammunition asks for its picks")
	}
}
