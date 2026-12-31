package rules

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/pjunak/addon-dnd-engine/character"
)

// Spending hit dice is covered through ApplyCharacterPlay, which records rolls.
func TestPlayRestPreservesAuthoredState(t *testing.T) {
	profile := syntheticRuleset(t)
	decisions := Object{"classes": []any{Object{"classId": "wizard", "level": 5}}, "baseStats": Object{"CON": 14}, "hp": 8, "tempHp": 4,
		"resourceUses": Object{"hit-dice-d6": 1, "slot-1": 0}, "notes": "Keep me", "resources": []any{Object{"id": "manual", "current": 0, "max": 3}}}
	before, _ := json.Marshal(decisions)
	short, err := applyPlayFixture(decisions, Object{"operation": "rest", "rest": "short"}, syntheticRecords(), profile)
	if err != nil {
		t.Fatal(err)
	}
	if integer(object(short["resourceUses"])["slot-1"], -1) != 0 || integer(short["hp"], 0) != 8 {
		t.Fatalf("short = %+v", short)
	}
	long, err := applyPlayFixture(short, Object{"operation": "rest", "rest": "long"}, syntheticRecords(), profile)
	if err != nil {
		t.Fatal(err)
	}
	if integer(long["tempHp"], -1) != 0 || integer(long["hp"], 0) != 32 || object(long["resourceUses"])["slot-1"] != nil {
		t.Fatalf("long = %+v", long)
	}
	after, _ := json.Marshal(decisions)
	manualBefore, _ := json.Marshal(decisions["resources"])
	manualAfter, _ := json.Marshal(long["resources"])
	if string(before) != string(after) || string(manualBefore) != string(manualAfter) || text(long["notes"]) != "Keep me" {
		t.Fatal("Play changes altered authored or input state")
	}
	if _, err := applyPlayFixture(Object{"maxHp": 32, "hp": 12}, Object{"operation": "rest", "rest": "long"}, syntheticRecords(), profile); err == nil {
		t.Fatal("Replaced a hand-filled HP maximum without a valid class")
	}
}

func TestPlayRestSharesHalfLevelRecoveryAndRecognizesEitherRest(t *testing.T) {
	decisions := Object{"resourceUses": Object{"d6": 0, "d10": 0, "pool": 0}}
	sheet := decodeAs[*character.Calculation](Object{"totalLevel": 5, "resources": []any{
		Object{"key": "d6", "kind": "hitdice", "max": 3, "recharge": []any{Object{"on": "long", "amount": "halfLevel"}}},
		Object{"key": "d10", "kind": "hitdice", "max": 2, "recharge": []any{Object{"on": "long", "amount": "halfLevel"}}},
		Object{"key": "pool", "max": 2, "recharge": []any{Object{"on": "shortOrLong", "amount": "full"}}},
	}})
	applyRest(decisions, sheet, character.RestLong)
	uses := object(decisions["resourceUses"])
	if integer(uses["d6"], 3)+integer(uses["d10"], 2) != 2 || uses["pool"] != nil {
		t.Fatalf("uses = %+v", uses)
	}
}

func TestPlaySpellSelectionCastingAndRemoval(t *testing.T) {
	profile := syntheticRuleset(t)
	records := syntheticRecords()
	for _, spell := range []Object{
		{"kind": "spell", "id": "spark", "name": "Spark", "level": 0, "classes": []any{"wizard"}},
		{"kind": "spell", "id": "ward", "name": "Ward", "level": 1, "classes": []any{"wizard"}},
		{"kind": "spell", "id": "other", "level": 1, "classes": []any{"cleric"}},
	} {
		additional := newMemoryRecords([]Object{spell})
		if records.byKind["spell"] == nil {
			records.byKind["spell"] = map[string]json.RawMessage{}
		}
		records.byKind["spell"][text(spell["id"])] = additional.byKind["spell"][text(spell["id"])]
	}
	decisions := Object{"classes": []any{Object{"classId": "wizard", "level": 5}}}
	selectSpell := func(selection, ref string, selected bool) error {
		next, err := applyPlayFixture(decisions, Object{"operation": "select-spell", "classId": "wizard", "ref": ref, "selection": selection, "selected": selected}, records, profile)
		if err == nil {
			decisions = next
		}
		return err
	}
	if err := selectSpell("preparedSpells", "ward", true); err == nil {
		t.Fatal("Prepared an unlearned spell")
	}
	if err := selectSpell("spellbook", "other", true); err == nil {
		t.Fatal("Learned another class's spell")
	}
	for _, selection := range []string{"spellbook", "preparedSpells"} {
		if err := selectSpell(selection, "ward", true); err != nil {
			t.Fatal(err)
		}
	}
	next, err := applyPlayFixture(decisions, Object{"operation": "cast-spell", "classId": "wizard", "ref": "ward", "slot": "slot-2"}, records, profile)
	if err != nil {
		t.Fatal(err)
	}
	if integer(object(next["resourceUses"])["slot-2"], -1) != 2 {
		t.Fatalf("slots = %+v", next["resourceUses"])
	}
	object(next["resourceUses"])["slot-2"] = 0
	if _, err := applyPlayFixture(next, Object{"operation": "cast-spell", "classId": "wizard", "ref": "ward", "slot": "slot-2"}, records, profile); err == nil {
		t.Fatal("Cast with exhausted slots")
	}
	if err := selectSpell("cantrips", "spark", true); err != nil {
		t.Fatal(err)
	}
	if _, err := applyPlayFixture(decisions, Object{"operation": "cast-spell", "classId": "wizard", "ref": "spark", "slot": ""}, records, profile); err != nil {
		t.Fatal(err)
	}
	delete(records.byKind["spell"], "ward")
	if err := selectSpell("spellbook", "ward", false); err != nil {
		t.Fatal(err)
	}
	if len(stringsOf(object(decisions["preparedSpells"])["wizard"])) != 0 {
		t.Fatal("Forgotten spell remained prepared")
	}
}

func TestPlayChangeRejectsMalformedRequests(t *testing.T) {
	for _, change := range []Object{
		{"operation": "rest", "rest": "week"}, {"operation": "rest", "rest": "short", "key": "unexpected"},
		{"operation": "toggle-feature", "key": "ward", "enabled": "true"}, {"operation": "cast-spell", "classId": "wizard", "ref": "ward"},
	} {
		body, _ := json.Marshal(change)
		if _, err := character.DecodePlayCommand(body); err == nil {
			t.Fatalf("Accepted %+v", change)
		}
	}
}

func TestBuilderPublishesSelectedFeatAbilityBudget(t *testing.T) {
	plan := view(BuilderPlan(Object{"classes": []any{Object{"classId": "fighter", "level": 19}}, "featureChoices": Object{"asi:fighter:19": "feat", "asi:fighter:19:feat": "boon-of-fortitude"}}, syntheticRecords(), syntheticRuleset(t)))
	for _, choice := range objects(plan["classChoices"]) {
		if text(choice["id"]) != "asi:fighter:19" {
			continue
		}
		ability := object(object(choice["feat"])["ability"])
		if integer(ability["budget"], 0) != 1 || !contains(stringsOf(ability["eligible"]), "CON") {
			t.Fatalf("ability = %+v", ability)
		}
		return
	}
	t.Fatal("Missing feat advancement")
}

func TestPlayFeatureChangesRefreshModifiersAndPactRest(t *testing.T) {
	profile := syntheticRuleset(t)
	records := syntheticRecords()
	decisions := Object{"classes": []any{Object{"classId": "warlock", "level": 5}}, "feats": []any{Object{"featId": "guardian"}}, "resourceUses": Object{"pact-slot": 0}, "hp": 2}
	before := hydrateView(NormalizeBuilderDecisions(decisions, records, profile), records, &profile).Sheet
	activation := objects(before["activations"])[0]
	next, err := applyPlayFixture(decisions, Object{"operation": "toggle-feature", "key": activation["key"], "enabled": true}, records, profile)
	if err != nil {
		t.Fatal(err)
	}
	after := hydrateView(next, records, &profile).Sheet
	if integer(object(after["derived"])["armorClass"], 0) != integer(object(before["derived"])["armorClass"], 0)+1 {
		t.Fatal("Activation did not affect armor class")
	}
	next, err = applyPlayFixture(next, Object{"operation": "rest", "rest": "short"}, records, profile)
	if err != nil {
		t.Fatal(err)
	}
	if object(next["resourceUses"])["pact-slot"] != nil || !truth(object(next["activeFeatures"])[text(activation["key"])]) {
		t.Fatalf("Short rest = %+v", next)
	}
	next, err = applyPlayFixture(next, Object{"operation": "rest", "rest": "long"}, records, profile)
	if err != nil || len(object(next["activeFeatures"])) != 0 {
		t.Fatalf("Long rest = %+v, %v", next, err)
	}
}

// Compose low-level play regressions independently of the typed character
// boundary; public command validation is covered by character tests.
func applyPlayFixture(decisions, change Object, records Records, profile Ruleset) (Object, error) {
	body, _ := json.Marshal(change)
	command, err := character.DecodePlayCommand(body)
	if err != nil {
		return nil, err
	}
	next := NormalizeBuilderDecisions(decisions, records, profile)
	sheet := Hydrate(next, records, profile).Sheet
	if sheet.Derived.MaxHP <= 0 && integer(decisions["maxHp"], 0) > 0 {
		return nil, fmt.Errorf("Choose a valid class in Builder before calculating play changes. Saved values have been kept.")
	}
	//exhaustive:ignore
	switch command.Operation {
	case character.PlayRest:
		applyRest(next, sheet, command.Rest)
	case character.PlayToggleFeature:
		err = toggleFeature(next, sheet, command)
	case character.PlaySelectSpell:
		err = selectPlaySpell(next, sheet, command.ClassID, command.Ref, command.Selection, command.Selected, records)
	case character.PlayCastSpell:
		err = castPlaySpell(next, sheet, command, records)
	case character.PlaySelectGrantSpell:
		err = selectGrantSpell(next, sheet, command, records)
	case character.PlaySelectCastingAbility:
		err = selectCastingAbility(next, sheet, command)
	case character.PlayCastGrantedSpell:
		err = castGrantedSpell(next, sheet, command, records)
	case character.PlayCopySpell:
		err = copyPlaySpell(next, sheet, command, records, profile)
	case character.PlaySwapSpell:
		err = swapPlaySpell(next, sheet, command, records)
	case character.PlayCastRitual:
		if !canCastRitual(next, playCaster(sheet, command.ClassID), recordByID(records, "spell", command.Ref)) {
			err = fmt.Errorf("This class cannot cast this spell as a ritual.")
		}
	default:
		err = fmt.Errorf("unsupported fixture operation %s", command.Operation)
	}
	if err != nil {
		return nil, err
	}
	// Resolved feats are computation output, never authored feats.
	if authored, exists := decisions["feats"]; exists {
		next["feats"] = copyJSONValue(authored)
	} else {
		delete(next, "feats")
	}
	return next, nil
}

// Hit points and prepared spells are also set while a character is being
// built, so they need a legal character, not a finished one.
func TestHitPointsAndPreparedSpellsNeedNoFinishedCharacter(t *testing.T) {
	input, records, profile := spellGrantFixture(t)
	input.Build.Spells.GrantChoices = nil
	input.Play.PreparedSpells = nil
	if result := EvaluateCharacter(input, records, profile); result.Ready || !result.Guidance.CanSave {
		t.Fatalf("the fixture must be unfinished and legal: %+v", result.Issues)
	}
	play := func(change Object) error {
		t.Helper()
		result, err := applyPlay(input, change, records, profile)
		if err == nil {
			input = result.Inputs
		}
		return err
	}
	prepare := func(ref string, selected bool) Object {
		return Object{"operation": "select-spell", "classId": "singer", "ref": ref, "selection": "preparedSpells", "selected": selected}
	}
	for _, change := range []Object{{"operation": "set-hp", "amount": 12}, {"operation": "set-temporary-hp", "amount": 3}, prepare("ward", true)} {
		if err := play(change); err != nil {
			t.Fatalf("%v: %v", change, err)
		}
	}
	if input.Play.HP != 12 || input.Play.TemporaryHP != 3 || !slices.Equal(input.Play.PreparedSpells["singer"], []string{"ward"}) {
		t.Fatalf("play = %+v", input.Play)
	}
	for _, change := range []Object{{"operation": "set-hp", "amount": 99}, prepare("leap", true), prepare("blessing", true), {"operation": "damage", "amount": 1}} {
		if err := play(change); err == nil {
			t.Fatalf("%v was accepted", change)
		}
	}
	if err := play(prepare("ward", false)); err != nil || len(input.Play.PreparedSpells["singer"]) != 0 {
		t.Fatalf("unprepare: %v %v", err, input.Play.PreparedSpells)
	}
	// Without a class there is no maximum to set hit points against.
	input = character.Blank()
	if err := play(Object{"operation": "set-hp", "amount": 1}); err == nil {
		t.Fatal("set hit points without a class")
	}
	if err := play(Object{"operation": "set-temporary-hp", "amount": 1}); err != nil {
		t.Fatal(err)
	}
	// An illegal build is repaired first.
	input.Build.Method, input.Build.BaseScores = "point-buy", map[string]int{"STR": 99}
	if err := play(Object{"operation": "set-temporary-hp", "amount": 2}); err == nil {
		t.Fatal("changed play on an illegal build")
	}
}
