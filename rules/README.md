# Character calculation

The production calculation is pure Go under `internal/rules`. The public
character path starts at `EvaluateCharacter` and `ApplyCharacterPlay`.
It converts typed authored decisions into the shared arithmetic/choice helpers,
then validates progression, items, effects, spells and play bounds. Presentation
and persistence consume its output without implementing edition formulas.

The provider's complete rules profile (ruleset version 4 or later) owns point
buy, arrays/roll methods, level bounds, HP minimum, ability caps, attunement
policy, movement units, melee reach, coin values, the concentration save, carrying
capacity, its size multipliers and coin weight, spell slots and recovery, and the core formulas: the
proficiency bonus by level, the spell save DC base, the passive check base,
the unarmored AC base and the fixed hit-point bonus (half the die plus it).
The five-point adjustment for net Advantage or Disadvantage on Perception,
the ability modifier, keeping current HP within the maximum, the first
level's maximum hit die and the carrying size multipliers of a profile that
omits them (the ones both 5th-edition rulebooks print) are engine arithmetic. Class/source facts supply specific progression,
prerequisites, choices, activations and effects. No book/add-on ID selects math.

Every evaluation builds fresh output. A request-local decoded record cache reuses
immutable feature catalogs and Builder source lookups for read-only work;
mutable lookups and nested values copied into Builder output remain detached.
The cache is discarded after evaluation, so provider and source-policy changes
cannot reuse an earlier calculation's records. Character lookups use IDs only. Ordinary source bonuses precede typed
minimum/set effects, and explicitly raised ability caps affect normal increases.
Movement that depends on walking speed is recomputed after item/DM bonuses.
Sense ranges use their greatest applicable contribution, with explicit typed
adjustments afterwards. Armor candidates obey worn-armor eligibility. Empty inventory instances may
remain carried or stored, but cannot stay equipped or attuned. Custom equipment
requires matching active DM mechanics at the current level and evaluation time.
Equip/attune guidance evaluates the proposed state, including item-conditioned
grant authority, without changing the caller's inventory. Validation and
projection share source-declared armor/shield slots. Attunement prerequisites
exclude the candidate's own attunement benefits and conditional waivers;
capacity warnings use the final authorized limit. Pure regressions cover
nonstandard record IDs/kinds, duplicate slots/copies, capacity grant withdrawal,
self-qualification, expired/revoked prerequisites and explicit DM adjudication.

Magic items may also declare `grants`, read all or nothing through a closed
allowlist of the feature vocabulary ([item grants](../contract/README.md#item-grants)).
One rule decides when an item is active, for its typed effects and its grants
alike: equipped, present, not suspended from a hand, attuned when required, and
the first copy of its record. An active item is a grant source keyed by its
inventory instance, after the other sources, and its stand-in record carries
only its name, so no other record field acts as a feature field. Item spells
never spend spell slots. An inactive item keeps only its uses, which rests
still restore; its saved picks and toggles wait without blocking, and using its
last unit clears them. Item picks are warnings rather than blockers, and an
item-granted condition's level counts the active items granting it.

A magic item's `baseItem` makes it a weapon or armor of a base type
([magic weapons and armor](../contract/README.md#magic-weapons-and-armor)).
Each inventory instance is resolved once per evaluation, from the record and
its own base and bonus picks, so its slot, grips, attack row, Armor Class,
armor requirements, weight and placements read the base record. Only a
complete item adds its bonus, only to its own attacks or AC and only while
attuned when required; copies do not suppress each other's bonus. Option
lists come from catalog scans and are not evidence; the base a calculation
reads is.

Ammunition resolves the same way to a gear record with an `ammunitionType`
(`ammunition.go`). It changes no attack by itself: each weapon that shoots it
lists the attack made with it.

A `spellcastingFocus` ([spellcasting foci](../contract/README.md#spellcasting-foci))
reuses that resolution for its bonus: its `baseItem`'s, or its own when it is
no weapon or armor. The picked bonus becomes ordinary spell attack and save DC
effects on the item's effect source, so the active-item rule decides when it
applies and identical foci do not stack.

Progression checks each acquired class/feat against its earlier state. Normalized
feat references retain their IDs through these checks and option filtering. A feat
cannot qualify itself using its own ability increase. Source-declared conditional
repetition reserves distinct enumerated choices per acquisition, bounds repetition
by the finite pool, and rejects unknown policies. Missing choices can save;
duplicates and later choices remain repairable through ordinary Builder guidance. Structured all/any,
ability, level and feature predicates are evaluated; unsupported prose requires
a specific recorded DM waiver. Invalid later choices remain available for repair.
Editor options reuse the same acquisition-order checks, restricted to the class
or candidate feat issues they consume. Saved characters still receive all
progression checks. Empty prerequisites skip sheet hydration without bypassing
repeatability checks. Progression normalizes earlier decisions only when a new
relevant prerequisite needs them. Applying authored choices reuses the
calculation's private decision map; the public Builder operation still detaches
its input. Calculations never cache eligibility across requests.

Source facts and explanations are retained separately from compact calculated
class/species/background identities. Numeric rows include their calculation
context; primary statistics include explicit terms, limits and source references.
Applied and suppressed DM/item contributions share one explanation format.

Body placement is independent authored organization. Only current source facts
or an active linked custom-item ruling supply placement choices. Multiple items
may share a display group without bypassing armor/shield or attunement limits.
Validation retains invalid assignments for explicit repair; calculation and
rest never move them. Consuming the final unit clears placement atomically.
Pure cases cover Face/Legs facts from arbitrary source IDs, multiple accessories,
malformed/withdrawn declarations, custom authority, incomplete builds, detached
results and unchanged statistics.

## Held equipment

The optional hand model uses source facts: `damage`, `properties`
(`two-handed`, `versatile`), `versatileDamage`, and `armorType: "shield"`.
No record or provider ID supplies a rule. A selected versatile weapon uses its
two-handed die in both the attack row and saved explanation; selected rows
retain the owned `itemId` and `grip`, including when multiple copies share a
source record. Equipped hand items consume at most two hands once this model is
authored; required-two-handed weapons consume both. Characters without hand
state keep their existing projection and inventory behavior.

Suspension excludes attacks, shield AC, item effects and item-conditioned DM
effects, even if another editor moves the suspended instance. It does not
release attunement capacity. Restoration requires the exact post-suspension
item fingerprint and current source eligibility. Changing even its notes
requires an explicit subsequent hand selection instead of automatic restoration.

The [official 2024 equipment rules](https://www.dndbeyond.com/sources/dnd/br-2024/equipment)
inform the supported grip/damage and shield behavior. This is equipment state,
not action or encounter simulation: shield don/doff costs, attack timing and
conditional mounted exceptions are not automated. Undeclared item mechanics
remain outside the supported hand options.

## Condition tracking

Condition IDs, level limits and supported effects come from the profile-selected
rule record. Optional authored selections stay detached and survive ordinary
evaluation/rest. Movement restrictions apply after other bonuses; zero Speed
wins and all results have a floor of zero. The D20 penalty remains an explicit
roll adjustment, separate from base statistics and spell save DCs. Existing
condition immunities suppress effects without discarding tracked selections.
This is bounded sheet guidance, not expiry, targeting or encounter resolution.
See the [condition contract](../contract/README.md#authored-conditions).

[Temporary effects](../contract/README.md#temporary-effects) are measured, not
recorded: the statistics are calculated without any active condition,
switched-on feature or timed grant, then with each of them alone, on a
values-only path that skips the Builder plan, guidance and explanations. Every full evaluation in the
rules tests also runs that path and fails on any difference in the marked
values, so the two cannot drift apart.

## Verification

Character regressions cover deterministic recalculation, DM revocation/expiry,
ability caps, multiclass acquisition order, HP bounds, recorded dice, rest and
spent counters, attunement, item effects and grants, conditional flight/senses,
copying costs and level replacement budgets. Worker tests exercise the closed worker boundary.

`go test ./internal/rules -run '^$' -bench BenchmarkMulticlassCharacterCatalog -benchmem`
measures a synthetic multiclass calculation with a larger choice catalog.
Ownership regressions mutate Builder results and reuse the same record snapshot
to check that caller decisions and borrowed nested records stay separate.

`testdata/regression-vectors.json` pins complete Hydrate, Builder plan and
choice results for 143 synthetic 2014 and 2024 characters. After a deliberate
behaviour change, regenerate it with
`go test ./internal/rules -run TestRegressionVectors -update` and review the
diff. The installed suites exercise current characters and package lifecycle
separately.

Content coverage is indexed in the provider's [coverage document](../../addon-dnd-2024-books/data/COVERAGE.md).
Record prose, tactical adjudication and undeclared effects must not be presented
as fully automated mechanics. New mechanics require source fields, interpretation
and regression evidence together.
