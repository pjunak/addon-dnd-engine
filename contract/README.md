# D&D service contracts

The engine provides `dnd5e.rules-engine` 6.2.0 and consumes nonexclusive
`dnd5e.rules-data` 3.0.0. Provider selection, compatible books and generation
lifetime belong to the host. Runtime policy addresses contracts and record IDs.

## Character evaluation

`evaluate-character` accepts `{contractVersion:"rules-character.v3", inputs}`.
`character-play` adds `change`, a typed play command: a tagged union on
`operation` whose variants list exactly their fields (`character.PlayCommand`).
The response is
`{contractVersion:"rules-character-response.v3", identity, evaluation, policy}`.
Requests are bounded to `character.MaxRequestBytes` (180,000 bytes); callers
check their payload against it before calling, and a larger request fails with
`INVALID_REQUEST` naming its size. The public Go types in
[character/model.go](../character/model.go) generate the JSON Schemas through
`go run ./cmd/character-contract`; the sheet uses these same types.

## Typed model

Every part of the result is a typed struct in the `character` package:
`Sheet`, `Plan`, `Guidance`, `SpellOptions`, explanations, evidence and issues.
`sheet.status` is `calculated` or `needs-choices`; the calculated statistics
(the embedded `Calculation`) are absent while choices are missing, and play
state (inspiration, hands, quick use, storage, conditions, equipment,
carrying, concentration) is always present. Every `source` has the shared
`Source` shape. Explanations are keyed by JSON paths into the sheet and their
values are display values; `evidence[].facts` is the provider record without
its prose.

### Translatable wording

The Engine writes English. Text it words itself also carries its key in the
Engine's message catalog (`locales/*.json`, `message-catalog.v1`): the
English wording with `{0}`-style placeholders, plus the ordered string values
that fill them. Issues carry `messageKey`/`messageArgs`, explanations
`labelKey`/`labelArgs` and `formulaKey`/`formulaArgs`, and terms
`labelKey`/`labelArgs`; all are optional. Guidance `Text`, `Selection` and
size `Option` labels use the same catalog. Record names, rules-data prose and
raw property names have no key. A client translates a text with the host's
`i18n.message({text, key, args: {"0": …}, addon: <engine add-on ID>})` and
otherwise shows the English text. A refused play command answers
`INVALID_REQUEST` whose details carry the same wording as `issue`,
`issueKey` and `issueArgs` (`workerrpc.IssueDetails`).

Each closed set is a named string type with its values listed once:
play operations, effect targets and modes, grant conditions, source types,
choice kinds, resource kinds, rests, roll kinds and modes, movement modes,
issue severities and the smaller statuses. `go run ./tools/check.go` runs the
`exhaustive` linter, so every switch and map literal over a set covers all
of its values.

`character.Schema` and `character.TypeScript` read the same fields, so the
JSON Schemas and the TypeScript types Sheets generates always agree:

- A closed set is a string `enum` and a TypeScript union of literals.
- A tagged union (`PlayCommand`) is a `oneOf` of closed objects with a
  `const` tag, and a TypeScript union of object types.
- `omitempty` fields are optional and never null; a pointer without
  `omitempty` is required and may be null (`T | null`).
- Arrays and objects are never null. The service fills any missing list
  before it responds (`character.FillEmpty`).
- Named structs are shared `$defs`; schemas carry no size bounds, because the
  request limit already bounds the input.

## Rules data vocabulary

The Engine owns the `grants` vocabulary that classes, subclasses, features,
species, lineages, backgrounds, feats and complete magic items declare. Its Go
type (`internal/rules.Grants`) generates [contracts/grants.schema.json](../contracts/grants.schema.json),
which rules-data providers copy to reject bad grants at install. An evaluation
checks every record it read against the same vocabulary: a record whose grants
break it gives the warning `rules-data:<kind>:<id>` naming the problem, and the
well-formed fields still apply. Numbers are read only from JSON numbers; text
such as `"5"` is not a number.

### Supplements

A source completes an entry another source owns with a `supplement` record:

```json
{ "id": "…", "kind": "supplement", "name": "…", "book": "…",
  "target": { "kind": "spell", "ids": ["…"] },
  "set": { "name": "…" }, "add": { "classes": ["…"] } }
```

`set` replaces whole top-level fields and `add` appends the values a top-level
list does not have yet; neither may name `id`, `kind` or `book`. Supplements
apply in ID order, a `set` before an `add` of the same record, to every entry
the Engine reads. A target no enabled source has is ignored. The entry keeps its
own source; withholding the supplement's book withholds the change. A malformed
supplement makes the rules data incompatible, like a duplicate record ID.
Records of a single source need no supplements, so the Engine applies them only
when it combines several.

Inputs contain ordered levels with stable IDs and recorded HP rolls, foundation
and advancement decisions, spell selections/acquisitions, inventory instances,
spent resource counters, current/temporary HP, notes and typed DM grants.
The caller supplies the evaluation time in `play.asOf`. Repeated evaluation
of the same inputs and sources is deterministic and leaves those inputs intact.

The result includes inputs, projection, decision plan, labeled guidance, spell
options, issues, source evidence and explanations. `ready` means the declared
choices and supported mechanical constraints pass. Incomplete foundations
produce an explicit unknown projection rather than plausible zero statistics.
Per-item `equipment` guidance supplies equip/attune eligibility and exclusive armor slots.
The guidance includes `canSave` for legal incomplete builds and `saveIssues`,
an ordered array of issue objects explaining values that prevent saving. Required
choices that may legally remain unfinished are excluded from `saveIssues`;
`ready` still requires completion for play. `classOptions` supplies eligible
next classes. Choice
options include prerequisites and descriptions; the plan supplies point-buy
costs and bounds.

Expertise options use the proficiencies available at the granting character
level, including ordered multiclass acquisition and active DM proficiency
grants. Fixed Expertise and valid earlier selections exclude duplicate skills;
the current grant does not invalidate itself. Same-level creation choices
precede class choices, with stable ID order within each group. A declared
`changeOn` replacement may use current proficiencies. Combined
`skillExpertise` grants supply proficiency themselves. Guidance and validation
use the same option pool, and invalid slots retain exact
`invalid-option:<choice-id>#<slot>` identities for the coordinator's existing
slot repair behavior.

Repeatable feats supply separate `grants.choices` descriptors per granting
background/species, choice slot, advancement or DM grant. IDs have the shape
`feat:<feat-id>@<query-escaped-acquisition-id>:<local-choice-id>`; deleting one
source never renumbers another. Nonrepeatable feat IDs remain unchanged.
Acquisitions are discovered from declared choices, never arbitrary input-key
suffixes. Parents resolve before dependent selections. Guidance labels retain
the granting source, and each acquisition is checked for prerequisites;
nonrepeatable duplicates are rejected.

Typed skill/tool and mixed proficiency options share canonical eligibility.
Fixed proficiencies and earlier valid selections are excluded at acquisition
time. Within a level, class choices and direct origin choices precede granted
feat choices. The current acquisition keeps its own selections; duplicate slots
and later repeated selections block saving. Combined skill/Expertise training
can improve an existing proficiency. Source-declared replaceable training uses
current proficiencies after permanent choices. Individual tools and
instrument/game variants remain provider-owned IDs.

Conditional repetition supports the provider's `repeatable: { by: "choice",
choice: "<local-choice-id>" }` shape. It refers to one finite, single-slot
`enumerated` grant choice. Acquisition order follows character level prefixes;
same-level owners use stable acquisition IDs. Earlier valid selections reserve
their value, while later duplicates receive the existing slot-specific
`invalid-option` issue and repair guidance. Removing an owner releases its value
without renaming other choices. Missing picks remain legal incomplete builds;
more acquisitions than the declared pool permits block saving and are not offered.
Unknown conditional policies cannot authorize repetition. The plan marks the
owning descriptor `distinctAcrossAcquisitions: true`; consumers use its ordinary
options and completion guidance. This does not expand repeated spell/resource
mechanics or combat automation into new contract promises.

Class, subclass and feature choices can be supplied by a selected
`grants.choicePackages` branch. Builder discovery, acquisition validation and
hydration share that resolution. Enumerated parents resolve before dependent
feat choices even when their IDs sort later. Inactive branches contribute no
feats or spells; their authored values remain intact in the Engine result with
exact withdrawal issues for the coordinator. Class/subclass level requirements,
feat categories and nonrepeatable acquisition checks still apply.

A granted spell's optional source-declared class membership is retained as
`source.classId` without replacing the granting record identity. Its selected
list and casting ability remain independent facts.

A spell grant may be `atWill` (cast without a slot at its own level; slots
still upcast it), `ritualOnly` (cast only as a ritual, never with a slot) or
name a `resource` it spends (a key, or `{key, cost}`), such as Misty Step
through Steps of the Fey. The granted entry keeps `atWill`, `ritualOnly` or
`castResource` (with `castResourceCost` above one);
`spellOptions.granted[].slots` lists `""` for a free cast and the resource key
first, and `cast-granted-spell` accepts them. A choice's `maxSpellLevel:
"class"` is the highest level the granting class can cast, and `from.ritual:
true` keeps only spells with the ritual tag.

A class's own class, subclass and feature grants can change its
spellcasting: `spellLists` adds other classes' lists to the spells it can
prepare (`perClass[].spellLists`, used by options and validation), and
`spellbookBonus` steps (`[{level, count, school?}]` by class level) add
spellbook spells (`perClass[].spellbookBonus`, included in `spellbookKnown`).
`perClass[].spellbookBonusSources` lists each source's `{source, count,
school?}` from the step its class level reached. When that step names a
`school` (matched case-insensitively against spell records' `school`), the
class's spellbook must hold at least that many spells of the school, summed
over sources naming the same school. Otherwise the blocker
`spellbook-school:<classId>:<lowercase school>` references the first such
source and the Builder's spellbook step stays incomplete. A step without a
school leaves its spells open; older projections omit the sources.

Class-owned feat choices with `changeOn: "classLevel"` and
`levelReplacements: 1`, and spell-choice grants with `levelReplacements: 1`,
declare one replacement after the feature's acquisition level. The additive
`guidance.classReplacements` array supplies the owning class/source, choice key,
current class level, picked slots, eligible options and remaining allowance.
Consumers issue `replace-class-choice` with only `kind` (`feat` or `spell`),
`key`, `out` and `ref`. The Engine derives the owner and slot from current
guidance and appends a typed optional `build.replacements` entry atomically with
the changed choice. Legal incomplete builds may use this command; invalid
authored choices must be repaired first.

The ledger records source, class ID/level, kind, key, slot, outgoing/incoming
IDs and `recorded`/`import` origin. Its budget belongs to that grant and class
level, not a replaceable level-row ID. Another class level, rests, imports,
source withdrawal/reselection and provider changes do not restore it. Unused
prior levels are not banked. Ordinary Builder corrections remain possible but
must preserve the ledger. Earlier prerequisite checks reconstruct unchanged
feat replacement chains, so later acquisitions neither invalidate a legal
current feat nor qualify an earlier multiclass step. New candidates must still
satisfy their exact acquisition prerequisites and nonrepeatable restrictions.

An empty advancement `featCategories` list with no level-specific categories
means no category restriction; each option still needs its own prerequisites.
Level-specific categories are additive to the base list. Eligibility uses the
character level at that exact ordered acquisition, including multiclass levels,
not today's final level or the class level alone. Class, feature, ability and
spellcaster predicates use the calculated acquired state in both option filtering
and save validation. Narrative predicates still require an exact DM waiver.
Explicit feat ability caps remain owned by the source record/profile. When a
replacement feat supplies no ability increase, the old assignment is reported as
an `unavailable-choice`; the coordinator can withdraw only its previously saved
value through ordinary dependent-choice repair. New illegal assignments remain
blocked.

Option features are feature records with a `category` (Eldritch Invocations,
maneuvers, Metamagic). A class, subclass or feature offers them through a
choice with `fromCategory`; its descriptor keeps `fromCategory` and lists
`repeatableOptions`. Only chosen options are acquired: each appears once in
`sheet.features` (with `category`, its owning class or subclass as the source,
its record level, and `count` when a repeatable option fills several slots),
contributes its grants and offers its own choices once per slot that chose it.
Unchosen options grant nothing. An option's `prerequisite.level` is a level in
its own class and `prerequisite.feature` an acquired feature; options that do
not meet them are not offered, and a selection that loses them becomes an
`invalid-option` to repair. A repeatable option may fill several slots of one
choice; other options must differ.

A choice with `optionKind` offers records of that kind, such as Beast stat
blocks for Wild Shape or magic items for an Artificer's plans: its explicit
`from` list, the `fromByLevel` lists (`{"<class level>": [ids]}`) the class
has reached, and the records matching `filter` as overridden by reached
`filterByLevel` steps. Filters are closed: `creatureType`, `maxCr`, `fly`
(`false` excludes a Fly Speed in the record's `speeds`), `rarity`,
`itemTypes` and `notItemTypes`; an unknown key matches nothing. The
descriptor keeps `optionKind` and options read their labels from those records.
A subclass or acquired feature of the same class may declare
`grants.choiceOverrides` (`[{choiceId, ...}]`) to replace a class choice's
`from`, `fromByLevel`, `filter`, `filterByLevel`, `count` or `countByLevel`,
such as Circle Forms raising Wild Shape's challenge rating.

`sheet.selections` lists class choices whose picks are not features of their
own (Divine Order, Hunter's Prey, Wild Shape forms): the choice `id`, its
guidance label, `source` and `values` (`id`, `label`, and `kind` for another
record kind, whose record is retained as evidence). Chosen option features
appear among the features instead.

Subclass feature rows resolve inline local IDs to canonical records within the
owning class/subclass. Record levels govern acquisition; unrelated or future
features never satisfy a prerequisite. Inline-only features remain readable.
A class table label with no class record resolves to a shared generic feature
record of that name (`shared: true`, such as Ability Score Improvement), so its
text reaches the evidence; any other unmatched label stays label-only.
Once a subclass is chosen, the class table's subclass-choice slot — the label
reading "<class name> Subclass" at the class's `subclassLevel` — becomes a row
for the chosen subclass itself (`id`, `name`, `kind: "subclass"`, the class as
`source`), its record retained as evidence, and the generic "Subclass Feature"
placeholder labels disappear in favor of the subclass's own feature rows.
Without a chosen subclass those printed labels stay as before. Feature rows
without `kind` remain feature records.
The additive `sheet.feats` array retains each acquired feat's `id`, `name` and
`count`, with prose in the existing bounded evidence. It contains acquired feats,
not the option catalog. Consumers can render saved feat details without live
rules; older projections may omit this array.

Builder sections count required decisions, including the first class and class
cantrips/spellbook selections. Their issues carry a stable `id` target and `tab`.
Invalid existing foundation/advancement choices have `repair: true` and do not
count as complete. This does not remove the input or make a rejected choice
saveable. Labels retain readable `label` text; `labelKey` templates in the
Engine's catalog and ordered string `labelArgs` let clients translate Engine
UI wording while preserving authored record names ([translatable
wording](#translatable-wording)). Clients may fall back to `label`.

Choice validation issues use `<kind>:<choice ID>#<slot>` identities. In particular,
`unavailable-choice`, `invalid-option` and `choice-count` identify the exact
withdrawn selection. The `target` is the choice group, not permission to remove
every slot in that group.

Removing a class level can strand other selections; the Engine reports them so
a consumer withdraws exactly those instead of re-deriving the rules:
`subclass-level:<classId>` marks a subclass recorded for a missing class, below
that class record's required `subclassLevel` or belonging to another class,
and `spell-class:<cantrips|spellbook|prepared>:<classId>` marks spells selected
for a spellcasting class the character no longer has (`spell-count:` remains
over-capacity only). Each spellbook caster in `sheet.spellcasting.perClass`
carries `spellbookCapacity`: the spells its levels grant plus copied spells
recorded as acquisitions; validation uses the same figure.

Every caster also carries `preparedCount`, the distinct spells on its
`play.preparedSpells` list, beside the existing `preparedLimit`. When the source
says when the list may change, `preparation` gives `{on, count}`: `on:
"longRest"` from the class's `spellcasting.preparationChange` (`count` is
`"all"` or a number of spells), or `on: "classLevel"` from its
`levelReplacements`. It is guidance for display; preparation is not restricted
by it. Older projections omit both fields.

Unsupported prerequisites require an exact issue-ID waiver from an authorized
DM. Narrative content and encounter effects remain visible source facts.

## Authored Inspiration

The optional boolean `inputs.play.inspiration` records the current allocation.
Omission is valid and displays as unavailable;
explicit `false` records spending it. Evaluation does not populate an omitted
input, and calculation, rests and other play commands preserve its value.
This is authored state, with no automatic award, reroll or encounter resolution.

Supporting engines return `guidance.authoredPlay.inspiration: true`, the boolean
`sheet.inspiration` and its saved explanation, including for incomplete builds.
Consumers enable editing only with that guidance and fail changes without
silently dropping the value. The Sheets schema includes the same optional DTO
field.

## Authored conditions

Optional `inputs.play.conditions` contains ordered, distinct `{id,level}` rows.
The complete rules profile may name a `constants.character.conditionRules`
record with closed `conditionDefinitions`; [the provider field contract](../../addon-dnd-5.5e-srd/data/SCHEMA.md#condition-definitions)
owns these source facts. No catalog or edition defaults are embedded in the
Engine. Unknown IDs, duplicates and invalid levels block saving without changing
input. Missing/malformed definitions offer no choices; saved selections remain
available for explicit removal or source restoration.

`guidance.authoredPlay.conditions: true` advertises support. `guidance.conditions`
returns `available` and `options` with identity, name, summary, reference,
`maximumLevel` and `canAdd`. Existing condition immunities make a retained
selection inactive and prevent offering it as a new choice; gaining immunity
does not erase authored tracking. Legal incomplete builds can retain conditions.

Saved `sheet.conditions` rows carry level, source, summary, active/immune/
unavailable status and a terminal-level marker. Movement restrictions apply
after equipment/DM bonuses to walking and all declared special speeds, with
zero Speed taking precedence and a floor of zero. `sheet.conditionEffects.
d20Adjustment` is a separate signed roll adjustment, **not included** in ability
modifiers, skill/save/attack bonuses, Initiative or spell save DCs. Consumers
must show that distinction. Explanations retain source facts for offline reading.

Evaluation and short rests preserve the input list. On a completed long rest,
`reduceOnLongRest: true` lowers an authored condition by one level and removes
it at zero. Terminal levels stay for adjudication. This never changes an
item's granted conditions. All other changes require explicit edits. A definition's
optional `rolls` (`{on, mode, abilities?, when?}`) join `sheet.advantages`
while the condition is active, as described under advantages. With
`endsConcentration: true` an active condition is named in
`sheet.concentration.endedBy` (see Concentration). Other expiry, source-specific
rest exceptions, rolls made against the character, targeting,
dropping items, inferred conditions, death and condition-implied conditions
are not automated. No HP,
inventory or core status is changed by a condition. Sheets checks the shape
of each transition. Update the Engine and Sheets before installing a source
that declares recovery. Older Engines reject unknown definition fields and
older Sheets reject changes to conditions on rest.

Active items add granted rows after the authored ones (see
[Item grants](#item-grants)): one `{id, name, summary, level, granted: true,
sources, status}` row per condition ID. `level` is the number of active items
granting it, the first of them in inventory order supplies `name` and
`summary`, and `sources` lists their item sources. `status` is `active`, or
`immune` under a matching condition immunity. Granted rows are not authored
play state: they never enter `inputs.play.conditions`, cannot be removed and
have no automated effect.

## Concentration

Optional `inputs.play.concentration` is `{ref, saveDC?}`: the spell the
character concentrates on and a pending save after damage. A successful
`cast-spell`, `cast-granted-spell` or `cast-ritual` of a spell record with
`concentration: true` replaces it; other casts leave it unchanged. When the
ruleset declares `constants.concentration` (`saveAbility`, `minimumDC`,
`damageDivisor`, `maximumDC`), `damage` while concentrating sets `saveDC` to
the higher of `minimumDC` and the damage divided by `damageDivisor` (rounded
down), at most `maximumDC`; damage absorbed by temporary HP counts. Without
that constant no save is recorded. `keep-concentration` clears the pending
save and `end-concentration` removes the value; both take no other fields,
fail when the character is not concentrating, and work on a character with
blocking issues. Rests, healing and conditions never change it.

`sheet.concentration` gives `ref`, `name`, `saveDC` when a save is pending,
`saveAbility` and `saveBonus` (that saving throw plus
`concentrationSaveBonus`) from the ruleset constant, and `endedBy`, the name
of an active condition that ends Concentration. Advantage on the save is the
`concentrationAdvantage` roll mark. An unavailable spell is a warning; an
invalid save DC is a blocker.

## Temporary effects

A character request may add `temporaryEffects: true` (service 6.1.0; a 6.0.0
Engine refuses the field). The calculated sheet then carries
`sheet.temporaryEffects`, one entry for each value that temporary play state
changes now: `{path, row?, tone, causes}`. Without the flag, or without a
temporary cause, the field is absent, so a caller that decodes results
strictly against an older model keeps working as long as it sends no flag.

Temporary means it comes from play state and can end during play: active
authored conditions (an immune or unavailable row is not active), features the
player switched on (`play.activeFeatures`, item toggles included) and active
DM grants whose `expiresAt` has not passed at `play.asOf`. The build, levels,
feats, worn armor and shields with their restrictions (armor's Stealth
Disadvantage stays unmarked), equipped or attuned items and grants without an
expiry are not temporary. Conditions an active item grants have no automated
effect, concentration spells have no computed effects and temporary hit
points are not marked, so none of them marks anything.

The Engine calculates the character once without any temporary cause (the
baseline) and once with each cause alone on top of it (the statistics only,
without plan, guidance or explanations), and compares the values below, so a
mark follows every rule that applies a cause. Every value is better higher. A
value is marked when it differs from the baseline, in number or in net
Advantage and Disadvantage, or when a cause alone changes it: two conditions
that each give Disadvantage both mark the roll, and a temporary Advantage that
cancels a temporary Disadvantage marks it `mixed` with both causes. A
permanent effect is part of the baseline, so a temporary Disadvantage on
Stealth under armor's Stealth Disadvantage marks nothing. The causes of a
value are those that change it alone; an effect that appears only in
combination is attributed by taking each cause away from the current state
instead, and a marked value always lists a cause. One cause costs one more
calculation and n causes n + 1, plus one per cause whose number overlaps with
another's.

| Path | Row | Value | D20 Test |
| --- | --- | --- | --- |
| `derived.armorClass` | | Armor Class | |
| `derived.speed`, `flySpeed`, `swimSpeed`, `climbSpeed`, `burrowSpeed` | | the speeds | |
| `derived.initiative` | | Initiative and its roll marks | yes |
| `derived.maxHp` | | maximum hit points | |
| `derived.passivePerception` | | passive Perception | |
| `abilities.<A>.score` | | ability score | |
| `abilities.<A>.mod` | | modifier, the ability's check and its `checkAdvantage`/`checkDisadvantage` | yes |
| `saves.<A>.total` | | saving throw and its roll marks | yes |
| `skills.<skill>.total` | | skill and its roll marks | yes |
| `senses.<sense>` | | sense range | |
| `weapons.attackBonus` | attack key | attack roll and the attack roll marks | yes |
| `weapons.damage` | attack key | damage text, compared by its average | |
| `spellcasting.perClass.spellAttack` | class ID | spell attack and the attack roll marks | yes |
| `spellcasting.perClass.saveDC` | class ID | spell save DC | |
| `concentration.saveBonus` | | Concentration save while concentrating | yes |

An attack key (`character.AttackKey`) is `item:<inventory ID>`,
`feature:<feature attack ID>` or `unarmed`; a row is never named by its
position. Entries keep the table's order, with skills and senses by ID and
rows in sheet order.

Each cause gives `kind` (`condition`, `active-feature`, `timed-grant`), `id`
(the condition's ID, the activation's key or the grant's ID), `name` (the
record or grant name as it is; a condition also gives its rules-data
`labelKey` and, when it has levels, its `level`), its own `tone` and
`changes`. Causes are listed as authored conditions in order, switched-on
features by key, then timed grants in order. A change is `add` (`value`,
negative for a penalty), `set` (a speed held at `value` 0), `advantage` or
`disadvantage` (the net roll mark the cause adds or cancels), or `other` (a
different damage die). `add` and `set` say in `included` whether the
displayed value already holds them: a condition's D20 adjustment is an `add`
with `included: false` on every D20 Test, beside the unchanged printed bonus,
and so is a number another cause overrides (a Speed penalty under Speed 0).
A tone is `bonus` or `penalty`; changes or causes that disagree, and a change
that is neither better nor worse, give `mixed`.

## Hands and grip

Optional `inputs.play.hands` contains `main` and `off` owned inventory IDs
(empty means free), `grip: "one" | "two"`, and optional `suspendedOff`.
The suspended value records `itemId`, `expectedItemSha256` and optional prior
`bodyPlacement`. The digest comes from `character.HandItemFingerprint` over the
complete typed item after suspension. Absent hand state stays absent; the Engine
does not choose items or rewrite earlier characters during evaluation.

`character-play` accepts closed `{operation:"set-hand", hand:"main"|"off",
itemId}` and `{operation:"set-grip", grip:"one"|"two"}` changes. Selecting an
item equips that exact instance, clears container membership and stows the old
selection. A two-handed grip suspends only the selected off-hand instance:
carry it, clear its body placement and exclude its active equipment effects,
while retaining attunement, quantity, notes, source and acquisition. Releasing
the grip restores the exact still-carried, unchanged, positive-quantity,
eligible instance and prior compatible placement. Missing, consumed, moved,
edited, ineligible or blocked instances leave the hand free; no item is created.

`guidance.authoredPlay.hands: true` advertises editing, including on legal
unfinished builds. `guidance.hands` supplies instance options (`canMain`,
`canOff`, `grips`), `canTwo`, `canRelease` and `restoreReason`. Saved
`sheet.hands` and its explanation contain selected identities and active state.
A failed restoration records `restoreReason` and `unrestoredItem` in the saved
projection; stable reasons are `missing`, `empty`, `changed`, `ineligible` and
`occupied`. Ordinary evaluation/play preserves authored hand state. Removed
or stowed selections stay available for explicit repair with an inactive
warning; malformed identities/grips and excess equipped hand capacity block saves.

The Sheets coordinator additionally checks that provider responses preserve
unrelated authored values.

## Species size

A species may declare `sizeOptions` as distinct canonical size labels.
The Engine returns one `kind: "size"` creation descriptor with stable ID
`species:<id>:size`, count one and source-owned options. Option `labelKey`
is an optional translatable UI key; absent keys leave authored labels intact.
The existing `build.choices` array owns the selection; there is no new saved
schema or automatic default.

`sheet.derived.size` and its explanation retain the chosen value and species
evidence. Fixed-size records use their canonical `size` directly. Unselected or
invalid size choices and undeclared compound summaries omit the projection
field. Neither produces an inferred choice. Missing choices can save as incomplete builds; forged values/slots
use ordinary validation and stable repair issue IDs. Changing sources does
not mutate Engine inputs. The coordinator's existing explicit save/adoption
policy determines whether an already saved invalid selection is withdrawn.
This covers base species size, not temporary transformations or combat rules.

Public character DTO changes must regenerate `contracts/character-*.schema.json`
with `go run ./cmd/character-contract`. The character tests reject stale packaged
input/result schemas before release.

## Body placement

An inventory instance may carry optional `bodyPlacement`, chosen from the
source record's `bodyPlacements`. The vocabulary is `head`, `body`, `wrists`,
`legs`, `feet`, `face`, `neck`, `shoulders`, `waist`, `gloves` and `other`.
These are presentation groups, not anatomy assumptions or mechanical slots.
Multiple accessories may use the same group; armor/shield exclusivity and
attunement remain independently enforced. Names, browse tags and catalog kind
never infer placement. Missing, duplicate or unknown source declarations offer
no placement. A custom item with active linked DM mechanics may use any group;
the declaration never grants that authority to an ordinary narrative item.

Only positive-quantity equipped instances may be assigned. Omission is valid
and evaluation never supplies defaults. Invalid or withdrawn placements remain
unchanged with a save blocker; consumers can explicitly clear them for repair.
Stowing or zeroing an item must clear placement in the same input. The final
`consume-item` unit clears it in the detached play result, retaining item/pin
identity, notes and acquisition. Other evaluation/play operations preserve it.

`guidance.authoredPlay.bodyPlacement: true` advertises editing. Each
`guidance.equipment[id].bodyPlacements` lists source-compatible groups, while
`canEquip` still determines mechanical eligibility.
`sheet.equipment[id].bodyPlacements` retains the source facts for reading;
`sheet.bodyPlacement` retains authored `{itemId,name,placement}` rows and a
saved explanation. Neither saved projection authorizes an action.
A provider must never silently remove the field.

## Storage containers and membership

`play.containers` optionally stores ordered `{id,name,itemId?}` organizational groups.
An inventory instance may declare `containerId` referencing one of those groups.
IDs must be distinct and nonempty; labels are nonblank and at most 120 characters.
The 500-container input limit is a payload bound, not physical carrying capacity.
Duplicate labels remain legal; identity is always the ID. There is no nesting,
source-item creation or additional equipment effect; weight and capacity are
reported under Carrying.

Membership is limited to carried/stored entries, including depleted quantities.
It never changes location, attunement allocation, notes, grants or quick-use
availability. Equipping requires explicitly clearing that item's membership.
Removing a container requires unassigning its members in the same input; dangling
references are blockers, never automatically deleted or redirected.

`guidance.authoredPlay.storage: true` advertises editing support.
`guidance.storage` supplies `maximumContainers` and `maximumNameLength`.
Saved `sheet.storage.containers` retains each ID, name and ordered `itemIds`,
including empty groups and depleted entries. Evaluation and play preserve authored
groups and membership; absent optional fields stay absent.
Invalid inputs remain intact for correction, including unfinished builds.

## Carrying

When the ruleset declares `constants.carrying` (`capacityPerStrength`,
`coinsPerLb`, optional `sizeMultipliers`), `sheet.carrying` reports `weightLb`
(equipped and carried items plus coins) against `capacityLb` (the final
Strength score × `capacityPerStrength` × the size's multiplier), with
`itemsLb`, `coinsLb`, `coinWeight`, `storedLb`, `weightlessLb`, `unknown`
(item IDs without a weight), `items` (`{eachLb, totalLb, custom}` per item)
and `containers` (`{loadLb, capacityLb?, weightless, stored}` per container,
`stored` when every member is stored). An item weighs
its authored `weightLb` or its record's `weightLb`, times its quantity. Stored
items and items in a container whose linked item's record declares
`container.weightless` are listed but not counted. Coins count unless
`play.coinWeight` is `false`. Nothing is enforced; going over capacity is
shown, not blocked.

The size is `sheet.derived.size`. `sizeMultipliers` maps every size category
(`Tiny`, `Small`, `Medium`, `Large`, `Huge`, `Gargantuan`) to a positive
multiplier; a ruleset that omits it gets the multipliers both 5th-edition
rulebooks print: ×½, ×1, ×1, ×2, ×4 and ×8. A selected grant source's
`grants.carryingSizeSteps` (a positive integer) counts the character that many
sizes larger for carrying capacity only (Powerful Build); the largest grant
applies, grants do not add up, and nothing counts beyond Gargantuan. While the
size is unknown (an unmade size choice) capacity has no size multiplier. The
`carrying` explanation lists the Strength term (the capacity before size), a
`{0}: carrying size +{1}` term per grant with its `source`, and a
`<Size> size: capacity × {0}` term whose value is `capacityLb`; its `sources`
are the grant sources. Engines before 6.5.0 do not know the grant and report
it as rules data outside the vocabulary (a warning), and ignore
`sizeMultipliers`.

A container's optional `itemId` links it to the inventory item that is the
container; that item's record `container.capacityLb` is its capacity.
`guidance.storage.containerItems` lists inventory items whose records declare a
container (`{itemId, capacityLb?, weightless}`). A link to a missing item, an
item linked twice, an item stored inside its own container and a negative item
weight are blockers.

## Quick-use inventory references

`play.quickUse` is an optional ordered list of distinct owned inventory instance
IDs, bounded by the character input limit. Omitting it leaves existing characters
unchanged. Pins never duplicate item records, quantities, source references,
grant links or notes. Stored and depleted instances may remain pinned; missing
or duplicate references block saving without normalization.

`guidance.authoredPlay.quickUse: true` advertises support. Per-instance
`guidance.quickUse[id]` returns `canUse` and a stable reason (`empty`, `stored`,
or `build`). The saved `sheet.quickUse` rows and explanation retain order,
instance identity, name, quantity, location and availability for reading.
Availability describes the item; only live guidance authorizes an action.

`character-play` accepts `{operation:"consume-item", itemId}`. It uses one
positive-quantity carried/equipped instance and rejects extra fields. No item
effects, healing, rest replenishment or encounter resolution are implied. Using
the last unit retains the entry, pin and notes while clearing its attunement
and moving an equipped empty instance to carried, in the same detached result.
It also clears the uses, toggles, spell choices and casting abilities that
instance owns (its `item:<instance>:` keys); a scroll emptied by copying a
spell is cleared the same way.
All ordinary validation still applies. Explicit item deletion must also remove
its pin in the same proposed input; an unpin alone never deletes inventory.
Consumers persist through their existing authenticated optimistic command and
exact-retry boundary.

## Equipment eligibility

`guidance.equipment` is keyed by inventory instance ID. Each entry exposes
`slot` (`armor`, `shield` or `worn`), `canEquip` and `canAttune`, and for a
magic weapon, armor or spellcasting focus its `baseItems` and `bonuses` to
pick from. A magic
armor whose base is still to be picked takes the slot all its options share.
A rejected action includes `equipReason` or `attuneReason`: `empty`,
`source`, `mechanics`, `not-required`, `build`, `capacity`, `duplicate`
or `prerequisite`. These are stable translation codes, not instructions to
delete items. `sheet.equipment[id].slot` retains the same source-declared slot
for provider-free display; it does not retain permission to perform an action.

Armor types declare exclusive armor/shield occupancy independently of catalog
kind or record ID. Other worn items coexist. Equipping a replacement requires
an explicit client edit of the occupied slot; the Engine rejects conflicting
equipment and never moves stored items itself. Capacity includes all existing
attuned instances, including carried/stored items, and uses the final class,
item and authorized DM limit. Duplicate attunement has its own rejection.

Equipment and custom-item eligibility evaluate the requested state, including
equipped/attuned grant conditions. Item grants outside the
[allowlist](#item-grants) make equipping or attuning that item report
`mechanics`. Attunement prerequisites are checked without
the candidate's own attunement effects or attunement-conditioned grants and
waivers. Independent active grants can qualify it. A lost prerequisite blocks
saving until explicitly repaired; evaluation never silently unattunes an item.
Unknown predicates still need an exact authorized waiver. This does not add
class/spellcaster predicate vocabulary, rest timing, distance or death tracking.

## Play commands

Commands include damage, healing, direct HP, temporary HP, short/long rests,
recorded hit-die spending, declared feature activation, spell/grant selections,
casting, rituals, copying, level-up spell replacement, keeping or ending
concentration and the hand operations above. Each command validates
its own fields and uses the same evaluation before and after applying it.
An invalid character must be repaired in Build before dependent play actions.

Most commands need a finished character (`ready`). `set-hp`, `set-temporary-hp`
and `select-spell` for `preparedSpells` also work on a legal unfinished one
(service 6.2.0), as the hand operations do, because they are set while a
character is being built. Hit points still need the choices a maximum is
calculated from.

Damage/healing clamp to known bounds; direct invalid HP is rejected. Every
calculated evaluation lowers `inputs.play.hp` to the effective maximum when the
maximum has dropped below it (a raised maximum never heals); an unfinished
build keeps the saved value. Hit dice
require the actual recorded result and a unique roll ID. Resources store spent
uses; the projection exposes capacity, spent and remaining. Spell and pact slot
resources (`kind: "slot"`) also give their spell `level`. Ending an activation
replaces its state map, so removed keys cannot survive as merged old values.
Long rests clear active features through the common rest interpreter.
Rests also restore the uses of owned items that are not equipped, which stay
listed with `active: false`.

Item spells (granted spells whose `source.type` is `item`) never use spell
slots. `spellOptions.granted[].slots` lists only the item's own resource, and
`""` for at-will spells and cantrips; `cast-granted-spell` refuses anything
else. While the item's casting ability is still to be picked, the spell lists
no cast options and cannot be cast.

An activation's `resource` is a resource key, or `{key, cost}` when turning it
on spends more than one use; turning it on fails when fewer than `cost` uses
remain. An activation with `extends` (an activation ID or a list of them) has
no toggle of its own: its modifiers apply while one of those activations is
on, from its feature's level and any `minLevel`, such as a subclass feature
that adds to Rage. An activation with `while` (an activation ID or a list of
them) keeps its own toggle and `exclusiveGroup`, for an option chosen each time
another feature is used, such as a Rage aspect. Its modifiers apply, and the
projection reports it `active`, only while one of those activations is also
on; ending that activation keeps the option's toggle, so the same choice
applies again when it is turned back on. An activation with `perWeapon: true`
affects one weapon the character holds (Sacred Weapon): the projection lists one
toggle for each held weapon its modifiers `match`, keyed `<key>#<item instance>`
and named after the weapon, and turning one on ends the others. It stays on
while that weapon is carried. With no such weapon held it lists one unavailable
toggle.

Copying requires a unique acquisition ID and the profile's GP cost. An optional
owned scroll must explicitly name the spell, and one instance is consumed in
the same detached change. Acquisitions retain cost, character level, time and
scroll identity. Re-evaluation never recreates consumed inventory. A source's
`spellcasting.levelReplacements` grants a bounded number of known-spell
replacements at each class level after first level. Recorded replacements
consume that level's allowance and remain in the ledger across rests.

## Effects, sources and authority

DM and versioned item effects share the typed target/mode vocabulary. Supported
targets are ability score/cap, AC, saving throw, initiative, movement, maximum
HP, attunement capacity, the proficiency bonus, sense range, resource capacity, proficiency, and spell
attack bonus and spell save DC (`spellAttack`, `spellSaveDC`). A spell target's
`key` is a class ID for that class's spells only, or absent for every
spellcasting class; its explanation terms land on each matching
`spellcasting.perClass.<n>` value.
Conditions are always/equipped/attuned with optional effective level and expiry.
An `add` effect on an ability score may have a `limit`: it raises the score to at
most that and never lowers a higher one ("increases by 2, to a maximum of 20").
Conflicting absolute replacements, impossible bounds and unknown resources
block activation. Inventory IDs identify individual items. Duplicate magic-item
properties are suppressed deterministically and explained; the profile can
also prohibit attuning multiple copies of the same item definition.

An equipped/attuned magic item applies what its record declares: typed
effects, [item grants](#item-grants), a
[weapon or armor bonus](#magic-weapons-and-armor) and a
[spellcasting focus](#spellcasting-foci). `characterMechanics` says how much of
the item that is: `"complete"` for all of it, `"narrative"` for an item that
changes no numbers (and may declare none of them). Without either, the rest is
only in the item's text; `item-mechanics:<instance>` notes that as information,
unless a DM adjustment is linked to the item, and never blocks play.
Reusable homebrew belongs in a compatible versioned source package.

The engine evaluates grant facts but cannot authenticate their origin. The
coordinator must verify editor/DM roles, stamp grant authority, review imports,
and commit the exact accepted result atomically. Engine output
never grants persistence authority to a browser.

The public `character.AcquisitionOwner` helper owns acquisition-key encoding.
`character.RemapGrantReferences` accepts an explicit old-to-new DM grant ID map
and returns detached inputs for a coordinator's reviewed import. It follows
nested acquisition owners in choices, spells, casting abilities, spent counters,
activations, roll resource references, item links, resource-capacity effects and
waivers. Renaming is simultaneous; empty/reused target IDs, reference collisions,
invalid encoding and excessive nesting are rejected. It does not rename grants,
stamp authority, recalculate values, reset counters or rewrite authored text.
The coordinator remains responsible for new grant identities and provenance.

Evidence identifies each contributing record, book, content hash, bounded
summary, mechanical facts, package ID, archive generation hash and content
revision. The sheet additionally retains the engine's package version/hash.
Missing sources cannot retroactively alter this saved evidence. Current rule
links remain subject to current source and viewer access. Statistic explanations
reference records read by the calculation. Learned/prepared spell records are
also retained for offline reading, without multiplying their references across
unrelated statistics; a spell actually read by a calculated grant remains a
calculation source. Ability increases, training, class spell statistics and resource
capacities/remaining uses link to their relevant granting sources, including
acquisition-owned grants, matching hit-die classes and shared/Pact slot owners.
The full evidence, hashes and calculation terms remain retained once; narrative
features do not multiply those per-statistic source lists. Typed item/DM effect
terms retain their own source or authorization identity. An item grant source
is keyed by its inventory instance, so explanations and evidence name its
record through `source.ref`.

### Item grants

A `magic-item` record may declare `grants`, a closed subset of the
feature grant vocabulary for what fixed numbers cannot express. The object is
read all or nothing: any other field, key or malformed entry makes the item
grant nothing and, while it is equipped or attuned, raises the
`item-effects:<instance>` blocker ("This item declares an unsupported effect;
its source needs correction."). Every list holds at most 20 entries. Local IDs
and keys are kebab-case (`^[a-z0-9]+(-[a-z0-9]+)*$`, at most 100 characters)
and distinct within their list.

| Field | Accepted entries |
| --- | --- |
| `advantages` | `{on, mode?, abilities?, skills?, when?}`; `on` is `save`, `check`, `attack`, `initiative`, `concentration` or `deathSave`, `mode` is `advantage` or `disadvantage`, `when` at most 200 characters |
| `castingAbility` | `{fixed: <ability>}` or `{id, choose: [<abilities>]}` |
| `resources` | `{key, name?, fixed, recharge?}`; `fixed` is 1–100 and `recharge` `short` or `long` (Long Rest when omitted), or a list of at most two `{on, amount}`: `on` is `short`, `long`, `shortOrLong` or `dawn` and `amount` is `"full"`, 1–100 or `{roll: "1d6+1"}`; an empty list never recharges |
| `spells` | `{ids, resource?, atWill?, castAtLevel?, saveDC?}`, or one choice `{id, choose, spellLevel?, maxSpellLevel?, from?, resource?, atWill?}` with `choose` 1–10 and at least one numeric level bound (0–9); `from` takes `class`, `school`, `ids`, `castingTime` and `ritual` |
| `activations` | `{id, name?, condition?, modifiers?}`; modifier targets are `advantage` (the advantage keys), `sense` `{key, value}`, `senseBonus` `{key, add}`, `flySpeed`, `swimSpeed`, `climbSpeed` or `burrowSpeed` `{value}`, and `resistance`, `conditionImmunity` or `damageImmunity` `{value}` |
| `resistances`, `damageImmunities`, `conditionImmunities`, `languages` | IDs |
| `speeds` | `fly`, `swim`, `climb` or `burrow`, each 1–1000 or `"speed"` |
| `senses`, `senseBonuses` | sense IDs, each 1–1000; a bonus extends the sense or grants it |
| `acBonuses` | `{add, requires?}`; `add` is 1–10 and `requires` takes `noArmor`, `noShield`, `armorTypes` and `notArmorTypes` |
| `acFormulas` | `{id, name, base, addAbilities?, requires?}`, an Armor Class without armor; `base` is 1–30 |
| `conditions` | `{id, name, summary?}`; `summary` at most 2,000 characters |

Uses that return at dawn stay as they are through every rest: the calculation
knows no days, so the players add what the item says, rolling its dice.
`castAtLevel` (1–9) is the level the item casts the spell at, when not the
spell's own, and `saveDC` (1–30) the item's own save DC. A wand that casts one
spell at several levels lists it once for each, and each is a granted spell of
its own with the key `item:<instance>:<spell>@<level>`.

A spell's `resource` is one of the item's own resource keys, or `{key, cost}`
with `cost` 1–100. A leveled spell needs `resource` or `atWill: true`. A
choice bounded to level 0 needs neither, and nor do fixed `ids` that the
Engine reads as cantrips; it cannot judge a spell missing from the rules data.
Spell `free`, `alwaysPrepared`, `classId`, `maxSpellLevel: "class"` and
`levelReplacements`, and activation `extends`, `while`, `exclusiveGroup`,
`perWeapon`, `resource`, `restrictions` and `minLevel`, are refused: they match across
sources or spend spell slots. For the same reason an item's toggle never
satisfies another source's `extends` or `while`.

An item is active while it is equipped, has a positive quantity, is not
suspended from a hand, is attuned if its record requires attunement, and is
the first such copy of its record by instance ID. The same rule decides its
typed effects. An active item with grants becomes a grant source
`{type: "item", id: <instance>, name: <item name>, ref: {kind: "magic-item", id}}`
after the class, species, background and feat sources, at the character's
total level. Only its allowlisted grants are read, never other record fields
such as raw `activations`, `acFormulas` or `classId`. Everything it owns is
keyed `item:<instance>:<local key>`: resources in `resourceUses`, toggles in
`activeFeatures`, spell choices in `grantChoices`, casting abilities in
`castingAbilities` and granted spell keys.

An owned item that is not active keeps only its resources. Their rows carry
`active: false`, so spent uses never block the sheet and rests still restore
them. Its saved picks, casting ability and toggle state stay as they are and
are not checked until it is active again; such state for an instance that is
no longer owned still needs repair. Item spell and casting-ability picks are
ordinary Builder steps whose guidance issues carry `severity: "warning"`, so
they become warnings rather than blockers and equipping an item never stops
play. Item spells never qualify for attunement prerequisites.

`sheet.activeItems` lists every active magic item as `{itemId, name, ref}` in
inventory order, whatever its `characterMechanics`, so a sheet can show its
text without re-deriving the active rule. Older Engines ignore `grants`: such
items stay valid but have no effect.

### Kinds of one item and its wearer

A `magic-item` record that describes several kinds of one item lists them in
`variants`; `byWearer` holds what only some species gain from it.

```jsonc
"variants": [   // 2 to 50, distinct kebab-case IDs
  { "id": "hill", "name": "Hill Giant",
    "characterEffects": [{ "target": "abilityScore", "key": "STR", "mode": "minimum", "value": 21 }] },
  { "id": "storm", "name": "Storm Giant", "characterEffects": [] } ],
"byWearer": [   // each with species or notSpecies, a list of species IDs
  { "notSpecies": ["dwarf"], "grants": { "senses": { "darkvision": 60 } } } ]
```

Each part may declare `characterEffects` and `grants`, which join the record's
own: lists of one grant are joined, distances merged. An inventory instance
picks its kind as `inputs.play.inventory[].variantId` from
`guidance.equipment[<instance>].variants` (`{id, label}`, in record order).
While the item is equipped or attuned, a missing pick is the warning
`item-variant:<instance>` and only the record's own effects apply; a pick the
record does not offer is a blocker with the same ID. Copies of different kinds
are different items for stacking and for attuning more than one copy. Without a
species yet, no `byWearer` part applies. Both fields are read all or nothing
and raise the `item-effects:<instance>` blocker when malformed.

### Magic weapons and armor

A `magic-item` record may declare `baseItem`, the weapon or armor it is:

```jsonc
"baseItem": {
  "kind": "weapon",                     // "weapon", "armor" or "ammunition"
  "categories": ["simple", "martial"],  // or "ids": ["longsword"]
  "bonus": [1, 2, 3],                   // optional: one number, or a list to pick from
  "changes": {                          // optional, weapons: what differs from the base
    "damageType": "radiant", "addProperties": ["finesse"],
    "thrownRange": { "normal": 20, "long": 60 }
  },
  "extraDamage": [                      // optional, weapons: damage every hit adds
    { "damage": "1d8", "damageType": "radiant", "when": "against Undead" }
  ]
}
```

The base records are either the listed `ids` (at most 50, distinct) or every
record of the kind that matches all the given filters: weapon `categories`
(`simple`, `martial`), `ranges` (`melee`, `ranged`) and `properties` (the
weapon has every one), armor `armorTypes` (`light`, `medium`, `heavy`,
`shield`), and `except` (IDs left out). `ids` take no filters; neither means
any record of the kind. Armor matches only with one of those armor types.
Records come from every provider, so a homebrew item may name the
Compendium's `longsword`. `bonus` is a whole number from 1 to 10, or a list
of distinct ones; on a weapon it adds to attack and damage rolls, on armor or
a shield to Armor Class. `extraDamage` lists 1 to 10 entries of dice or a flat
number; without `damageType` it is the weapon's, and `when` (at most 200
characters) says in words on which hits it counts. The object is read all or nothing: any other key,
value or a filter of the wrong kind makes the item no weapon or armor and,
while it is equipped or attuned, raises the `item-effects:<instance>`
blocker.

An inventory instance picks its base and bonus when the record offers
several: `inputs.play.inventory[].baseItemId` and `bonus`. A single option
needs no pick. `guidance.equipment[<instance>]` lists the options as
`baseItems` (`{id, label}`, by name) and `bonuses` whenever the record
declares `baseItem`. While the item is equipped or attuned, a missing pick
is the warning `item-base:<instance>` or `item-bonus:<instance>` (as is a
base no loaded record matches), and the item has no base, or no bonus, until
it is picked; a pick the record does not offer, or a pick on an item without
`baseItem`, is a blocker with the same ID. Picks on an item that is not in
use are not checked.

Magic ammunition has `"kind": "ammunition"`, with `ids` or `except`, `bonus`
and `extraDamage` only. Its base records are the `gear` records that declare an
`ammunitionType`, such as `"Arrow"`, and it is in use, so its picks are checked,
while it is carried as well as equipped. A weapon with the `ammunition` property
and the same `ammunitionType` lists every stack at hand, plain or magic, as
`ammunition` in its attack row: `{itemId, name, quantity, attackBonus, damage,
extraDamage?}`. These are the totals of an attack with that stack, the weapon's
own extra damage included; the row's own numbers stay those of plain
ammunition. Stored stacks are left out, and so is magic ammunition until its
type is known. The Engine does not spend ammunition.

Once its base is known, the instance is that record for its slot, hands and
grips, attack row (proficiency, mastery, reach, range and the versatile die
come from the base, `ref` is the base ID and `name` the item's), Armor Class
(the body armor's formula and restrictions or the shield's `acBonus`) and
every armor requirement. Its weight is its own, else its record's, else the
base's; its body placements are its record's, else the base's. Any magic item
may declare `baseItem`, including a narrative one or one with linked DM
adjudication, because it says what the item is. A narrative item that declares
a `bonus` raises the narrative blocker. The bonus, changes and extra damage
apply while the item is equipped (or ready, for a weapon), not suspended, and
attuned when its record requires it. Copies of one record each keep their own bonus; `sheet.activeItems` still names only
the first. A weapon's bonus is an entry in its row's `modifiers`, its extra damage is the row's `extraDamage` (never part of
`damage`), its changes are in the row's own fields, and an
armor's or shield's an applied row in `ac.bonuses`, both with the source
`{type: "item", id: <instance>, name, ref: {kind: "magic-item", id}}`.
Records without `baseItem`, including magic items that declare `armorType`
themselves, keep their own fields.

### Spellcasting foci

A `magic-item` record may declare `spellcastingFocus`: its magic bonus also
raises spell attack rolls, spell save DCs or both.

```jsonc
"spellcastingFocus": {
  "appliesTo": ["spellAttack", "spellSaveDC"], // one or both, each once
  "classes": ["warlock"],                      // optional: only these classes' spells
  "bonus": [1, 2, 3]                           // only without baseItem
}
```

The bonus comes from exactly one place. A record that declares `baseItem`
shares its `baseItem.bonus`, which it must declare, so a staff that is both a
+2 quarterstaff and a +2 focus has one pick; `spellcastingFocus.bonus` is then
refused. Any other focus declares its own `bonus`, read like `baseItem.bonus`
(a whole number from 1 to 10, or a list of distinct ones). `classes` are 1 to
50 distinct class IDs; without them every spellcasting class gains. The object
is read all or nothing, with its `baseItem`: any other key or value raises the
`item-effects:<instance>` blocker while the item is equipped or attuned, and a
narrative item that declares one raises the narrative blocker.

The instance's bonus is picked as for a magic weapon or armor
(`inputs.play.inventory[].bonus`, offered as `guidance.equipment[<instance>].bonuses`,
with the same `item-bonus:<instance>` warning and blocker); a `baseItemId` on a
focus without `baseItem` is the `item-base:<instance>` blocker. Once the bonus
is known, the item adds it as `add` effects: one per listed target,
keyed by each listed class or by none. They follow the item effect rules, so
they apply while the item is in effect (equipped, not suspended, attuned when
required, the first copy of its record) and their explanation terms name the
item on each matching `spellcasting.perClass.<n>` value. Older Engines ignore
`spellcastingFocus`: such items stay valid but raise no spells.

### Passive source bonuses

Selected grant sources share `hpPerLevel`, `hpBonus`, `speedBonus` and
`senses`. Fixed HP is added once after recorded level gains and Constitution;
speed sums source bonuses once before armor penalties and typed item/DM
effects. Sense grants use the greatest range before explicit adjustments.
A recalculation is detached and never heals or otherwise edits authored play.

`grants.acBonuses` adds to eligible AC formulas and shields. Its optional
`requires` takes the armor conditions below and `armorTypes`, which tests
equipped body armor, using the item's declared reference kind and armor type.
Shields alone do not satisfy it.
Unknown or malformed conditions remain inactive. The saved AC explanation
retains applied/inactive terms and source references; maximum HP retains
fixed-grant terms. See the provider's [field shapes](../../addon-dnd-5.5e-srd/data/SCHEMA.md).
Neither the Engine nor the sheet identifies these rules by feat or book ID.

### Class tables and conditional bonuses

A class's `tableColumns` are printed per-level values (Rage Damage, Martial
Arts, Sneak Attack); `sheet.classValues` lists each reached value as
`{classId, key, name, value}`. A subclass's own columns (a Superiority Die)
are read at its class's level and listed with `subclassId`.

`grants.saveDCs` entries (`name`, `abilities`) list the DCs features set for
their own effects in `sheet.saveDCs`: the ruleset's DC base plus the
proficiency bonus and the best named ability modifier (a Monk's Focus,
maneuvers, Cunning Strike). A class resource's parts add up: `perLevel`
(rounded down), the proficiency bonus, `abilityMod` (times `multiplier`),
`fixed` and `add`; an ability-based pool has at least `min`, 1 by default.
`grants.carryingSizeSteps` counts the character larger for carrying capacity
([Carrying](#carrying)). `grants.attunementLimit` raises the attunement limit
like a class's own, and
an active `spellSaveDC` modifier adds `add` to its own class's spell save DC. `weaponMastery.progression` raises the mastery
count at the listed class levels. `sheet.weaponMastery.slots` sums every
class's count, because each class's feature grants its own kinds, plus feat
`weaponMasterySlots`; `weaponMastery` choices from features and feats fill
`chosen`.

Special movement comes from a species' `speeds` (`fly`, `swim`, `climb`,
`burrow`), passive `grants.speeds` (the same keys, feet or `"speed"`) and active
`flySpeed`, `swimSpeed`, `climbSpeed` and `burrowSpeed` modifiers (`value`
feet or `"speed"`, optional `multiply`). `sheet.movement` lists each
contribution with its source; `"speed"` follows the final walking speed,
including item and DM effects. `sheet.flySpeed` is always reported and
`swimSpeed`, `climbSpeed` and `burrowSpeed` when granted, each the greatest
contribution. Condition speed restrictions apply to all of them.

`grants.advantages` entries, and active modifiers with `target: "advantage"`,
name a roll the character has Advantage on (or Disadvantage with
`mode: "disadvantage"`): `on` is `save`, `check`, `attack`, `initiative`,
`concentration` or `deathSave`, narrowed by `abilities` or `skills` and the
armor `requires` below. Worn armor with `stealthDisadvantage` adds a Stealth
check Disadvantage entry (source `{type: "armor"}`), and active conditions add
their declared `rolls` (source `{type: "condition"}`). An entry with a `when`
text (for example "against spells") is situational: it is listed but marks no
row. Every other entry marks the net result, because Advantage and Disadvantage
on the same roll cancel: save and skill rows get `advantage` or `disadvantage:
true`, a check marks `abilities.<A>.checkAdvantage` or `checkDisadvantage`
for the abilities it names (every ability when it names no ability or
skill, as Poisoned's Disadvantage on ability checks does), and the rest set `<roll>Advantage` or `<roll>Disadvantage`
(`attack`, `initiative`, `concentration`, `deathSave`); a cancelled roll is
unmarked. `sheet.advantages` lists every entry with its source and mode
(omitted for Advantage). An unscoped check or a Dexterity check also
affects Initiative, where it cancels an opposing Initiative entry. A check
limited to a skill never does. Net Advantage or Disadvantage on Perception
adds or subtracts 5 from both copies of Passive Perception. Situational
entries leave it unchanged. Rolls themselves are not resolved.

`grants.speedBonuses` entries add a number (`add`) or the granting class's
column (`column`) after worn-armor penalties. `requires` accepts `noArmor`,
`noShield` and `notArmorTypes`; anything else keeps the bonus inactive.
`sheet.speedBonuses` keeps every row with its applied/inactive status.

`grants.skillBonuses` and `grants.saveBonuses` add `add` (a number or
`"halfProficiency"`, rounded down) and/or `addAbility`, with an optional `min`.
`skills` or `abilities` narrow the scope; `notProficient: true` limits a skill
bonus to skills without proficiency. Applied bonuses appear as `bonuses` on the
skill or save row and in its explanation.

A feature's `grants.abilityScoreBonus` (`{assign, cap}`) becomes an ordinary
ability grant once the class reaches the feature's level.

`grants.hpPerClassLevel` adds that much maximum HP per level in the granting
class (a fixed-bonus row in the HP explanation). `grants.initiativeBonuses`
takes the skill/save bonus shape and is listed as `sheet.initiativeBonuses`.
`grants.senseBonuses` (`{darkvision: 60}`) extends a sense range after the
greatest granted range, or grants it when the character has none. An active
`senseBonus` modifier (`{key, add}`) does the same. Both apply before `sense`
minimums, so a toggle with `senseBonus` 30 and `sense` 60 gives 60 ft
Darkvision, or 30 ft more than an existing range.

A `skillProficiencyOrExpertise` choice (Keen Mind, Observant) grants
proficiency in the chosen skill, or Expertise when another source already
makes it proficient.

### Attacks

`sheet.weapons` lists one row per equipped or ready weapon, including a magic
item's [base weapon](#magic-weapons-and-armor), each with its inventory
`itemId` (and `grip` while it is held), plus an unarmed
strike when the ruleset declares `constants.unarmedStrike` (`{name, damage,
damageType}`; everyone is proficient). Each row names the `ability` used.
`grants.attackModifiers`, and activation modifiers with `target: "attack"`,
may offer an `ability` (used when higher), add `attackBonus` or `damageBonus`
(or `damageBonusColumn`), and offer a `damageDie` (or `damageDieColumn`) that
replaces the weapon's die when its average is higher. `match` is a list of
alternatives over `unarmed`, `range`, `category`, `property`,
`attackAbility` and `attack` (a feature attack's id); `requires` takes the
armor conditions above. `attackBonusAbility` adds that ability's modifier,
at least `min` (Sacred Weapon). Applied entries appear as `modifiers` on the
row and in its explanations.

An active modifier with `target: "weaponAbility"` lets proficient weapon
attacks use its `ability` when higher (Bladesong). It takes the same `match`
and `requires`; with `proficient: true` the matching weapons are proficient
while it is active (a Pact Weapon, applied to every matching weapon rather
than one bonded item).

`grants.attacks` declares weapons a feature creates, such as Psychic Blades or
an Armorer's armor weapons: `id`, `name`, `damage`, `damageType`, `range`,
`category`, `properties`, `rangeNormalLong`/`thrownRange`, `mastery` (with
`masteryActive` when it needs no Weapon Mastery choice) and an optional
`ability` it may use instead. They are proficient unless `proficient: false`
and appear in `sheet.weapons` with `featureAttack` and `source` in place of
`ref`. The lowest `grants.criticalRange` gives every attack row
`criticalRange` (Improved Critical).

When the ruleset declares `builder.languages` (`{known, choose, from}`), every
character knows the `known` languages and `plan.creationChoices` ends with the
choice `origin:languages` of `choose` more. Leaving it open is a warning, so a
character without them can still be played.

When the ruleset declares `constants.meleeReach` (`{base, reachBonus}`), melee
weapons and the unarmed strike give their `reach`, with `reachBonus` added for
the `reach` property. A ranged weapon's `rangeNormalLong` and a thrown weapon's
`thrownRange` become `range: {normal, long}`, with `thrown: true` for the
latter; a thrown melee weapon has both. The `weapons.<n>.reach` and
`weapons.<n>.range` explanations carry the ruleset's distance unit. Older
projections omit these fields.

## Currency worth

When the ruleset declares `constants.currency` (`{worthIn, coinValues}`, each
coin's value in one common unit), `sheet.currencyWorth` gives `{coin, value}`:
the authored `play.currency` total expressed in the `worthIn` coin, unrounded.
Coins without a value are left out and listed as inactive terms in the
`currencyWorth.value` explanation.

## Provider contract

The worker reaches `catalog`, `get` and `query` through host-issued
all-compatible handles. Exactly one complete rules profile is required across
the enabled providers. Duplicate (kind, ID) records are rejected. Names are
display values, and the character path resolves source records by ID only.
The worker loads the record kinds a character reads, including monsters for
feature choices that offer stat blocks.
Provider replacement or source-policy revision invalidates the evaluation
snapshot. Returned values are detached from provider caches.

The manifest and [service schema](../contracts/rules-engine.service.json) also
specify context, record queries and derivation. Public character evaluation has
no provider-free manually writable projection.

### Acquisition-owned spell grants

Repeatable feat spell selections, casting abilities, resource pools, bonus slots and activations use the same stable acquisition owner as Builder choices. A free-cast counter belongs to its source and, for a single selected spell, its granting choice. Replacing that spell does not refresh its spent allowance. Cast commands can spend only that grant's free counter or an eligible spell slot.

Returned descriptors provide `source.acquisition`. Choices, casting abilities, activations and spent counters are keyed by that owner; a saved key with no current owner is reported as unavailable rather than reassigned.

Item grants are owned by their inventory instance in the same way
(`item:<instance>:<local key>`), and their spells are cast only with the
item's own uses; see [Item grants](#item-grants).

Generic `choicePackages` resolve against each acquisition. Source `originFeatChoices` presets constrain the corresponding origin-granted feat choice; the Engine applies those defaults without rewriting the source record. Unknown conditional-repeat rules remain closed.

Class skill choices use starting proficiencies only for the initial class.
Every later class uses its declared multiclass skill pool; an absent pool
means no additional starting skills. Changing the ordered initial class
recomputes those choices without changing the source catalog.

### Multiclass progression and item prerequisites

Starting skills, equipment training and weapon-attack proficiency use the same
class-order decision. Later classes receive only `multiclassProficiencies`;
an absent reduced pool gives no starting training. Spell progression comes
from the record owning `spellcasting`. A subclass's ordinary feature table
cannot replace its class's spell limits. Pact Magic retains a separate pool
and does not count as a second Spellcasting class: one Spellcasting class
keeps its declared slot table; multiple use profile-owned fractions and slots.
Spell preparation limits always use each class's own level.

Feat prerequisites additionally accept `spellcastingFeature: true` (a class or
subclass Spellcasting or Pact Magic feature only), `feat`, `featCategory` and
`withoutFeatCategory` (earlier feats, from the sheet's `featIdentities`), and
`armorTraining` / `weaponTraining` (the sheet's armor and weapon training).

Item `attunementPrerequisites` accepts generic `classes` minimum-level maps
and `spellcaster: true`, including inside `all`/`any`. Intrinsic class spell
capacity, trait/feat cantrips and granted free spells qualify independently of
spent uses. Item-granted spells and unusable prepared-only grants do not.
Unknown predicates remain blocked for explicit DM adjudication. Losing a
prerequisite never silently unattunes an authored item; repair must be explicit.
