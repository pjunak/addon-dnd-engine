package rules

import "github.com/pjunak/addon-dnd-engine/character"

func grantTotal(sources []grantSource, field string) int {
	total := 0
	for _, source := range sources {
		total += integer(source.Grants[field], 0)
	}
	return total
}

func armorGrantBonuses(sources []grantSource, armor armorState) ([]character.ConditionalBonus, int) {
	rows, total := []character.ConditionalBonus{}, 0
	for _, source := range sources {
		for _, bonus := range objects(source.Grants["acBonuses"]) {
			raw, conditional := bonus["requires"]
			// An unsupported or empty condition must not turn a restricted bonus
			// into an unconditional one.
			applied := !conditional || len(object(raw)) > 0 && armorRequirementMet(raw, armor)
			value, status := integer(bonus["add"], 0), character.BonusInactive
			if applied {
				total += value
				status = character.BonusApplied
			}
			rows = append(rows, character.ConditionalBonus{Name: firstText(source.Record["name"], source.Source.ID),
				Source: source.Source, Value: value, Status: status, Requires: armorRequirementOf(bonus["requires"])})
		}
	}
	return rows, total
}

// armorRequirementOf copies a declared armor requirement for explanations,
// keeping only the fields the rules read.
func armorRequirementOf(raw any) *character.ArmorRequirement {
	declared := object(raw)
	if declared == nil {
		return nil
	}
	return &character.ArmorRequirement{
		ArmorTypes: stringsOf(declared["armorTypes"]), NoArmor: truth(declared["noArmor"]),
		NoShield: truth(declared["noShield"]), NotArmorTypes: stringsOf(declared["notArmorTypes"]),
	}
}
