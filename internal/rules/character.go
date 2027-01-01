package rules

import (
	"encoding/json"
	"slices"
	"sort"
	"strconv"

	"github.com/pjunak/addon-dnd-engine/character"
)

// EvaluateCharacter evaluates detached decisions. Completion, eligibility and
// numerical constraints all belong here, never in the persistence or UI layer.
func EvaluateCharacter(input character.Inputs, records Records, profile Ruleset) character.Result {
	return evaluateCharacter(input, records, profile, everything)
}

// evaluationScope is how much of a result an evaluation prepares.
type evaluationScope int

const (
	everything evaluationScope = iota
	// beforePlay leaves the Builder's class and feat options unfiltered. A
	// play command reads whether its character may play, and its sheet.
	beforePlay
	// onlyValues serves temporary effects.
	onlyValues
)

// evaluateCharacter with onlyValues stops once the statistics, conditions and
// concentration are calculated: the Builder plan, guidance, spell options,
// validation, evidence and explanations that follow change none of them.
// TemporaryEffects compares these values; a test keeps both paths equal.
func evaluateCharacter(input character.Inputs, records Records, profile Ruleset, scope evaluationScope) (result character.Result) {
	snapshot := newCharacterRecordSnapshot(records)
	if verifyRecords != nil {
		defer verifyRecords(snapshot)
	}
	records = snapshot
	input = cloneCharacter(input)
	result = character.Result{ContractVersion: character.ContractVersion, Inputs: input, Sheet: character.Sheet{Status: character.SheetNeedsChoices}, Explanations: map[string]character.Explanation{}, Evidence: []character.Evidence{}, Issues: []character.Issue{}}
	// A values-only result is compared and dropped, never published.
	original, source := input, records
	defer func() {
		if scope != onlyValues {
			finishResult(&result)
			if checkValues != nil && scope == everything {
				checkValues(original, source, profile, result)
			}
		}
	}()
	if profile.Constants.Character == nil {
		addCharacterIssue(&result, "character-policy", "rules", engineText("The rules profile does not define character creation policy."), character.SeverityBlocker, nil)
		return result
	}
	needsChoices := len(input.Build.BaseScores) != 6 || len(input.Build.Levels) == 0 || input.Build.Species == "" || input.Build.Background == ""
	tracked := newCharacterRecords(records)
	decisions := characterDecisions(input, tracked, profile, &result)
	normalized := NormalizeBuilderDecisions(decisions, tracked, profile)
	applyCharacterAbilityEffects(input, normalized, &result, profile, tracked)
	tracked.selected = map[string]character.Evidence{}
	hydrated := Hydrate(normalized, tracked, profile)
	sheet := hydrated.Sheet
	result.Sheet = character.Sheet{Status: character.SheetCalculated, Calculation: sheet}
	sheet.Derived.Size = selectedSpeciesSize(normalized, recordByID(tracked, "species", normalized.Species))
	annotateSpellbookCapacity(input, sheet)
	sheet.Feats = acquiredFeatRows(selectedFeats(normalized, tracked), normalized.FeatAcquisitions)
	for _, ability := range Abilities {
		row := sheet.Abilities[ability]
		row.Cap = normalized.ScoreCaps[ability]
		sheet.Abilities[ability] = row
	}
	baseAttunementWarning := attunementCapacityWarning(sheet.Attunement.Limit)
	applyCharacterHitDice(input, sheet, tracked, &result, profile)
	applyCharacterEffects(input, sheet, &result, tracked)
	// A lowered maximum lowers current HP with it; a raised one never heals.
	if !needsChoices && sheet.Derived.MaxHP >= 0 && input.Play.HP > sheet.Derived.MaxHP {
		input.Play.HP = sheet.Derived.MaxHP
		result.Inputs.Play.HP = input.Play.HP
	}
	if scope == onlyValues {
		if needsChoices {
			result.Sheet = character.Sheet{Status: character.SheetNeedsChoices}
		}
		characterConditions(input, records, profile, &result)
		characterConcentration(input, tracked, profile, &result)
		return result
	}
	normalized.ResourceUses = characterRemainingResources(input, sheet)
	// Catalog discovery and legality checks must not retain every unselected
	// option as character evidence. The calculation reads above are retained.
	untracked := records
	result.Plan = BuilderPlan(decisions, untracked, profile)
	choiceOptions := characterExpertiseOptions(input, result.Plan, untracked, profile)
	for id, options := range characterProficiencyOptions(input, result.Plan, untracked, profile) {
		choiceOptions[id] = options
	}
	for id, options := range characterConditionalFeatOptions(input, result.Plan, untracked, profile) {
		choiceOptions[id] = options
	}
	result.Guidance = builderGuidance(decisions, result.Plan, untracked, profile, choiceOptions)
	result.SpellOptions = SpellOptions(normalized, sheet, untracked, profile)
	for index := range result.SpellOptions.Classes {
		caster := &result.SpellOptions.Classes[index]
		remaining := characterSpellReplacements(input, untracked, caster.ClassID)
		caster.CanSwap = remaining > 0
		caster.ReplacementsRemaining = remaining
	}
	validateCharacter(input, decisions, untracked, profile, &result)
	validateCharacterSpellProgression(input, untracked, profile, &result)
	validateClassReplacementLedger(input, profile, &result)
	for _, section := range result.Guidance.Sections {
		for _, issue := range section.Issues {
			severity := issue.Severity
			if severity == "" {
				severity = character.SeverityBlocker
			}
			addCharacterIssue(&result, "choice:"+issue.ID, issue.ID, issue.Text, severity, nil)
		}
	}
	for _, warning := range hydrated.warningTexts {
		// Character validation checks final capacity after authorized item/DM effects.
		// The lower-level hydration warning only knows the unmodified class limit.
		if warning.Label == baseAttunementWarning.Label {
			continue
		}
		addCharacterIssue(&result, "rules-warning:"+warning.Label, "build", warning, character.SeverityWarning, nil)
	}
	captureCharacterSources(sheet, tracked)
	// Retain learned spell facts for offline reading without attaching every
	// spell to unrelated statistics. Explanations use the calculation reads.
	calculationEvidence := tracked.evidence()
	for _, selections := range []map[string][]string{input.Build.Spells.Cantrips, input.Build.Spells.Spellbook, input.Build.Spells.GrantChoices, input.Play.PreparedSpells} {
		for _, ids := range selections {
			for _, id := range ids {
				recordByID(tracked, "spell", id)
			}
		}
	}
	// Single tools and weapons a character is trained with are named by their
	// records; categories such as simple weapons have none.
	for kind, ids := range map[string][]string{"tool": sheet.Proficiencies.Tools, "weapon": sheet.Proficiencies.Weapons} {
		for _, id := range ids {
			recordByID(tracked, kind, id)
		}
	}
	if selections := characterSelections(decisions, result.Plan, result.Guidance, tracked); len(selections) > 0 {
		sheet.Selections = selections
	}
	result.Evidence = tracked.evidence()
	result.Explanations = characterExplanations(input, sheet, calculationEvidence, profile)
	for key, explanation := range result.Explanations {
		if explanation.Unit != "" {
			explanation.Unit = profile.Constants.Character.DistanceUnit
			result.Explanations[key] = explanation
		}
	}
	appendEffectExplanations(input, &result, records)
	scopeCharacterExplanationSources(input, normalized, sheet, calculationEvidence, result.Explanations)
	validateCharacterHands(input, records, &result)
	result.Ready = !characterHasBlocker(result)
	if needsChoices {
		result.Sheet = character.Sheet{Status: character.SheetNeedsChoices}
		result.Explanations = map[string]character.Explanation{"status": explanation(engineText("Calculated values need choices"), engineText("Choose base abilities, species, background and the first class level to calculate the character."), nil, []character.Term{}, []character.Reference{})}
	}
	characterSaveGuidance(input, records, profile, &result)
	if scope == everything {
		filterBuilderOptions(input, decisions, records, profile, &result)
	}
	inspiration := input.Play.Inspiration != nil && *input.Play.Inspiration
	result.Sheet.Inspiration = inspiration
	result.Guidance.AuthoredPlay = character.AuthoredPlay{Inspiration: true, QuickUse: true, Storage: true, BodyPlacement: true, Hands: true, Conditions: true}
	characterConditions(input, records, profile, &result)
	characterConcentration(input, tracked, profile, &result)
	if len(input.Play.Conditions) > 0 && profile.Constants.Character.ConditionRules != "" {
		_, _ = tracked.Value("rule", profile.Constants.Character.ConditionRules)
	}
	result.Evidence = tracked.evidence()
	characterHands(input, records, &result)
	characterQuickUse(input, &result)
	result.Sheet.ActiveItems = characterActiveItems(input, records)
	characterStorage(input, &result)
	characterCarrying(input, tracked, profile, hydrated.carryingSize, &result)
	characterPlacement(input, &result)
	reportRulesData(&result)
	result.Guidance.ClassReplacements = classReplacementOptions(input, records, profile, &result)
	result.Explanations["inspiration"] = explanation(engineText("Inspiration"), engineText("Authored play state. Awarding and spending Inspiration are explicit edits; calculation and rest do not change it."), inspiration, []character.Term{}, []character.Reference{})
	return result
}

// finishResult makes every required list and map the evaluation computed
// non-null, as the published schema requires. Inputs stay as the caller sent
// them; the service fills them before responding.
func finishResult(result *character.Result) {
	character.FillEmpty(&result.Sheet)
	character.FillEmpty(&result.Plan)
	character.FillEmpty(&result.Guidance)
	character.FillEmpty(&result.SpellOptions)
	character.FillEmpty(&result.Explanations)
	character.FillEmpty(&result.Evidence)
	character.FillEmpty(&result.Issues)
	if checkResult != nil {
		checkResult(*result)
	}
}

// checkResult lets tests check every evaluation result.
var checkResult func(character.Result)

// checkValues lets tests compare every full evaluation with the values-only
// path TemporaryEffects uses.
var checkValues func(character.Inputs, Records, Ruleset, character.Result)

// characterDecisions reads the saved inputs as decisions. The returned maps
// and lists belong to the caller.
func characterDecisions(input character.Inputs, records Records, profile Ruleset, result *character.Result) *Decisions {
	build, play := input.Build, input.Play
	decisions := (&Decisions{
		BaseStats: build.BaseScores, Species: build.Species, Lineage: build.Lineage, Background: build.Background,
		ManualScores: build.Method != character.MethodPointBuy,
		Cantrips:     build.Spells.Cantrips, Spellbook: build.Spells.Spellbook, GrantChoices: build.Spells.GrantChoices,
		GrantCastingAbilities: build.Spells.CastingAbilities, SpellSwaps: build.Spells.Swaps,
		HP: play.HP, TempHP: play.TemporaryHP, Currency: play.Currency, ResourceUses: play.ResourceUses,
		ActiveFeatures: play.ActiveFeatures, PreparedSpells: play.PreparedSpells,
	}).clone()
	for _, level := range build.Levels {
		index := slices.IndexFunc(decisions.Classes, func(class character.PlanClass) bool { return class.ClassID == level.ClassID })
		if index < 0 {
			index = len(decisions.Classes)
			decisions.Classes = append(decisions.Classes, character.PlanClass{ClassID: level.ClassID, Subclass: build.Subclasses[level.ClassID]})
		}
		decisions.Classes[index].Level++
	}
	for _, grant := range input.Grants {
		if !characterGrantActive(grant, input) {
			continue
		}
		if grant.Feat != nil {
			decisions.ExtraFeats = append(decisions.ExtraFeats, extraFeat{ID: grant.ID, FeatID: grant.Feat.ID, Name: grant.Name, Level: grant.EffectiveLevel})
		}
	}
	choices := append([]character.Choice(nil), build.Choices...)
	sort.SliceStable(choices, func(i, j int) bool {
		if choices[i].ID == choices[j].ID {
			return choices[i].Slot < choices[j].Slot
		}
		return choices[i].ID < choices[j].ID
	})
	// Parents may sort after their children (for example a species feat and
	// its selections). Apply each available decision once, in dependency order.
	// Feat, mode and package selections can expose dependent descriptors, so a
	// choice the plan does not offer is looked up again after such a change.
	plan, stale := BuilderPlan(decisions, records, profile), false
	for len(choices) > 0 {
		pending := []character.Choice{}
		for _, choice := range choices {
			var value any
			if json.Unmarshal(choice.Value, &value) != nil {
				addCharacterIssue(result, "invalid-choice:"+choice.ID, choice.ID, engineText("Choice value is invalid."), character.SeverityBlocker, nil)
				continue
			}
			descriptor := findCharacterChoice(plan, choice.ID, decisions, records)
			if descriptor == nil && stale {
				plan, stale = BuilderPlan(decisions, records, profile), false
				descriptor = findCharacterChoice(plan, choice.ID, decisions, records)
			}
			if descriptor == nil {
				pending = append(pending, choice)
				continue
			}
			if assignment := object(value); assignment != nil {
				for _, ability := range Abilities {
					if amount, exists := assignment[ability]; exists {
						applyBuilderChoice(decisions, builderChoice{ID: choice.ID, Ability: ability, Amount: integer(amount, 0)}, records, plan)
					}
				}
			} else {
				applyBuilderChoice(decisions, builderChoice{ID: choice.ID, Slot: choice.Slot, Value: text(value)}, records, plan)
				if kind := descriptor.Kind; kind == character.ChoiceFeat || kind == character.ChoiceASIMode || kind == character.ChoiceEnumerated {
					stale = true
				}
			}
		}
		if len(pending) == len(choices) {
			break
		}
		choices = pending
	}
	for _, item := range play.Inventory {
		if item.Quantity < 1 {
			continue
		}
		entry := inventoryEntry{ID: item.ID, Name: item.Name, Qty: item.Quantity, Location: item.Location, Attuned: item.Attuned, SpellRef: item.SpellID}
		if characterItemSuspended(input, item.ID) {
			entry.Location = "carried"
		}
		if hands := play.Hands; hands != nil && (item.ID == hands.Main || item.ID == hands.Off) {
			entry.HandGrip = character.GripOne
			if item.ID == hands.Main {
				entry.HandGrip = hands.Grip
			}
		}
		if item.Reference != nil {
			entry.Kind, entry.Ref = item.Reference.Kind, item.Reference.ID
		}
		// A magic weapon or armor is resolved once here, so every calculation
		// reads its base record and already-gated bonus from the entry.
		if form := characterItemForm(item, records); form != nil && form.base != nil {
			entry.BaseKind, entry.BaseRef = form.decl.kind, text(form.base["id"])
			if form.applies(item) {
				entry.GearBonus, entry.Magic = form.bonus, true
			}
		}
		decisions.Inventory = append(decisions.Inventory, entry)
	}
	decisions.ItemGrants = characterItemGrantSources(input, records)
	return decisions
}

// The public character model records spent uses. The existing arithmetic
// helpers consume remaining uses, so the conversion is confined to this boundary.
func characterRemainingResources(input character.Inputs, sheet *character.Calculation) map[string]int {
	remaining := map[string]int{}
	for _, resource := range sheet.Resources {
		remaining[resource.Key] = resource.Max - input.Play.ResourceUses[resource.Key]
	}
	return remaining
}

func cloneCharacter(input character.Inputs) character.Inputs {
	return deepCopy(input)
}
func addCharacterIssue(result *character.Result, id, target string, message character.Text, severity character.IssueSeverity, reference *character.Reference) {
	for _, issue := range result.Issues {
		if issue.ID == id {
			return
		}
	}
	result.Issues = append(result.Issues, newIssue(id, target, message, severity, reference))
}
func characterChoiceKey(choice character.Choice) string {
	return choice.ID + "#" + strconv.Itoa(choice.Slot)
}
