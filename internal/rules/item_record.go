package rules

import (
	"encoding/json"
	"slices"

	"github.com/pjunak/addon-dnd-engine/character"
)

// A magic-item record may describe several kinds of one item, such as the
// giants of a Belt of Giant Strength, in variants: the owner picks one for
// their copy. byWearer adds what only some species gain from the item. Each
// part declares characterEffects and grants like the record itself.

// itemVariant is one kind a record offers.
type itemVariant struct {
	id, name string
	part     Object
}

// itemVariantLimit bounds the variants and the byWearer parts of one record.
const itemVariantLimit = 50

// itemVariants reads a record's variants, all or nothing.
func itemVariants(record Object) ([]itemVariant, bool) {
	raw, exists := record["variants"]
	if !exists {
		return nil, true
	}
	entries := values(raw)
	if len(entries) < 2 || len(entries) > itemVariantLimit {
		return nil, false
	}
	variants := make([]itemVariant, 0, len(entries))
	for _, raw := range entries {
		entry := object(raw)
		if entry == nil || !onlyKeys(entry, "id", "name", "characterEffects", "grants") || !itemLocalID(entry["id"]) || !itemText(entry["name"], 120) ||
			slices.ContainsFunc(variants, func(other itemVariant) bool { return other.id == entry["id"] }) {
			return nil, false
		}
		variants = append(variants, itemVariant{id: text(entry["id"]), name: text(entry["name"]), part: entry})
	}
	return variants, true
}

// itemWearerParts are the parts a wearer of this species gains, all or nothing.
func itemWearerParts(record Object, species string) ([]Object, bool) {
	raw, exists := record["byWearer"]
	if !exists {
		return nil, true
	}
	entries := values(raw)
	if len(entries) == 0 || len(entries) > itemVariantLimit {
		return nil, false
	}
	parts := []Object{}
	for _, raw := range entries {
		entry := object(raw)
		_, only := entry["species"]
		_, except := entry["notSpecies"]
		if entry == nil || only == except || !onlyKeys(entry, "species", "notSpecies", "characterEffects", "grants") {
			return nil, false
		}
		ids := entry["species"]
		if except {
			ids = entry["notSpecies"]
		}
		if len(values(ids)) == 0 || !itemTexts(ids, 200) {
			return nil, false
		}
		// Without a species yet, the wearer gains only what everyone does.
		if species != "" && contains(stringsOf(ids), species) == only {
			parts = append(parts, entry)
		}
	}
	return parts, true
}

// itemRecord is what an inventory instance's record declares for this wearer:
// the record with the effects and grants of its picked variant and of the parts
// the wearer qualifies for. An invalid declaration adds nothing and makes valid
// false. Records are shared, so the result is a copy whenever it differs.
func itemRecord(item character.Item, input character.Inputs, records Records) (record Object, valid bool) {
	if item.Reference == nil {
		return nil, true
	}
	record = recordByID(records, item.Reference.Kind, item.Reference.ID)
	variants, variantsValid := itemVariants(record)
	parts, partsValid := itemWearerParts(record, input.Build.Species)
	if !variantsValid || !partsValid {
		return record, false
	}
	for _, variant := range variants {
		if variant.id == item.VariantID {
			parts = append([]Object{variant.part}, parts...)
		}
	}
	for _, part := range parts {
		record = withItemPart(record, part)
	}
	return record, true
}

// withItemPart adds a part's effects and grants to a copy of the record. Lists
// of the same grant are joined and distances merged; the record's readers check
// the result.
func withItemPart(record, part Object) Object {
	merged := cloneObject(record)
	if added := part["characterEffects"]; added != nil {
		merged["characterEffects"] = joinedDeclaration(merged["characterEffects"], added)
	}
	if added, exists := part["grants"]; exists {
		own, extra := object(merged["grants"]), object(added)
		switch {
		case extra == nil:
			merged["grants"] = added
		case merged["grants"] == nil || own != nil:
			grants := Object{}
			for field, value := range own {
				grants[field] = value
			}
			for field, value := range extra {
				grants[field] = joinedDeclaration(grants[field], value)
			}
			merged["grants"] = grants
		}
	}
	return merged
}

func joinedDeclaration(own, added any) any {
	if first, second := values(own), values(added); first != nil && second != nil {
		return append(slices.Clone(first), second...)
	}
	if first, second := object(own), object(added); first != nil && second != nil {
		joined := cloneObject(first)
		for key, value := range second {
			joined[key] = value
		}
		return joined
	}
	return added
}

// itemEffects are an instance's declared typed effects.
func itemEffects(record Object) ([]character.Effect, error) {
	if record["characterEffects"] == nil {
		return nil, nil
	}
	var effects []character.Effect
	body, err := json.Marshal(record["characterEffects"])
	if err == nil {
		err = json.Unmarshal(body, &effects)
	}
	return effects, err
}

// validateCharacterItemVariant reports a missing pick as a warning, so wearing
// the item never stops play, and a pick its record does not offer as a blocker.
func validateCharacterItemVariant(item character.Item, record Object, result *character.Result) {
	variants, _ := itemVariants(record)
	known := slices.ContainsFunc(variants, func(variant itemVariant) bool { return variant.id == item.VariantID })
	name := characterItemName(item, record)
	switch {
	case item.VariantID == "" && len(variants) > 0:
		addCharacterIssue(result, "item-variant:"+item.ID, "inventory", engineText("Choose which kind of {0} this is.", name), character.SeverityWarning, item.Reference)
	case item.VariantID != "" && !known:
		addCharacterIssue(result, "item-variant:"+item.ID, "inventory", engineText("{0} has no such kind; choose one of its options.", name), character.SeverityBlocker, item.Reference)
	}
}

// itemIdentity tells copies of one item apart from its other kinds: two Ioun
// Stones of Agility do not stack, but one of Agility and one of Insight do.
type itemIdentity struct {
	reference character.Reference
	variant   string
}

func itemIdentityOf(item character.Item) itemIdentity {
	return itemIdentity{*item.Reference, item.VariantID}
}
