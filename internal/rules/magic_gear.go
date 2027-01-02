package rules

import (
	"regexp"
	"slices"
	"sort"

	"github.com/pjunak/addon-dnd-engine/character"
)

// A magic item's baseItem says it is a weapon, armor or ammunition of a base
// type. Its inventory instance then counts as that base record for attacks,
// Armor Class, slots, hands, weight and placements, and it adds its bonus.

// baseItemDecl is a record's baseItem: the kind of its base records, which
// records those are (fixed ids, or filters over that kind) and its bonuses.
type baseItemDecl struct {
	kind                                                    string
	ids, categories, ranges, properties, armorTypes, except []string
	bonuses                                                 []int
	// changes are what a weapon has instead of its base's fields, and
	// extraDamage the damage its hits add.
	changes     Object
	extraDamage []character.ExtraDamage
}

// baseAmmunition is the baseItem kind whose base records are the gear records
// that declare an ammunitionType.
const baseAmmunition = "ammunition"

// baseItemLimit bounds the record IDs a baseItem lists.
const baseItemLimit = 50

var (
	weaponCategories = []string{"simple", "martial"}
	weaponRanges     = []string{"melee", "ranged"}
	wornArmorTypes   = []string{"light", "medium", "heavy", "shield"}
)

// magicBaseItem reads a record's baseItem all or nothing. A record without one
// returns (nil, true).
func magicBaseItem(record Object) (*baseItemDecl, bool) {
	raw, exists := record["baseItem"]
	if !exists {
		return nil, true
	}
	declared := object(raw)
	if declared == nil {
		return nil, false
	}
	decl := &baseItemDecl{kind: text(declared["kind"])}
	for key, value := range declared {
		valid := true
		switch key {
		case "kind":
			valid = decl.kind == "weapon" || decl.kind == "armor" || decl.kind == baseAmmunition
		case "ids":
			decl.ids, valid = baseItemIDs(value)
		case "except":
			decl.except, valid = baseItemIDs(value)
		case "categories":
			decl.categories, valid = stringsOf(value), decl.kind == "weapon" && itemOneOf(value, weaponCategories)
		case "ranges":
			decl.ranges, valid = stringsOf(value), decl.kind == "weapon" && itemOneOf(value, weaponRanges)
		case "properties":
			decl.properties, valid = stringsOf(value), decl.kind == "weapon" && itemTexts(value, 100)
		case "armorTypes":
			decl.armorTypes, valid = stringsOf(value), decl.kind == "armor" && itemOneOf(value, wornArmorTypes)
		case "bonus":
			decl.bonuses, valid = baseItemBonuses(value)
		case "changes":
			decl.changes, valid = object(value), decl.kind == "weapon" && validWeaponChanges(object(value))
		case "extraDamage":
			decl.extraDamage, valid = baseItemExtraDamage(value)
			valid = valid && decl.kind != "armor"
		default:
			valid = false
		}
		if !valid {
			return nil, false
		}
	}
	filtered := len(decl.categories)+len(decl.ranges)+len(decl.properties)+len(decl.armorTypes)+len(decl.except) > 0
	if _, hasKind := declared["kind"]; !hasKind || len(decl.ids) > 0 && filtered {
		return nil, false
	}
	return decl, true
}

// baseItemIDs is a bounded list of distinct record IDs.
func baseItemIDs(value any) ([]string, bool) {
	entries := values(value)
	if len(entries) == 0 || len(entries) > baseItemLimit {
		return nil, false
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		id, ok := entry.(string)
		if !ok || !itemText(id, 200) || contains(ids, id) {
			return nil, false
		}
		ids = append(ids, id)
	}
	return ids, true
}

// baseItemBonuses reads one bonus from 1 to 10, or a list of distinct bonuses
// for the owner to pick from, in ascending order.
func baseItemBonuses(value any) ([]int, bool) {
	entries := values(value)
	if entries == nil {
		entries = []any{value}
	}
	if len(entries) == 0 || len(entries) > 10 {
		return nil, false
	}
	bonuses := make([]int, 0, len(entries))
	for _, entry := range entries {
		if !itemWhole(entry, 1, 10) || slices.Contains(bonuses, integer(entry, 0)) {
			return nil, false
		}
		bonuses = append(bonuses, integer(entry, 0))
	}
	slices.Sort(bonuses)
	return bonuses, true
}

// validWeaponChanges checks what a magic weapon has instead of, or beside, its
// base's fields: a damage type, more properties and a thrown range.
func validWeaponChanges(changes Object) bool {
	if len(changes) == 0 || !onlyKeys(changes, "damageType", "addProperties", "thrownRange") {
		return false
	}
	if value, exists := changes["damageType"]; exists && !itemText(value, 100) {
		return false
	}
	if value, exists := changes["addProperties"]; exists && (len(values(value)) == 0 || !itemTexts(value, 100)) {
		return false
	}
	if value, exists := changes["thrownRange"]; exists && (weaponDistance(value) == nil || !onlyKeys(object(value), "normal", "long")) {
		return false
	}
	return true
}

var extraDamagePattern = regexp.MustCompile(`^[1-9]\d?(?:d(?:4|6|8|10|12))?$`)

// baseItemExtraDamage reads the damage a magic weapon's hits add, such as
// {damage: "1d6", damageType: "cold"}. Without damageType it is the weapon's,
// and "when" says on which hits it counts.
func baseItemExtraDamage(value any) ([]character.ExtraDamage, bool) {
	entries := values(value)
	if len(entries) == 0 || len(entries) > 10 {
		return nil, false
	}
	result := make([]character.ExtraDamage, 0, len(entries))
	for _, raw := range entries {
		entry := object(raw)
		if entry == nil || !onlyKeys(entry, "damage", "damageType", "when") || !extraDamagePattern.MatchString(text(entry["damage"])) ||
			!itemOptionalText(entry, "damageType", 100) || !itemOptionalText(entry, "when", 200) {
			return nil, false
		}
		result = append(result, character.ExtraDamage{Damage: text(entry["damage"]), DamageType: text(entry["damageType"]), When: text(entry["when"])})
	}
	return result, true
}

// changedWeapon is the base weapon with the item's own fields.
func (decl *baseItemDecl) changedWeapon(base Object) Object {
	if len(decl.changes) == 0 {
		return base
	}
	weapon := cloneObject(base)
	if value := text(decl.changes["damageType"]); value != "" {
		weapon["damageType"] = value
	}
	if added := stringsOf(decl.changes["addProperties"]); len(added) > 0 {
		weapon["properties"] = anyStrings(unique(append(slices.Clone(stringsOf(base["properties"])), added...)))
	}
	if value := decl.changes["thrownRange"]; value != nil {
		weapon["thrownRange"] = value
	}
	return weapon
}

// recordKind is the kind of the base records.
func (decl *baseItemDecl) recordKind() string {
	if decl.kind == baseAmmunition {
		return "gear"
	}
	return decl.kind
}

// matches reports whether a record of the base kind can be the base. Armor
// needs a worn armor type for its slot and Armor Class, and ammunition the
// type that weapons name.
func (decl *baseItemDecl) matches(record Object) bool {
	id := text(record["id"])
	if decl.kind == "armor" && !contains(wornArmorTypes, text(record["armorType"])) {
		return false
	}
	if decl.kind == baseAmmunition && text(record["ammunitionType"]) == "" {
		return false
	}
	if len(decl.ids) > 0 {
		return contains(decl.ids, id)
	}
	properties := stringsOf(record["properties"])
	for _, property := range decl.properties {
		if !contains(properties, property) {
			return false
		}
	}
	return !contains(decl.except, id) &&
		(len(decl.categories) == 0 || contains(decl.categories, text(record["category"]))) &&
		(len(decl.ranges) == 0 || contains(decl.ranges, text(record["range"]))) &&
		(len(decl.armorTypes) == 0 || contains(decl.armorTypes, text(record["armorType"])))
}

// options lists the records the item may be, by name. Catalog scans do not
// make the candidates evidence; only the base a calculation reads is.
func (decl *baseItemDecl) options(records Records) []Object {
	result := []Object{}
	for _, candidate := range recordCatalog(records, decl.recordKind()) {
		if decl.matches(candidate) {
			result = append(result, candidate)
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return text(result[i]["name"]) < text(result[j]["name"]) })
	return result
}

// formIssue is why an item's base or bonus is not known.
type formIssue string

const (
	formKnown   formIssue = ""
	formChoose  formIssue = "choose"  // several options and no pick
	formInvalid formIssue = "invalid" // a pick the record does not offer
	formMissing formIssue = "missing" // no rules record matches
)

// itemForm is what one inventory instance of a magic weapon, armor or
// spellcasting focus is: its record's baseItem and spellcastingFocus resolved
// with the instance's picks. The records are shared and read-only.
type itemForm struct {
	record Object
	// decl is nil for a spellcasting focus that is no weapon or armor, and
	// focus is nil for an item that is no valid focus.
	decl    *baseItemDecl
	focus   *focusDecl
	options []Object
	// bonuses are what the record offers: its baseItem's, else its focus's.
	bonuses []int
	// base and bonus are set once each is fixed by the record or picked.
	base                  Object
	bonus                 int
	baseIssue, bonusIssue formIssue
}

// characterItemForm resolves an instance whose magic-item record declares a
// valid baseItem or spellcastingFocus. Any other instance returns nil.
func characterItemForm(item character.Item, records Records) *itemForm {
	if item.Reference == nil || item.Reference.Kind != "magic-item" {
		return nil
	}
	record := recordByID(records, item.Reference.Kind, item.Reference.ID)
	decl, valid := magicBaseItem(record)
	focus, focusValid := spellcastingFocus(record)
	if !focusValid {
		focus = nil
	}
	if !valid || decl == nil && focus == nil {
		return nil
	}
	form := &itemForm{record: record, decl: decl, focus: focus}
	if decl == nil {
		form.bonuses = focus.bonuses
		if item.BaseItemID != "" {
			form.baseIssue = formInvalid
		}
	} else {
		form.options, form.bonuses = decl.options(records), decl.bonuses
		switch {
		case item.BaseItemID != "":
			form.baseIssue = formInvalid
			for _, option := range form.options {
				if text(option["id"]) == item.BaseItemID {
					form.base, form.baseIssue = option, formKnown
				}
			}
		case len(form.options) == 1:
			form.base = form.options[0]
		case len(form.options) == 0:
			form.baseIssue = formMissing
		default:
			form.baseIssue = formChoose
		}
	}
	switch {
	case item.Bonus != 0:
		form.bonusIssue = formInvalid
		if slices.Contains(form.bonuses, item.Bonus) {
			form.bonus, form.bonusIssue = item.Bonus, formKnown
		}
	case len(form.bonuses) == 1:
		form.bonus = form.bonuses[0]
	case len(form.bonuses) > 1:
		form.bonusIssue = formChoose
	}
	return form
}

// applies reports whether the instance adds its bonus, changes and extra
// damage to its known base: a mechanical item does, while it is attuned if its
// record requires attunement. Callers add them only where they use the base, so
// an unequipped or suspended item adds nothing. Copies do not suppress each
// other: what each adds belongs to its own weapon.
func (form *itemForm) applies(item character.Item) bool {
	return form.base != nil && text(form.record["characterMechanics"]) != "narrative" && (!truth(form.record["attunement"]) || item.Attuned)
}

// equipmentRecord is the record whose equipment facts an instance has: the
// base of a magic weapon or armor once it is known, else its own record.
func equipmentRecord(item character.Item, records Records) Object {
	if item.Reference == nil {
		return nil
	}
	if form := characterItemForm(item, records); form != nil && form.base != nil {
		return form.base
	}
	return recordByID(records, item.Reference.Kind, item.Reference.ID)
}

// characterItemSlot is an instance's equipment slot. A magic armor whose base
// is still to be picked takes the slot all of its options share.
func characterItemSlot(item character.Item, records Records) string {
	if form := characterItemForm(item, records); form != nil && form.base == nil && len(form.options) > 0 {
		slot := characterEquipmentSlot(form.options[0])
		for _, option := range form.options[1:] {
			if characterEquipmentSlot(option) != slot {
				return "worn"
			}
		}
		return slot
	}
	return characterEquipmentSlot(equipmentRecord(item, records))
}

// baseItemGuidance lists what an instance may be for its equipment controls.
func baseItemGuidance(item character.Item, records Records, entry *character.EquipmentGuidance) {
	if item.Reference != nil {
		variants, _ := itemVariants(recordByID(records, item.Reference.Kind, item.Reference.ID))
		for _, variant := range variants {
			entry.Variants = append(entry.Variants, character.Option{ID: variant.id, Label: variant.name})
		}
	}
	form := characterItemForm(item, records)
	if form == nil {
		return
	}
	for _, option := range form.options {
		entry.BaseItems = append(entry.BaseItems, character.Option{ID: text(option["id"]), Label: firstText(option["name"], option["id"])})
	}
	entry.Bonuses = append([]int(nil), form.bonuses...)
}

// validateCharacterItemForm reports a magic weapon, armor or spellcasting
// focus's missing picks as warnings, so equipping it never stops play, and
// picks its record does not offer as blockers. Callers check only equipped or
// attuned items.
func validateCharacterItemForm(item character.Item, records Records, result *character.Result) {
	form := characterItemForm(item, records)
	if form == nil {
		if item.BaseItemID != "" || item.Bonus != 0 {
			addCharacterIssue(result, "item-base:"+item.ID, "inventory", engineText("{0} has no base weapon or armor or bonus to choose; clear its base and bonus.", item.Name), character.SeverityBlocker, item.Reference)
		}
		return
	}
	name := characterItemName(item, form.record)
	switch {
	case form.baseIssue == formKnown:
	case form.decl == nil:
		addCharacterIssue(result, "item-base:"+item.ID, "inventory", engineText("{0} has no base weapon or armor to choose; clear its base.", name), character.SeverityBlocker, item.Reference)
	case form.baseIssue == formChoose:
		addCharacterIssue(result, "item-base:"+item.ID, "inventory", engineText("Choose which "+form.decl.kind+" {0} is.", name), character.SeverityWarning, item.Reference)
	case form.baseIssue == formMissing:
		addCharacterIssue(result, "item-base:"+item.ID, "inventory", engineText("No "+form.decl.kind+" in the rules data can be {0}.", name), character.SeverityWarning, item.Reference)
	case form.baseIssue == formInvalid:
		addCharacterIssue(result, "item-base:"+item.ID, "inventory", engineText("{0} cannot be that "+form.decl.kind+"; choose one of its options.", name), character.SeverityBlocker, item.Reference)
	}
	switch form.bonusIssue {
	case formKnown, formMissing:
	case formChoose:
		addCharacterIssue(result, "item-bonus:"+item.ID, "inventory", engineText("Choose the bonus of {0}.", name), character.SeverityWarning, item.Reference)
	case formInvalid:
		addCharacterIssue(result, "item-bonus:"+item.ID, "inventory", engineText("{0} does not offer that bonus; choose one of its options.", name), character.SeverityBlocker, item.Reference)
	}
}
