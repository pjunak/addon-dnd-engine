package rules

import (
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/pjunak/addon-dnd-engine/character"
)

var builderModeSuffix = regexp.MustCompile(`:(ability|feat|featability)$`)

func BuilderPlan(decisions *Decisions, records Records, ruleset Ruleset) character.Plan {
	modelBase, modelClasses := builderModel(decisions)
	classChoices := collectClassChoices(modelClasses, decisions.FeatureChoices, records, ruleset)
	plan := character.Plan{
		SchemaVersion: 1,
		Edition:       ruleset.Edition,
		BaseStats:     modelBase,
		Classes:       modelClasses,
		PointBuy: character.PointBuy{
			Budget: ruleset.Constants.PointBuy.Budget,
			Min:    ruleset.Constants.PointBuy.Min,
			Max:    ruleset.Constants.PointBuy.Max,
			Cost:   copyCounts(ruleset.Constants.PointBuy.Cost),
		},
		AbilityScoreRange:      character.Range{Min: 1, Max: ruleset.Constants.AbilityCapHard},
		ClassChoices:           classChoices,
		CreationChoices:        append(collectCreationChoices(decisions, records, classChoices), ruleset.Builder.Languages.choice()...),
		CreationAbilityChoices: collectCreationAbilityChoices(decisions, records, ruleset),
	}
	for index := range plan.ClassChoices {
		choice := &plan.ClassChoices[index]
		if choice.Kind != character.ChoiceASIMode {
			continue
		}
		feat := choice.Feat
		selected := recordView(records, "feat", decisions.FeatureChoices[feat.ID])
		if object(object(selected["grants"])["abilityScoreIncrease"]) != nil {
			feat.Ability = findAbilityChoice(plan, feat.Ability.ID, decisions, records)
		}
	}
	return plan
}

// NormalizeBuilderDecisions copies the decisions and adds what their choices
// grant.
func NormalizeBuilderDecisions(decisions *Decisions, records Records, ruleset Ruleset) *Decisions {
	copy := decisions.clone()
	plan := BuilderPlan(copy, records, ruleset)
	copy.Classes, copy.BaseStats = slices.Clone(plan.Classes), copyCounts(plan.BaseStats)
	resolved := resolveBuilderChoices(copy, plan, records)
	if languages := ruleset.Builder.Languages; languages != nil {
		resolved.LanguageProficiencies = unique(append(slices.Clone(languages.Known), resolved.LanguageProficiencies...))
	}
	copy.choiceResults = resolved
	copy.FeatAcquisitions = []character.Source{}
	for _, acquired := range selectedFeatAcquisitions(copy, records, plan.ClassChoices) {
		record := recordView(records, "feat", acquired.featID)
		source := character.Source{Type: character.SourceFeat, ID: acquired.featID}
		if featChoiceOwner(acquired, record) != "feat:"+acquired.featID {
			source.Name = firstText(record["name"], acquired.featID)
			source.Acquisition = &character.Acquisition{ID: acquired.id, Name: acquired.name, ClassID: acquired.classID, Level: acquired.level}
		}
		copy.FeatAcquisitions = append(copy.FeatAcquisitions, source)
	}
	applyFeatureAbilityBonuses(copy, records)
	for _, choice := range plan.CreationChoices {
		if choice.Default != "" && copy.FeatureChoices[choice.ID] == "" {
			put(&copy.FeatureChoices, choice.ID, choice.Default)
		}
	}
	return copy
}

// Fixed class-feature increases, such as Primal Champion, become ordinary
// ability grants with their printed cap once the class reaches the feature.
func applyFeatureAbilityBonuses(copy *Decisions, records Records) {
	for _, current := range copy.Classes {
		for _, feature := range acquiredFeatures(current.ClassID, current.Level, current.Subclass, records) {
			bonus := object(object(feature["grants"])["abilityScoreBonus"])
			if bonus == nil {
				continue
			}
			id := text(feature["id"])
			copy.upsertGrant(abilityGrant{ID: "feature:" + id, Source: character.Source{Type: character.SourceFeature, ID: id, Level: integer(feature["level"], 1)},
				Assign: wholeNumbers(object(bonus["assign"])), Cap: integer(bonus["cap"], 0)})
		}
	}
}

// builderChoice is one saved pick: a value for a slot of a choice, or points
// for one ability.
type builderChoice struct {
	ID      string
	Slot    int
	Value   string
	Ability string
	Amount  int
}

// applyBuilderChoice records a pick in the decisions. A changed advancement
// or feat also drops the picks that belonged to the previous one.
func applyBuilderChoice(decisions *Decisions, change builderChoice, records Records, plan character.Plan) {
	if change.ID == "" {
		return
	}
	if change.Ability != "" {
		if descriptor := findAbilityChoice(plan, change.ID, decisions, records); descriptor != nil {
			applyAbilityGrant(decisions, descriptor, change)
			return
		}
	}
	baseID := builderModeSuffix.ReplaceAllString(change.ID, "")
	var descriptor *character.PlanChoice
	for _, choices := range [][]character.PlanChoice{plan.ClassChoices, plan.CreationChoices} {
		for index := range choices {
			if descriptor == nil && (choices[index].ID == baseID || choices[index].ID == change.ID) {
				descriptor = &choices[index]
			}
		}
	}
	if descriptor == nil {
		return
	}
	key := choiceIDForSlot(change.ID, change.Slot, max(1, descriptor.Count))
	if change.Value == "" {
		delete(decisions.FeatureChoices, key)
	} else {
		put(&decisions.FeatureChoices, key, change.Value)
	}
	if descriptor.Kind != character.ChoiceASIMode {
		return
	}
	ability, feat := descriptor.Ability, descriptor.Feat
	if change.ID == descriptor.ID {
		if change.Value != "asi" {
			decisions.removeGrant(ability.ID)
		}
		if change.Value != "feat" {
			delete(decisions.FeatureChoices, feat.ID)
			decisions.removeGrant(feat.Ability.ID)
		}
		return
	}
	if change.ID == feat.ID {
		decisions.removeGrant(feat.Ability.ID)
		selectedFeat := recordView(records, "feat", change.Value)
		increase := object(object(selectedFeat["grants"])["abilityScoreIncrease"])
		if eligible := FeatASIFrom(increase); increase != nil && len(eligible) == 1 {
			decisions.upsertGrant(abilityGrant{ID: feat.Ability.ID, Source: character.Source{Type: character.SourceFeat},
				Assign: map[string]int{eligible[0]: max(1, integer(increase["amount"], 1))},
				Cap:    builderAbilityCap(selectedFeat, *descriptor)})
		}
	}
}

func builderModel(source *Decisions) (map[string]int, []character.PlanClass) {
	if len(source.Classes) == 0 {
		return copyCounts(source.BaseStats), []character.PlanClass{{Level: 1}}
	}
	return copyCounts(source.BaseStats), slices.Clone(source.Classes)
}

func collectClassChoices(classes []character.PlanClass, selections map[string]string, records Records, ruleset Ruleset) []character.PlanChoice {
	result := make([]character.PlanChoice, 0)
	masteryEnabled := ruleset.Capabilities.WeaponMastery != nil && *ruleset.Capabilities.WeaponMastery
	advancement := ruleset.Builder.AbilityScoreAdvancement
	for classIndex, selected := range classes {
		classID := selected.ClassID
		record := recordView(records, "class", classID)
		if record == nil {
			continue
		}
		classLevel := max(1, selected.Level)
		proficiencies := classProficiencies(record, classIndex == 0)
		classSource := &character.Source{Type: character.SourceClass, ID: classID, Level: 1}
		skills := object(proficiencies["skills"])
		if integer(skills["choose"], 0) > 0 {
			result = append(result, character.PlanChoice{
				ID: "skills:" + classID, Kind: character.ChoiceSkills, Count: max(1, integer(skills["choose"], 1)),
				From: nonNilStrings(skills["from"]), ClassID: classID, Source: classSource,
			})
		}
		if tools := object(proficiencies["toolChoice"]); integer(tools["count"], 0) > 0 {
			result = append(result, character.PlanChoice{
				ID: "tools:" + classID, Kind: character.ChoiceTools, Count: integer(tools["count"], 1),
				From: nonNilStrings(tools["from"]), ClassID: classID, Source: classSource,
			})
		}
		subclassID := selected.Subclass
		subclass := recordView(records, "subclass", subclassID)
		overrides := classChoiceOverrides(classID, classLevel, subclassID, subclass, records)
		context := choiceContext{
			owner: classID, classID: classID, classLevel: classLevel,
			sourceType: character.SourceClass, records: records, masteryEnabled: masteryEnabled, selections: selections, overrides: overrides,
		}
		appendRecordChoices(&result, record["grants"], context)
		context = choiceContext{
			owner: subclassID, classID: classID, classLevel: classLevel, sourceType: character.SourceSubclass,
			fallbackLevel: integer(subclass["subclassLevel"], classSubclassLevel(record)), records: records, masteryEnabled: masteryEnabled, selections: selections, overrides: overrides,
		}
		appendRecordChoices(&result, subclass["grants"], context)
		for _, feature := range acquiredFeatures(classID, classLevel, subclassID, records) {
			appendRecordChoices(&result, feature["grants"], choiceContext{
				owner: text(feature["id"]), classID: classID, classLevel: classLevel, sourceType: character.SourceFeature,
				fallbackLevel: integer(feature["level"], 1), records: records, masteryEnabled: masteryEnabled, selections: selections, overrides: overrides,
			})
		}
		// A chosen option offers its own choices once per slot that chose it.
		for _, option := range chosenOptions(classID, classLevel, subclassID, selections, records) {
			appendRecordChoices(&result, option.feature["grants"], choiceContext{
				owner: text(option.feature["id"]), classID: classID, classLevel: classLevel, sourceType: character.SourceFeature,
				fallbackLevel: min(classLevel, max(1, integer(option.feature["level"], 1))), records: records,
				masteryEnabled: masteryEnabled, selections: selections, multiplier: option.count,
			})
		}
		levels := make(map[int]struct{})
		for _, level := range advancement.BaseLevels {
			levels[level] = struct{}{}
		}
		for _, rawLevel := range values(record["abilityScoreImprovementLevels"]) {
			levels[integer(rawLevel, 0)] = struct{}{}
		}
		ordered := make([]int, 0, len(levels))
		for level := range levels {
			if level > 0 && level <= classLevel {
				ordered = append(ordered, level)
			}
		}
		sort.Ints(ordered)
		for _, level := range ordered {
			id := "asi:" + classID + ":" + jsonNumber(level)
			categories := append([]string(nil), advancement.FeatCategories...)
			categories = append(categories, advancement.CategoriesByLevel[jsonNumber(level)]...)
			result = append(result, character.PlanChoice{
				ID: id, Kind: character.ChoiceASIMode, ClassID: classID, Level: level,
				Source: &character.Source{Type: character.SourceClass, ID: classID, Level: level},
				Ability: &character.PlanChoice{
					ID: id + ":ability", Kind: character.ChoiceAbilityBudget, Eligible: append([]string{}, Abilities[:]...),
					Budget: advancement.Budget, PerAbilityMax: advancement.PerAbilityMax,
				},
				Feat: &character.FeatChoice{
					ID: id + ":feat", Categories: unique(categories),
					Ability:             &character.PlanChoice{ID: id + ":featability", Kind: character.ChoiceAbilityBudget},
					CategoryAbilityCaps: copyCounts(advancement.CategoryAbilityCaps),
				},
			})
		}
	}
	seen := make(map[string]struct{})
	filtered := make([]character.PlanChoice, 0, len(result))
	for _, choice := range result {
		if choice.ID == "" {
			continue
		}
		if _, duplicate := seen[choice.ID]; duplicate {
			continue
		}
		seen[choice.ID] = struct{}{}
		filtered = append(filtered, choice)
	}
	return filtered
}

type choiceContext struct {
	owner, classID            string
	sourceType                character.SourceType
	classLevel, fallbackLevel int
	records                   Records
	masteryEnabled            bool
	selections                map[string]string
	// multiplier scales the slot counts of a repeatable option's own choices.
	multiplier int
	// overrides replace option limits of the class's choices by choice ID.
	overrides map[string]Object
}

// overridableChoiceFields are the option limits a later feature may replace,
// such as Circle Forms raising Wild Shape's challenge rating.
var overridableChoiceFields = []string{"from", "fromByLevel", "filter", "filterByLevel", "count", "countByLevel"}

// classChoiceOverrides collects grants.choiceOverrides ([{choiceId, ...fields}])
// from the class's subclass and its acquired features; a later declaration
// replaces an earlier one's fields.
func classChoiceOverrides(classID string, classLevel int, subclassID string, subclass Object, records Records) map[string]Object {
	overrides := map[string]Object{}
	add := func(grants Object) {
		for _, override := range objects(grants["choiceOverrides"]) {
			id := text(override["choiceId"])
			if id == "" {
				continue
			}
			if overrides[id] == nil {
				overrides[id] = Object{}
			}
			for _, field := range overridableChoiceFields {
				if value, exists := override[field]; exists {
					overrides[id][field] = value
				}
			}
		}
	}
	if subclass != nil && classLevel >= integer(subclass["subclassLevel"], 1) {
		add(object(subclass["grants"]))
	}
	for _, feature := range acquiredFeatures(classID, classLevel, subclassID, records) {
		add(object(feature["grants"]))
	}
	return overrides
}

func appendRecordChoices(result *[]character.PlanChoice, rawGrants any, context choiceContext) {
	grants := selectedChoiceGrants(object(rawGrants), character.Source{Type: context.sourceType, ID: context.owner}, context.selections)
	for _, choice := range objects(grants["choices"]) {
		if text(choice["id"]) == "" {
			continue
		}
		if override := context.overrides[text(choice["id"])]; override != nil {
			choice = cloneObject(choice)
			for field, value := range override {
				choice[field] = value
			}
		}
		sourceLevel := sourceLevelOf(choice, max(1, context.fallbackLevel))
		if sourceLevel > context.classLevel {
			continue
		}
		from := stringsOf(choice["from"])
		repeatable := []string{}
		if from == nil && text(choice["fromCategory"]) != "" {
			from = []string{}
			for _, option := range recordCatalog(context.records, "feature") {
				if text(option["category"]) == text(choice["fromCategory"]) {
					from = append(from, text(option["id"]))
					if truth(option["repeatable"]) {
						repeatable = append(repeatable, text(option["id"]))
					}
				}
			}
		}
		if text(choice["optionKind"]) != "" {
			from = recordChoiceOptions(choice, context.classLevel, context.records)
		}
		kind := choiceKind(choice, from)
		if kind == character.ChoiceWeaponMastery && !context.masteryEnabled {
			continue
		}
		descriptor := character.PlanChoice{
			ID: text(choice["id"]), Kind: kind, Count: choiceCountAt(choice, context.classLevel) * max(1, context.multiplier),
			ClassID: context.classID,
			Source:  &character.Source{Type: context.sourceType, ID: context.owner, Level: sourceLevel},
		}
		copyChoiceFields(&descriptor, choice)
		descriptor.From = from
		if category := text(choice["fromCategory"]); category != "" {
			descriptor.FromCategory = category
			if len(repeatable) > 0 {
				descriptor.RepeatableOptions = repeatable
			}
		}
		*result = append(*result, descriptor)
	}
}

func copyChoiceFields(descriptor *character.PlanChoice, choice Object) {
	descriptor.From = stringsOf(choice["from"])
	descriptor.Category = text(choice["category"])
	descriptor.Prompt = text(choice["prompt"])
	descriptor.Default = text(choice["default"])
	descriptor.ChangeOn = text(choice["changeOn"])
	descriptor.LevelReplacements = integer(choice["levelReplacements"], 0)
	descriptor.OptionKind = text(choice["optionKind"])
}

func collectOriginChoices(source *Decisions, records Records) []character.PlanChoice {
	result := make([]character.PlanChoice, 0)
	for _, origin := range selectedOrigins(source, records) {
		record, typeID := origin.record, origin.kind
		if typeID == character.SourceSpecies {
			if choice := speciesSizeChoice(record); choice != nil {
				result = append(result, *choice)
			}
		}
		recordSource := origin.source()
		if choice := object(record["toolProficiencyChoice"]); choice != nil {
			result = append(result, character.PlanChoice{
				ID: string(typeID) + ":" + text(record["id"]) + ":tool", Kind: character.ChoiceTools,
				Count: max(1, integer(choice["count"], 1)), From: nonNilStrings(choice["from"]),
				Prompt: text(choice["prompt"]), Source: &recordSource,
			})
		}
		owner := string(typeID) + ":" + text(record["id"])
		for _, choice := range objects(object(record["grants"])["choices"]) {
			if text(choice["id"]) == "" {
				continue
			}
			descriptor := character.PlanChoice{
				ID: owner + ":" + text(choice["id"]), Kind: choiceKind(choice, stringsOf(choice["from"])),
				Count: max(1, integer(choice["count"], 1)), Source: &recordSource,
			}
			copyChoiceFields(&descriptor, choice)
			result = append(result, descriptor)
		}
	}
	return result
}

func collectCreationChoices(source *Decisions, records Records, classChoices []character.PlanChoice) []character.PlanChoice {
	result := collectOriginChoices(source, records)
	seen := map[string]bool{}
	for _, acquired := range selectedFeatAcquisitions(source, records, classChoices) {
		for _, choice := range featChoices(acquired, recordView(records, "feat", acquired.featID)) {
			if !seen[choice.ID] {
				seen[choice.ID] = true
				result = append(result, choice)
			}
		}
	}
	return result
}

func collectCreationAbilityChoices(source *Decisions, records Records, ruleset Ruleset) []character.PlanChoice {
	result := make([]character.PlanChoice, 0)
	for _, origin := range selectedOrigins(source, records) {
		config := originGrantPolicy(ruleset.Builder.BackgroundAbilityGrant)
		choiceID := "bgasi"
		if origin.kind == character.SourceSpecies {
			config = originGrantPolicy(ruleset.Builder.SpeciesAbilityGrant)
			choiceID = "speciesasi"
		}
		eligible := stringsOf(origin.record["abilityScores"])
		if config == nil || len(eligible) == 0 {
			continue
		}
		recordSource := origin.source()
		result = append(result, character.PlanChoice{
			ID: choiceID, Kind: character.ChoiceAbilityBudget, Eligible: eligible,
			Budget: config.Budget, PerAbilityMax: config.PerAbilityMax, Source: &recordSource,
		})
	}
	return result
}

// characterOrigin is a selected background or species and its shared record.
type characterOrigin struct {
	kind   character.SourceType
	record Object
}

// source describes the origin as the grant source of its choices.
func (origin characterOrigin) source() character.Source {
	return character.Source{Type: origin.kind, ID: text(origin.record["id"]), Level: 1}
}

func selectedOrigins(source *Decisions, records Records) []characterOrigin {
	result := make([]characterOrigin, 0, 2)
	if record := recordByID(records, "background", source.Background); record != nil {
		result = append(result, characterOrigin{character.SourceBackground, record})
	}
	if record := recordByID(records, "species", source.Species); record != nil {
		result = append(result, characterOrigin{character.SourceSpecies, record})
	}
	return result
}

func resolveBuilderChoices(source *Decisions, plan character.Plan, records Records) choiceResults {
	resolved := choiceResults{}
	featIDs := make([]string, 0)
	for _, origin := range selectedOrigins(source, records) {
		featIDs = append(featIDs, text(origin.record["originFeat"]))
	}
	featIDs = append(featIDs, source.Feats...)
	for _, feat := range source.ExtraFeats {
		featIDs = append(featIDs, feat.FeatID)
	}
	for _, choice := range append(append([]character.PlanChoice{}, plan.ClassChoices...), plan.CreationChoices...) {
		selected := choiceValues(source, choice)
		switch choice.Kind {
		case character.ChoiceProficiencies:
			for _, value := range selected {
				if skill, ok := strings.CutPrefix(value, "skill:"); ok {
					resolved.SkillProficiencies = append(resolved.SkillProficiencies, skill)
				} else if tool, ok := strings.CutPrefix(value, "tool:"); ok {
					resolved.ToolProficiencies = append(resolved.ToolProficiencies, tool)
				}
			}
		case character.ChoiceExpertise:
			for _, value := range selected {
				put(&resolved.SkillExpertise, value, true)
			}
		case character.ChoiceSkillExpertise:
			for _, value := range selected {
				resolved.SkillProficiencies = append(resolved.SkillProficiencies, value)
				put(&resolved.SkillExpertise, value, true)
			}
		case character.ChoiceFeat:
			featIDs = append(featIDs, selected...)
		case character.ChoiceASIMode:
			if source.FeatureChoices[choice.ID] == "feat" {
				featIDs = append(featIDs, source.FeatureChoices[choice.Feat.ID])
			}
		case character.ChoiceSkills, character.ChoiceTools, character.ChoiceSkillUpgrade, character.ChoiceLanguages,
			character.ChoiceSavingThrows, character.ChoiceWeapons, character.ChoiceArmor, character.ChoiceResistances,
			character.ChoiceImmunities, character.ChoiceWeaponMastery:
			list := choiceKindSpecs[choice.Kind].resolved(&resolved)
			*list = append(*list, selected...)
		case character.ChoiceEnumerated, character.ChoiceAbilityBudget, character.ChoiceSize:
		}
	}
	for _, spec := range choiceKindSpecs {
		if spec.resolved != nil {
			list := spec.resolved(&resolved)
			*list = unique(*list)
		}
	}
	resolved.Feats = unique(featIDs)
	return resolved
}

func choiceValues(source *Decisions, choice character.PlanChoice) []string {
	count := max(1, choice.Count)
	result := make([]string, 0, count)
	for index := 0; index < count; index++ {
		key := choice.ID
		if count > 1 {
			key += "#" + jsonNumber(index)
		}
		value := source.FeatureChoices[key]
		if index == 0 && value == "" {
			value = choice.Default
		}
		// A repeatable option may fill several slots of the same choice.
		if value != "" && (!contains(result, value) || contains(choice.RepeatableOptions, value)) {
			result = append(result, value)
		}
	}
	return result
}

// choiceKind reads a record choice's type; without one, a choice with a
// category and no option list is a feat choice.
func choiceKind(choice Object, from []string) character.ChoiceKind {
	if kind, known := choiceTypeKinds[text(choice["type"])]; known {
		return kind
	}
	if from == nil && text(choice["category"]) != "" {
		return character.ChoiceFeat
	}
	return character.ChoiceEnumerated
}

func sourceLevelOf(choice Object, fallback int) int {
	parts := strings.Split(text(choice["source"]), ":")
	if len(parts) > 1 {
		if parsed := wholeNumber(parts[1], fallback); parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func findAbilityChoice(plan character.Plan, id string, source *Decisions, records Records) *character.PlanChoice {
	for index := range plan.CreationAbilityChoices {
		if plan.CreationAbilityChoices[index].ID == id {
			choice := plan.CreationAbilityChoices[index]
			return &choice
		}
	}
	for _, choice := range plan.ClassChoices {
		if choice.Kind != character.ChoiceASIMode {
			continue
		}
		if choice.Ability.ID == id {
			result := *choice.Ability
			result.Source = &character.Source{Type: character.SourceASI}
			return &result
		}
		if choice.Feat.Ability != nil && choice.Feat.Ability.ID == id {
			featID := source.FeatureChoices[choice.Feat.ID]
			selected := recordView(records, "feat", featID)
			increase := object(object(selected["grants"])["abilityScoreIncrease"])
			if increase == nil || len(FeatASIFrom(increase)) == 0 {
				return nil
			}
			budget := max(1, integer(increase["amount"], 1))
			return &character.PlanChoice{
				ID: id, Kind: character.ChoiceAbilityBudget, Eligible: FeatASIFrom(increase),
				Budget: budget, PerAbilityMax: budget, Cap: builderAbilityCap(selected, choice),
				Source: &character.Source{Type: character.SourceFeat},
			}
		}
	}
	return nil
}

func applyAbilityGrant(decisions *Decisions, descriptor *character.PlanChoice, change builderChoice) {
	if descriptor.Eligible != nil && !contains(descriptor.Eligible, change.Ability) {
		return
	}
	assign := map[string]int{}
	for _, grant := range decisions.AbilityGrants {
		if grant.ID == descriptor.ID {
			assign = copyCounts(grant.Assign)
			break
		}
	}
	budget := max(1, descriptor.Budget)
	perAbilityMax := budget
	if descriptor.PerAbilityMax != 0 {
		perAbilityMax = max(1, descriptor.PerAbilityMax)
	}
	others := 0
	for _, current := range Abilities {
		if current != change.Ability {
			others += max(0, assign[current])
		}
	}
	if amount := max(0, min(perAbilityMax, min(budget-others, change.Amount))); amount > 0 {
		assign[change.Ability] = amount
	} else {
		delete(assign, change.Ability)
	}
	source := character.Source{Type: "ability"}
	if descriptor.Source != nil {
		source = *descriptor.Source
	}
	decisions.upsertGrant(abilityGrant{ID: descriptor.ID, Source: source, Assign: assign, Cap: descriptor.Cap})
}

func builderAbilityCap(feat Object, descriptor character.PlanChoice) int {
	explicit := object(object(feat["grants"])["abilityScoreIncrease"])["cap"]
	if explicit != nil {
		return integer(explicit, 0)
	}
	if descriptor.Feat == nil {
		return 0
	}
	return descriptor.Feat.CategoryAbilityCaps[text(feat["category"])]
}

func choiceIDForSlot(id string, slot, count int) string {
	if max(1, count) > 1 {
		return id + "#" + jsonNumber(max(0, slot))
	}
	return id
}

func (decisions *Decisions) removeGrant(id string) {
	decisions.AbilityGrants = slices.DeleteFunc(slices.Clone(decisions.AbilityGrants), func(grant abilityGrant) bool { return grant.ID == id })
}

// upsertGrant replaces the grant of the same ID; one that raises nothing is
// only removed.
func (decisions *Decisions) upsertGrant(grant abilityGrant) {
	decisions.removeGrant(grant.ID)
	if len(grant.Assign) > 0 {
		decisions.AbilityGrants = append(decisions.AbilityGrants, grant)
	}
}

func originGrantPolicy(body json.RawMessage) *OriginAbilityGrant {
	if len(body) == 0 || string(body) == "false" {
		return nil
	}
	var policy OriginAbilityGrant
	if json.Unmarshal(body, &policy) != nil {
		return nil
	}
	return &policy
}

func cloneObjectDeep(source Object) Object {
	if source == nil {
		return Object{}
	}
	return copyJSONObject(source)
}

func copyCounts(source map[string]int) map[string]int {
	result := make(map[string]int, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

// nonNilStrings reads a list of strings, empty rather than nil when absent.
func nonNilStrings(value any) []string {
	if result := stringsOf(value); result != nil {
		return result
	}
	return []string{}
}

func jsonNumber(value int) string {
	return strconv.Itoa(value)
}
