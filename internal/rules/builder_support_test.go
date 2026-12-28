package rules

import "github.com/pjunak/addon-dnd-engine/character"

// ApplyBuilderChoice applies one choice to a copy of the decisions.
func ApplyBuilderChoice(decisions, change Object, records Records, ruleset Ruleset) Object {
	return applyOwnedBuilderChoice(cloneObjectDeep(decisions), change, records, BuilderPlan(decisions, records, ruleset))
}

// BuilderGuidance is the guidance without prepared option lists.
func BuilderGuidance(decisions Object, plan character.Plan, records Records, profile Ruleset) character.Guidance {
	return builderGuidance(decisions, plan, records, profile, nil)
}
