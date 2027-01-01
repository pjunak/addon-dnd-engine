package rules

import (
	"encoding/json"

	"github.com/pjunak/addon-dnd-engine/character"
)

// decisionsFrom reads a fixture written as a map. Feats given without their
// acquisitions, which normalizing adds, grant as they are.
func decisionsFrom(fixture Object) *Decisions {
	fields := cloneObject(fixture)
	feats := []string{}
	for _, feat := range values(fields["feats"]) {
		feats = append(feats, firstText(feat, object(feat)["featId"]))
	}
	delete(fields, "feats")
	body, _ := json.Marshal(fields)
	decisions := &Decisions{}
	if err := json.Unmarshal(body, decisions); err != nil {
		panic(err)
	}
	decisions.Feats = feats
	for _, id := range feats {
		decisions.FeatAcquisitions = append(decisions.FeatAcquisitions, character.Source{Type: character.SourceFeat, ID: id})
	}
	return decisions
}

// ApplyBuilderChoice applies one choice, written as the saved inputs hold it,
// to a copy of the decisions.
func ApplyBuilderChoice(decisions *Decisions, change Object, records Records, ruleset Ruleset) *Decisions {
	next := decisions.clone()
	points := object(change["value"])
	applyBuilderChoice(next, builderChoice{
		ID: text(change["choiceId"]), Slot: integer(change["slot"], 0), Value: text(change["value"]),
		Ability: text(points["ability"]), Amount: integer(points["amount"], 0),
	}, records, BuilderPlan(decisions, records, ruleset))
	return next
}

// BuilderGuidance is the guidance without prepared option lists.
func BuilderGuidance(decisions *Decisions, plan character.Plan, records Records, profile Ruleset) character.Guidance {
	return builderGuidance(decisions, plan, records, profile, nil)
}
