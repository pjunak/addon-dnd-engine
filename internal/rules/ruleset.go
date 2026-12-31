package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/pjunak/addon-dnd-engine/character"
)

type Ruleset struct {
	ID             string              `json:"id"`
	RulesetID      string              `json:"rulesetId"`
	RulesetVersion int                 `json:"rulesetVersion"`
	Edition        string              `json:"edition"`
	Constants      RulesetConstants    `json:"constants"`
	Capabilities   RulesetCapabilities `json:"capabilities"`
	Builder        BuilderPolicy       `json:"builder"`
}

type CharacterPolicy struct {
	ConditionRules   string `json:"conditionRules,omitempty"`
	UniqueAttunement bool   `json:"uniqueAttunement"`
	MaximumLevel     int    `json:"maximumLevel"`
	MinimumHPGain    int    `json:"minimumHpGain"`
	StandardArray    []int  `json:"standardArray"`
	RollDice         int    `json:"rollDice"`
	RollSides        int    `json:"rollSides"`
	RollKeep         int    `json:"rollKeep"`
	DistanceUnit     string `json:"distanceUnit"`
}

func (policy *CharacterPolicy) UnmarshalJSON(body []byte) error {
	type plain CharacterPolicy
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return err
	}
	for _, key := range []string{"uniqueAttunement", "maximumLevel", "minimumHpGain", "standardArray", "rollDice", "rollSides", "rollKeep", "distanceUnit"} {
		if value, ok := fields[key]; !ok || string(value) == "null" {
			return fmt.Errorf("character policy requires explicit %s", key)
		}
	}
	var decoded plain
	if err := json.Unmarshal(body, &decoded); err != nil {
		return err
	}
	*policy = CharacterPolicy(decoded)
	return nil
}

type RulesetConstants struct {
	Character            *CharacterPolicy `json:"character,omitempty"`
	AbilityCap           int              `json:"abilityCap"`
	AbilityCapHard       int              `json:"abilityCapHard"`
	AttunementLimit      int              `json:"attunementLimit"`
	ScrollCopyGPPerLevel float64          `json:"scrollCopyGpPerLevel"`
	// Core formulas, published by the edition rather than assumed here.
	ProficiencyBonusByLevel map[string]int   `json:"proficiencyBonus"`
	SpellSaveDCBase         int              `json:"spellSaveDCBase"`
	PassiveCheckBase        int              `json:"passiveCheckBase"`
	UnarmoredArmorClassBase int              `json:"unarmoredArmorClassBase"`
	FixedHitDieBonus        int              `json:"fixedHitDieBonus"`
	PointBuy                PointBuyPolicy   `json:"pointBuy"`
	MulticlassSlots         map[string][]int `json:"multiclassSlots"`
	CasterFractions         CasterFractions  `json:"casterFractions"`
	PactMagic               PactMagicPolicy  `json:"pactMagic"`
	Spellbook               SpellbookPolicy  `json:"spellbook"`
	Rest                    RestPolicy       `json:"rest"`
	// Optional: when present every character has this unarmed attack.
	UnarmedStrike *UnarmedStrike `json:"unarmedStrike,omitempty"`
	// Optional: when present melee attacks report their reach.
	MeleeReach *MeleeReach `json:"meleeReach,omitempty"`
	// Optional: when present the sheet reports the currency's total worth.
	Currency *CurrencyPolicy `json:"currency,omitempty"`
	// Optional: when present, damage taken while concentrating records the save
	// that keeps the spell.
	Concentration *ConcentrationPolicy `json:"concentration,omitempty"`
	// Optional: when present the sheet reports carried weight and capacity.
	Carrying *CarryingPolicy `json:"carrying,omitempty"`
}

// CarryingPolicy sets carrying capacity (the Strength score times
// CapacityPerStrength, in pounds, times the size's multiplier) and how many
// coins weigh a pound. SizeMultipliers is optional; when present it names
// every size category.
type CarryingPolicy struct {
	CapacityPerStrength float64            `json:"capacityPerStrength"`
	CoinsPerLb          float64            `json:"coinsPerLb"`
	SizeMultipliers     map[string]float64 `json:"sizeMultipliers,omitempty"`
}

// standardSizeMultipliers is the carrying-capacity multiplier both 5th-edition
// rulebooks print per size, used when a ruleset declares none.
var standardSizeMultipliers = map[string]float64{"Tiny": 0.5, "Small": 1, "Medium": 1, "Large": 2, "Huge": 4, "Gargantuan": 8}

// SizeMultiplier is the capacity multiplier of a size category.
func (policy CarryingPolicy) SizeMultiplier(size string) float64 {
	if policy.SizeMultipliers != nil {
		return policy.SizeMultipliers[size]
	}
	return standardSizeMultipliers[size]
}

// ConcentrationPolicy sets the save against damage: the higher of MinimumDC
// and the damage divided by DamageDivisor (rounded down), at most MaximumDC.
type ConcentrationPolicy struct {
	SaveAbility   string `json:"saveAbility"`
	MinimumDC     int    `json:"minimumDC"`
	DamageDivisor int    `json:"damageDivisor"`
	MaximumDC     int    `json:"maximumDC"`
}

// SaveDC is the concentration save after taking damage.
func (policy ConcentrationPolicy) SaveDC(damage int) int {
	return min(policy.MaximumDC, max(policy.MinimumDC, damage/policy.DamageDivisor))
}

// MeleeReach is a melee attack's reach; a weapon with the Reach property adds
// ReachBonus.
type MeleeReach struct {
	Base       int `json:"base"`
	ReachBonus int `json:"reachBonus"`
}

// CurrencyPolicy gives each coin's value in one common unit, and the coin a
// character's total worth is expressed in.
type CurrencyPolicy struct {
	WorthIn    string         `json:"worthIn"`
	CoinValues map[string]int `json:"coinValues"`
}

type UnarmedStrike struct {
	Name       string `json:"name"`
	Damage     string `json:"damage"`
	DamageType string `json:"damageType"`
}

type PointBuyPolicy struct {
	Budget int            `json:"budget"`
	Min    int            `json:"min"`
	Max    int            `json:"max"`
	Cost   map[string]int `json:"cost"`
}

type CasterFractions struct {
	Half  string `json:"half"`
	Third string `json:"third"`
}

type PactMagicPolicy struct {
	Tiers        []PactMagicTier `json:"tiers"`
	SlotLevelCap int             `json:"slotLevelCap"`
}

type PactMagicTier struct {
	Level int `json:"level"`
	Slots int `json:"slots"`
}

type SpellbookPolicy struct {
	BaseKnown     int `json:"baseKnown"`
	KnownPerLevel int `json:"knownPerLevel"`
}

type RestPolicy struct {
	LongRestHitDice string `json:"longRestHitDice"`
}

type RulesetCapabilities struct {
	WeaponMastery *bool `json:"weaponMastery"`
}

type BuilderPolicy struct {
	AbilityScoreAdvancement AbilityScoreAdvancement `json:"abilityScoreAdvancement"`
	BackgroundAbilityGrant  json.RawMessage         `json:"backgroundAbilityGrant"`
	SpeciesAbilityGrant     json.RawMessage         `json:"speciesAbilityGrant"`
	// Optional: when present every character knows and chooses these languages.
	Languages *OriginLanguages `json:"languages,omitempty"`
}

// OriginLanguages are the languages every character knows, and how many more
// their player chooses from a list at character creation.
type OriginLanguages struct {
	Known  []string `json:"known"`
	Choose int      `json:"choose"`
	From   []string `json:"from"`
}

// originLanguagesChoice identifies the ruleset's language choice in a build.
const originLanguagesChoice = "origin:languages"

func (languages *OriginLanguages) choice() []character.PlanChoice {
	if languages == nil || languages.Choose == 0 {
		return nil
	}
	return []character.PlanChoice{{
		ID: originLanguagesChoice, Kind: character.ChoiceLanguages, Count: languages.Choose,
		From: slices.Clone(languages.From), Prompt: "Languages",
	}}
}

func (languages *OriginLanguages) validate() error {
	if languages == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, id := range append(slices.Clone(languages.Known), languages.From...) {
		if !validStableID(id) || seen[id] {
			return errors.New("origin languages must be distinct IDs")
		}
		seen[id] = true
	}
	if languages.Choose < 0 || languages.Choose > len(languages.From) {
		return errors.New("origin languages offer too few options")
	}
	return nil
}

type AbilityScoreAdvancement struct {
	BaseLevels          []int               `json:"baseLevels"`
	Budget              int                 `json:"budget"`
	PerAbilityMax       int                 `json:"perAbilityMax"`
	FeatCategories      []string            `json:"featCategories"`
	CategoriesByLevel   map[string][]string `json:"categoriesByLevel"`
	CategoryAbilityCaps map[string]int      `json:"categoryAbilityCaps"`
}

type OriginAbilityGrant struct {
	Budget        int `json:"budget"`
	PerAbilityMax int `json:"perAbilityMax"`
}

type PactMagicResult struct {
	Slots int `json:"slots"`
	Level int `json:"level"`
}

func DecodeRuleset(record json.RawMessage) (Ruleset, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(record, &raw); err != nil || raw == nil {
		return Ruleset{}, errors.New("ruleset must be an object")
	}
	if _, extends := raw["extends"]; extends {
		return Ruleset{}, errors.New("ruleset inheritance is not supported")
	}
	var ruleset Ruleset
	if err := json.Unmarshal(record, &ruleset); err != nil {
		return Ruleset{}, fmt.Errorf("decode ruleset: %w", err)
	}
	if err := ruleset.Validate(); err != nil {
		return Ruleset{}, err
	}
	return ruleset, nil
}

func (ruleset Ruleset) StableID() string {
	if ruleset.RulesetID != "" {
		return ruleset.RulesetID
	}
	return ruleset.ID
}

// minimumRulesetVersion is the first ruleset shape that publishes the core
// formula constants this engine reads.
const minimumRulesetVersion = 4

// ProficiencyBonus is the profile's proficiency bonus at a total character level.
func (ruleset Ruleset) ProficiencyBonus(totalLevel int) int {
	return ruleset.Constants.ProficiencyBonusByLevel[strconv.Itoa(min(max(totalLevel, 1), 20))]
}

// FixedHitPoints is the fixed hit-point gain for a level with this hit die.
func (ruleset Ruleset) FixedHitPoints(hitDie int) int {
	return hitDie/2 + ruleset.Constants.FixedHitDieBonus
}

// LevelHitPoints is one character level's hit-point gain: the hit die's
// maximum at the first character level, otherwise a recorded roll or the
// fixed value; plus Constitution, never below the profile's minimum gain, then
// any per-level bonus. It also returns the die result and how it was chosen.
func (ruleset Ruleset) LevelHitPoints(characterLevel, hitDie int, recorded *int, constitution, perLevel int) (gained, result int, method string) {
	switch {
	case characterLevel == 1:
		result, method = hitDie, "first level maximum"
	case recorded != nil:
		result, method = *recorded, "recorded roll"
	default:
		result, method = ruleset.FixedHitPoints(hitDie), "average"
	}
	minimum := 0
	if ruleset.Constants.Character != nil {
		minimum = ruleset.Constants.Character.MinimumHPGain
	}
	return max(minimum, result+constitution) + perLevel, result, method
}

func (ruleset Ruleset) Validate() error {
	if !validStableID(ruleset.StableID()) || ruleset.RulesetVersion < 1 ||
		len(ruleset.Edition) > 80 || strings.TrimSpace(ruleset.Edition) != ruleset.Edition {
		return errors.New("ruleset identity is invalid")
	}
	if ruleset.RulesetVersion < minimumRulesetVersion {
		return fmt.Errorf("ruleset version %d predates the core formula constants; update the rules-data provider", ruleset.RulesetVersion)
	}
	constants := ruleset.Constants
	for level := 1; level <= 20; level++ {
		if bonus, ok := constants.ProficiencyBonusByLevel[strconv.Itoa(level)]; !ok || bonus < 0 {
			return fmt.Errorf("proficiency bonus row %d is missing", level)
		}
	}
	if constants.SpellSaveDCBase < 0 || constants.PassiveCheckBase < 0 || constants.UnarmoredArmorClassBase < 0 || constants.FixedHitDieBonus < 0 {
		return errors.New("ruleset formula bases are invalid")
	}
	if unarmed := constants.UnarmedStrike; unarmed != nil &&
		(strings.TrimSpace(unarmed.Name) == "" || unarmed.DamageType == "" || averageDamage(unarmed.Damage) <= 0) {
		return errors.New("ruleset unarmed strike is invalid")
	}
	if reach := constants.MeleeReach; reach != nil && (reach.Base < 1 || reach.ReachBonus < 0) {
		return errors.New("ruleset melee reach is invalid")
	}
	if currency := constants.Currency; currency != nil {
		if len(currency.CoinValues) == 0 || len(currency.CoinValues) > 20 || currency.CoinValues[currency.WorthIn] < 1 {
			return errors.New("ruleset currency is invalid")
		}
		for coin, value := range currency.CoinValues {
			if !validStableID(coin) || value < 1 {
				return errors.New("ruleset currency is invalid")
			}
		}
	}
	if policy := constants.Carrying; policy != nil {
		if policy.CapacityPerStrength <= 0 || policy.CapacityPerStrength > 1000 || policy.CoinsPerLb <= 0 || policy.CoinsPerLb > 100000 {
			return errors.New("ruleset carrying is invalid")
		}
		if multipliers := policy.SizeMultipliers; multipliers != nil {
			for _, size := range creatureSizes {
				if value := multipliers[size]; value <= 0 || value > 100 {
					return errors.New("ruleset carrying size multipliers are invalid")
				}
			}
			if len(multipliers) != len(creatureSizes) {
				return errors.New("ruleset carrying size multipliers are invalid")
			}
		}
	}
	if policy := constants.Concentration; policy != nil &&
		(!contains(Abilities[:], policy.SaveAbility) || policy.MinimumDC < 1 || policy.DamageDivisor < 1 || policy.MaximumDC < policy.MinimumDC) {
		return errors.New("ruleset concentration is invalid")
	}
	if policy := constants.Character; policy != nil {
		if policy.MaximumLevel < 1 || policy.MaximumLevel > 20 || policy.MinimumHPGain < 0 || policy.MinimumHPGain > 100 || len(policy.StandardArray) != 6 || policy.RollDice < 1 || policy.RollDice > 20 || policy.RollSides < 2 || policy.RollSides > 100 || policy.RollKeep < 1 || policy.RollKeep > policy.RollDice || strings.TrimSpace(policy.DistanceUnit) == "" || len(policy.DistanceUnit) > 30 {
			return errors.New("character policy is invalid")
		}
		for _, score := range policy.StandardArray {
			if score < 1 || score > constants.AbilityCapHard {
				return errors.New("character standard array is invalid")
			}
		}
	}
	if constants.AbilityCap < 1 || constants.AbilityCapHard < constants.AbilityCap ||
		constants.AttunementLimit < 0 || constants.ScrollCopyGPPerLevel < 0 {
		return errors.New("ruleset numeric constants are invalid")
	}
	if err := validatePointBuy(constants.PointBuy); err != nil {
		return err
	}
	for level := 1; level <= 20; level++ {
		row := constants.MulticlassSlots[strconv.Itoa(level)]
		if len(row) == 0 {
			return fmt.Errorf("multiclass slot row %d is missing", level)
		}
		for _, slots := range row {
			if slots < 0 {
				return fmt.Errorf("multiclass slot row %d is invalid", level)
			}
		}
	}
	if !validRounding(constants.CasterFractions.Half) || !validRounding(constants.CasterFractions.Third) {
		return errors.New("caster fractions are invalid")
	}
	if err := validatePactMagic(constants.PactMagic); err != nil {
		return err
	}
	if constants.Spellbook.BaseKnown < 0 || constants.Spellbook.KnownPerLevel < 0 ||
		(constants.Rest.LongRestHitDice != "all" && constants.Rest.LongRestHitDice != "half") {
		return errors.New("spellbook or rest policy is invalid")
	}
	if ruleset.Capabilities.WeaponMastery == nil {
		return errors.New("weapon mastery capability is required")
	}
	return validateBuilder(ruleset.Builder, constants)
}

func ScrollCopyCost(level float64, ruleset Ruleset) float64 {
	if level < 1 {
		level = 1
	}
	return ruleset.Constants.ScrollCopyGPPerLevel * level
}

func MulticlassSlots(casterLevel int, ruleset Ruleset) []int {
	if casterLevel < 0 {
		casterLevel = 0
	}
	if casterLevel > 20 {
		casterLevel = 20
	}
	return append([]int(nil), ruleset.Constants.MulticlassSlots[strconv.Itoa(casterLevel)]...)
}

func PactMagic(level int, ruleset Ruleset) *PactMagicResult {
	if level < 1 {
		return nil
	}
	slots := 0
	for _, tier := range ruleset.Constants.PactMagic.Tiers {
		if level >= tier.Level {
			slots = tier.Slots
		}
	}
	if slots < 1 {
		return nil
	}
	slotLevel := (level + 1) / 2
	if slotLevel > ruleset.Constants.PactMagic.SlotLevelCap {
		slotLevel = ruleset.Constants.PactMagic.SlotLevelCap
	}
	return &PactMagicResult{Slots: slots, Level: slotLevel}
}

func FeatASIFrom(grant map[string]any) []string {
	raw, ok := grant["from"].([]any)
	if !ok {
		return []string{}
	}
	result := make([]string, 0, len(raw))
	for _, candidate := range raw {
		value, ok := candidate.(string)
		if !ok {
			return []string{}
		}
		if value == "ANY" {
			return append([]string(nil), Abilities[:]...)
		}
		result = append(result, value)
	}
	return result
}

func validatePointBuy(policy PointBuyPolicy) error {
	if policy.Budget < 0 || policy.Min < 0 || policy.Max < policy.Min || policy.Cost == nil {
		return errors.New("point-buy policy is invalid")
	}
	for score := policy.Min; score <= policy.Max; score++ {
		cost, exists := policy.Cost[strconv.Itoa(score)]
		if !exists || cost < 0 {
			return fmt.Errorf("point-buy cost for %d is invalid", score)
		}
	}
	return nil
}

func validatePactMagic(policy PactMagicPolicy) error {
	if len(policy.Tiers) == 0 || policy.SlotLevelCap < 1 {
		return errors.New("pact magic policy is invalid")
	}
	previous := 0
	for _, tier := range policy.Tiers {
		if tier.Level <= previous || tier.Slots < 0 {
			return errors.New("pact magic tiers are invalid")
		}
		previous = tier.Level
	}
	return nil
}

func validateBuilder(builder BuilderPolicy, constants RulesetConstants) error {
	advancement := builder.AbilityScoreAdvancement
	seen := make(map[int]struct{}, len(advancement.BaseLevels))
	for _, level := range advancement.BaseLevels {
		if level < 1 || level > 20 {
			return errors.New("ability advancement level is invalid")
		}
		if _, duplicate := seen[level]; duplicate {
			return errors.New("ability advancement levels contain a duplicate")
		}
		seen[level] = struct{}{}
	}
	if advancement.Budget < 1 || advancement.PerAbilityMax < 1 ||
		advancement.PerAbilityMax > advancement.Budget {
		return errors.New("ability advancement budget is invalid")
	}
	for _, category := range advancement.FeatCategories {
		if !validCategory(category) {
			return errors.New("feat category is invalid")
		}
	}
	for rawLevel, categories := range advancement.CategoriesByLevel {
		level, err := strconv.Atoi(rawLevel)
		if err != nil || level < 1 || level > 20 {
			return errors.New("level-specific feat category is invalid")
		}
		for _, category := range categories {
			if !validCategory(category) {
				return errors.New("level-specific feat category is invalid")
			}
		}
	}
	for category, cap := range advancement.CategoryAbilityCaps {
		if !validCategory(category) || cap < constants.AbilityCap || cap > constants.AbilityCapHard {
			return errors.New("feat category ability cap is invalid")
		}
	}
	if err := validateOriginGrant(builder.BackgroundAbilityGrant); err != nil {
		return fmt.Errorf("background ability grant: %w", err)
	}
	if err := validateOriginGrant(builder.SpeciesAbilityGrant); err != nil {
		return fmt.Errorf("species ability grant: %w", err)
	}
	return builder.Languages.validate()
}

func validateOriginGrant(body json.RawMessage) error {
	if string(body) == "false" {
		return nil
	}
	var grant OriginAbilityGrant
	if len(body) == 0 || json.Unmarshal(body, &grant) != nil || grant.Budget < 1 ||
		grant.PerAbilityMax < 1 || grant.PerAbilityMax > grant.Budget {
		return errors.New("policy must be false or a valid budget")
	}
	return nil
}

func validRounding(value string) bool { return value == "up" || value == "down" }

func validStableID(value string) bool {
	if len(value) < 1 || len(value) > 80 {
		return false
	}
	for index, character := range value {
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' ||
			index > 0 && (character == '.' || character == '_' || character == '-') {
			continue
		}
		return false
	}
	return true
}

func validCategory(value string) bool {
	if len(value) < 1 || len(value) > 80 {
		return false
	}
	for index, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || index > 0 && (character == '.' || character == '_' || character == '-') {
			continue
		}
		return false
	}
	return true
}
