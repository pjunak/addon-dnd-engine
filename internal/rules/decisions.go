package rules

import (
	"maps"
	"slices"

	"github.com/pjunak/addon-dnd-engine/character"
)

// Decisions are what the calculation reads: a character's choices and play
// state in the shape the arithmetic uses and, once normalized, what those
// choices grant. characterDecisions makes them from the saved inputs.
type Decisions struct {
	BaseStats map[string]int
	// ScoreCaps and ProficiencyBonus are set once effects are applied; without
	// them the ruleset's own values count.
	ScoreCaps        map[string]int
	ProficiencyBonus *int

	Species, Lineage, Background string
	Classes                      []character.PlanClass
	// FeatureChoices are the picks by choice ID, with "#slot" for a choice of
	// several.
	FeatureChoices map[string]string
	AbilityGrants  []abilityGrant
	ExtraFeats     []extraFeat
	ManualScores   bool

	// Spell selections by class ID, except GrantChoices by choice key.
	Cantrips, Spellbook, PreparedSpells, GrantChoices map[string][]string
	GrantCastingAbilities                             map[string]string
	SpellSwaps                                        []character.SpellSwap

	HP, TempHP int
	Inventory  []inventoryEntry
	Currency   map[string]float64
	// ResourceUses are the uses that remain; the saved inputs count spent ones.
	ResourceUses   map[string]int
	ActiveFeatures map[string]bool
	ItemGrants     []itemGrant

	choiceResults
	// FeatAcquisitions name every feat as the source of its grants, once per
	// acquisition.
	FeatAcquisitions []character.Source
}

// choiceResults are the lists the Builder's picks add up to.
type choiceResults struct {
	SkillProficiencies, SkillUpgrades       []string
	SkillExpertise                          map[string]bool
	SaveProficiencies, ToolProficiencies    []string
	WeaponProficiencies, ArmorProficiencies []string
	LanguageProficiencies                   []string
	WeaponMasteryChoices                    []string
	DamageResistances, ConditionImmunities  []string
	Feats                                   []string
}

// abilityGrant raises ability scores. A Cap of 0 keeps the normal cap. Its
// Assign map is replaced, never changed.
type abilityGrant struct {
	ID     string
	Source character.Source
	Assign map[string]int
	Cap    int
}

// extraFeat is a feat the DM granted outside the Builder's choices.
type extraFeat struct {
	ID, FeatID, Name string
	Level            int
}

// itemGrant is what one owned magic item grants. An inactive one only lists
// its resources.
type itemGrant struct {
	Source character.Source
	Grants Object
	Active bool
}

// inventoryEntry is an owned item as the calculation sees it. A magic weapon
// or armor names its chosen base record, its bonus and, in Magic, whether its
// magic works now.
type inventoryEntry struct {
	ID, Name, Kind, Ref string
	Qty                 int
	Location            string
	Attuned             bool
	SpellRef            string
	HandGrip            character.Grip
	BaseKind, BaseRef   string
	GearBonus           int
	Magic               bool
}

// source names an inventory entry as the source of its own bonus.
func (item inventoryEntry) source() character.Source {
	return character.Source{Type: character.SourceItem, ID: item.ID, Name: item.Name,
		Ref: &character.Reference{Kind: item.Kind, ID: item.Ref}}
}

// clone detaches every list and map a calculation or play command changes.
func (decisions *Decisions) clone() *Decisions {
	copy := *decisions
	copy.BaseStats, copy.ScoreCaps = maps.Clone(copy.BaseStats), maps.Clone(copy.ScoreCaps)
	copy.FeatureChoices, copy.GrantCastingAbilities = maps.Clone(copy.FeatureChoices), maps.Clone(copy.GrantCastingAbilities)
	copy.Classes, copy.AbilityGrants = slices.Clone(copy.Classes), slices.Clone(copy.AbilityGrants)
	copy.Cantrips, copy.Spellbook = maps.Clone(copy.Cantrips), maps.Clone(copy.Spellbook)
	copy.PreparedSpells, copy.GrantChoices = maps.Clone(copy.PreparedSpells), maps.Clone(copy.GrantChoices)
	copy.SpellSwaps, copy.Inventory = slices.Clone(copy.SpellSwaps), slices.Clone(copy.Inventory)
	copy.Currency, copy.ResourceUses = maps.Clone(copy.Currency), maps.Clone(copy.ResourceUses)
	copy.ActiveFeatures, copy.SkillExpertise = maps.Clone(copy.ActiveFeatures), maps.Clone(copy.SkillExpertise)
	// Effects add to these two.
	copy.SkillProficiencies, copy.SaveProficiencies = slices.Clone(copy.SkillProficiencies), slices.Clone(copy.SaveProficiencies)
	return &copy
}

// spellList is the selection a play command names.
func (decisions *Decisions) spellList(selection character.SpellList) *map[string][]string {
	switch selection {
	case character.ListCantrips:
		return &decisions.Cantrips
	case character.ListSpellbook:
		return &decisions.Spellbook
	case character.ListPrepared:
	}
	return &decisions.PreparedSpells
}

// put sets one entry of a map that may not exist yet.
func put[V any](target *map[string]V, key string, value V) {
	if *target == nil {
		*target = map[string]V{}
	}
	(*target)[key] = value
}

// wholeNumbers reads a record's map of whole numbers, such as the scores an
// ability bonus raises.
func wholeNumbers(value Object) map[string]int {
	result := make(map[string]int, len(value))
	for key, raw := range value {
		result[key] = integer(raw, 0)
	}
	return result
}
