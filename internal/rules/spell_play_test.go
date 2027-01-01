package rules

import (
	"encoding/json"
	"testing"
)

func spellPlayRecords() memoryRecords {
	records := syntheticRecords()
	additional := newMemoryRecords([]Object{
		{"kind": "spell", "id": "spark", "name": "Spark", "level": 0, "school": "Evocation", "castingTime": "Action", "classes": []any{"wizard", "warlock"}},
		{"kind": "spell", "id": "ward", "name": "Ward", "level": 1, "school": "Abjuration", "castingTime": "Action", "classes": []any{"wizard", "warlock"}},
		{"kind": "spell", "id": "find-path", "name": "Find Path", "level": 1, "ritual": true, "school": "Divination", "castingTime": "1 minute", "classes": []any{"wizard", "warlock"}},
		{"kind": "spell", "id": "other", "name": "Other", "level": 3, "school": "Divination", "classes": []any{"cleric"}},
		{"kind": "feat", "id": "gift", "name": "Gift", "grants": Object{"castingAbility": Object{"choose": []any{"INT", "CHA"}}, "spells": []any{
			Object{"id": "gift-cantrip", "choose": 1, "spellLevel": 0, "from": Object{"class": []any{"wizard"}}, "default": "spark"},
			Object{"id": "gift-spell", "choose": 1, "spellLevel": 1, "from": Object{"school": []any{"Abjuration"}, "castingTime": []any{"Action"}}, "free": "1/long"},
		}}},
		{"kind": "feat", "id": "marked", "category": "mark", "grants": Object{"spellList": []any{"ward"}}},
		{"kind": "feat", "id": "special-slot", "grants": Object{"spellSlot": Object{"count": 1, "level": Object{"divisor": 1, "max": 9}, "restriction": "mark"}}},
	})
	for kind, values := range additional.byKind {
		if records.byKind[kind] == nil {
			records.byKind[kind] = map[string]json.RawMessage{}
		}
		for key, value := range values {
			records.byKind[kind][key] = value
		}
	}
	return records
}

func TestGrantedSpellsChooseAbilityAndUseFreeCast(t *testing.T) {
	records, profile := spellPlayRecords(), syntheticRuleset(t)
	state := decisionsFrom(Object{"classes": []any{Object{"classId": "wizard", "level": 5}}, "feats": []any{Object{"featId": "gift"}}, "currency": Object{"gp": 100}})
	apply := func(change Object) {
		t.Helper()
		next, err := applyPlayFixture(state, change, records, profile)
		if err != nil {
			t.Fatal(err)
		}
		state = next
	}
	apply(Object{"operation": "select-grant-spell", "key": "feat:gift:gift-cantrip", "ref": "spark", "selected": false})
	hydrated := hydrateView(state, records, &profile).Sheet
	choice := objects(object(hydrated["spellcasting"])["pendingChoices"])[0]
	if len(stringsOf(choice["picked"])) != 0 {
		t.Fatal("Explicitly cleared default was selected again")
	}
	apply(Object{"operation": "select-grant-spell", "key": "feat:gift:gift-cantrip", "ref": "spark", "selected": true})
	apply(Object{"operation": "select-grant-spell", "key": "feat:gift:gift-spell", "ref": "ward", "selected": true})
	apply(Object{"operation": "select-casting-ability", "key": "feat:gift:casting-ability", "ability": "CHA"})
	apply(Object{"operation": "cast-granted-spell", "key": "feat:gift:ward", "slot": "charge:feat:gift:gift-spell"})
	if uses, spent := state.ResourceUses["charge:feat:gift:gift-spell"]; !spent || uses != 0 {
		t.Fatalf("Uses = %+v", state.ResourceUses)
	}
	before, _ := json.Marshal(state)
	if _, err := applyPlayFixture(state, Object{"operation": "cast-granted-spell", "key": "feat:gift:ward", "slot": "charge:feat:gift:gift-spell"}, records, profile); err == nil {
		t.Fatal("Repeated an exhausted free cast")
	}
	after, _ := json.Marshal(state)
	if string(before) != string(after) {
		t.Fatal("Rejected cast changed state")
	}
	apply(Object{"operation": "cast-granted-spell", "key": "feat:gift:ward", "slot": "slot-2"})
	apply(Object{"operation": "rest", "rest": "long"})
	if _, spent := state.ResourceUses["charge:feat:gift:gift-spell"]; spent {
		t.Fatal("Long rest did not restore grant")
	}
	options := view(SpellOptions(state, Hydrate(state, records, profile).Sheet, records, profile))
	for _, entry := range objects(options["pendingChoices"]) {
		if text(entry["key"]) == "feat:gift:gift-spell" && (contains(stringsOf(entry["eligibleSpellIds"]), "find-path") || !contains(stringsOf(entry["eligibleSpellIds"]), "ward")) {
			t.Fatalf("Eligibility = %+v", entry)
		}
	}
	if state.GrantCastingAbilities["feat:gift:casting-ability"] != "CHA" {
		t.Fatal("Lost authored state")
	}
	if _, err := applyPlayFixture(state, Object{"operation": "select-casting-ability", "key": "feat:gift:casting-ability", "ability": "STR"}, records, profile); err == nil {
		t.Fatal("Accepted unavailable casting ability")
	}
}

func TestCopyingSpellsAndRitualsAreAtomicAndPreserveInventory(t *testing.T) {
	records, profile := spellPlayRecords(), syntheticRuleset(t)
	cost := ScrollCopyCost(1, profile)
	state := decisionsFrom(Object{"classes": []any{Object{"classId": "wizard", "level": 5}}, "currency": Object{"gp": cost + 7, "sp": 11}, "inventory": []any{Object{"id": "scroll", "name": "Scroll of Find Path", "spellRef": "find-path", "qty": 2}, Object{"id": "other", "name": "Scroll of Ward", "qty": 1}}})
	change := Object{"operation": "copy-spell", "classId": "wizard", "ref": "find-path", "scrollId": "scroll", "acquisitionId": "copy"}
	next, err := applyPlayFixture(state, change, records, profile)
	if err != nil {
		t.Fatal(err)
	}
	if next.Currency["gp"] != 7 || next.Inventory[0].Qty != 1 || len(next.Spellbook["wizard"]) != 1 {
		t.Fatalf("Copy = %+v", next)
	}
	if state.Inventory[0].Qty != 2 {
		t.Fatal("Changed input")
	}
	if _, err = applyPlayFixture(next, change, records, profile); err == nil {
		t.Fatal("Charged twice for an already learned spell")
	}
	ritual, err := applyPlayFixture(next, Object{"operation": "cast-ritual", "classId": "wizard", "ref": "find-path"}, records, profile)
	if err != nil {
		t.Fatal(err)
	}
	if len(ritual.ResourceUses) != 0 {
		t.Fatal("Ritual consumed a slot")
	}
	for _, change := range []Object{
		{"operation": "copy-spell", "classId": "wizard", "ref": "ward", "scrollId": "other"},
		{"operation": "copy-spell", "classId": "wizard", "ref": "other", "scrollId": ""},
		{"operation": "cast-ritual", "classId": "wizard", "ref": "ward"},
	} {
		if _, err := applyPlayFixture(state, change, records, profile); err == nil {
			t.Fatalf("Accepted %+v", change)
		}
	}
	poor := state.clone()
	poor.Currency["gp"] = cost - 1
	if _, err = applyPlayFixture(poor, change, records, profile); err == nil {
		t.Fatal("Allowed copying without enough GP")
	}
}

func TestLevelUpSpellSwapAndRestrictedSlots(t *testing.T) {
	records, profile := spellPlayRecords(), syntheticRuleset(t)
	state := decisionsFrom(Object{"classes": []any{Object{"classId": "warlock", "level": 5}}, "preparedSpells": Object{"warlock": []any{"ward"}}})
	next, err := applyPlayFixture(state, Object{"operation": "swap-spell", "classId": "warlock", "out": "ward", "ref": "find-path"}, records, profile)
	if err != nil {
		t.Fatal(err)
	}
	swap := next.SpellSwaps[0]
	if swap.Out != "ward" || swap.In != "find-path" || swap.ClassLevel != 5 || !contains(next.PreparedSpells["warlock"], "find-path") {
		t.Fatalf("Swap = %+v", next)
	}
	if _, err = applyPlayFixture(state, Object{"operation": "swap-spell", "classId": "warlock", "out": "ward", "ref": "other"}, records, profile); err == nil {
		t.Fatal("Accepted ineligible swap")
	}
	state.Feats = []string{"marked", "special-slot"}
	sheet := Hydrate(NormalizeBuilderDecisions(state, records, profile), records, profile).Sheet
	if !contains(spellSlotKeys(state, sheet, records, "ward", 1), "feat-slot-special-slot") || contains(spellSlotKeys(state, sheet, records, "find-path", 1), "feat-slot-special-slot") {
		t.Fatal("Restricted slot did not follow feat spell list")
	}
	if _, err = applyPlayFixture(state, Object{"operation": "cast-spell", "classId": "warlock", "ref": "ward", "slot": "feat-slot-special-slot"}, records, profile); err != nil {
		t.Fatal(err)
	}
}
