package rules

import "github.com/pjunak/addon-dnd-engine/character"

// ammunitionStack is one carried inventory entry that is ammunition: a gear
// record with an ammunitionType, or a magic item whose baseItem is one.
type ammunitionStack struct {
	itemID, name, kind string
	quantity           int
	magic              *attackItem
}

// carriedAmmunition lists the ammunition at hand in inventory order. Stored
// entries are out of reach, and magic ammunition counts once its type is known.
func carriedAmmunition(inventory []inventoryEntry, records Records) []ammunitionStack {
	stacks := []ammunitionStack{}
	for _, item := range inventory {
		if item.Location == "stored" {
			continue
		}
		base := item.Ref
		if item.BaseKind == baseAmmunition {
			base = item.BaseRef
		} else if item.Kind != "gear" {
			continue
		}
		record := recordByID(records, "gear", base)
		kind := text(record["ammunitionType"])
		if kind == "" {
			continue
		}
		stack := ammunitionStack{itemID: item.ID, name: firstText(item.Name, record["name"], item.ID), kind: kind, quantity: item.Qty}
		if item.Magic {
			stack.magic = &attackItem{name: stack.name, bonus: item.GearBonus, source: item.source()}
			if decl, _ := magicBaseItem(recordByID(records, item.Kind, item.Ref)); decl != nil {
				stack.magic.extraDamage = decl.extraDamage
			}
		}
		stacks = append(stacks, stack)
	}
	return stacks
}

// ammunitionRows is the attack made with each stack the weapon shoots. A
// weapon that names no ammunitionType lists none.
func ammunitionRows(subject attackSubject, context attackContext, stacks []ammunitionStack) []character.Ammunition {
	kind := text(subject.record["ammunitionType"])
	if kind == "" || !contains(stringsOf(subject.record["properties"]), "ammunition") {
		return nil
	}
	var rows []character.Ammunition
	for _, stack := range stacks {
		if stack.kind != kind {
			continue
		}
		subject.ammunition = stack.magic
		shot := attackRow(subject, context)
		rows = append(rows, character.Ammunition{ItemID: stack.itemID, Name: stack.name, Quantity: stack.quantity,
			AttackBonus: shot.AttackBonus, Damage: shot.Damage, ExtraDamage: shot.ExtraDamage})
	}
	return rows
}
