// Package character contains the serializable rules-engine character contract.
// It has no storage, UI, service discovery, or engine implementation dependency.
package character

import (
	"encoding/json"
	"errors"
)

const ContractVersion = "rules-character.v3"

// ResponseVersion is the contract version of an evaluation response.
const ResponseVersion = "rules-character-response.v3"

// MaxRequestBytes bounds an evaluate-character or character-play request.
// Callers check their payload against it before calling the engine.
const MaxRequestBytes = 180000

type Reference struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}
type Choice struct {
	ID    string          `json:"id"`
	Slot  int             `json:"slot"`
	Value json.RawMessage `json:"value"`
}
type Roll struct {
	Origin  string `json:"origin,omitempty"`
	ID      string `json:"id"`
	Ability string `json:"ability"`
	Dice    []int  `json:"dice"`
	Kept    []int  `json:"kept"`
}
type Level struct {
	ID        string `json:"id"`
	ClassID   string `json:"classId"`
	HitPoints *int   `json:"hitPoints,omitempty"`
}
type SpellDecisions struct {
	Cantrips         map[string][]string `json:"cantrips"`
	Spellbook        map[string][]string `json:"spellbook"`
	GrantChoices     map[string][]string `json:"grantChoices"`
	CastingAbilities map[string]string   `json:"castingAbilities"`
	Swaps            []SpellSwap         `json:"swaps"`
	Acquisitions     []SpellAcquisition  `json:"acquisitions"`
}
type SpellSwap struct {
	Origin     string `json:"origin,omitempty"`
	Level      int    `json:"level"`
	ClassLevel int    `json:"classLevel"`
	ClassID    string `json:"classId"`
	Out        string `json:"out"`
	In         string `json:"in"`
}
type SpellAcquisition struct {
	Origin   string  `json:"origin,omitempty"`
	ID       string  `json:"id"`
	ClassID  string  `json:"classId"`
	SpellID  string  `json:"spellId"`
	Level    int     `json:"level"`
	At       string  `json:"at"`
	CostGP   float64 `json:"costGp"`
	ScrollID string  `json:"scrollId,omitempty"`
}
type Build struct {
	Replacements []ClassReplacement `json:"replacements,omitempty"`
	Method       CreationMethod     `json:"method"`
	BaseScores   map[string]int     `json:"baseScores"`
	Rolls        []Roll             `json:"rolls"`
	Species      string             `json:"species"`
	Lineage      string             `json:"lineage"`
	Background   string             `json:"background"`
	Levels       []Level            `json:"levels"`
	Subclasses   map[string]string  `json:"subclasses"`
	Choices      []Choice           `json:"choices"`
	Spells       SpellDecisions     `json:"spells"`
}

// ClassReplacement records consumption of one source-owned class-level allowance.
// It survives retroactive Builder corrections; it is not a character snapshot.
type ClassReplacement struct {
	Origin     string          `json:"origin,omitempty"`
	Source     Reference       `json:"source"`
	ClassID    string          `json:"classId"`
	ClassLevel int             `json:"classLevel"`
	Kind       ReplacementKind `json:"kind"`
	Key        string          `json:"key"`
	Slot       int             `json:"slot"`
	Out        string          `json:"out"`
	In         string          `json:"in"`
}
type Item struct {
	ID            string     `json:"id"`
	ContainerID   string     `json:"containerId,omitempty"`
	BodyPlacement string     `json:"bodyPlacement,omitempty"`
	Reference     *Reference `json:"reference,omitempty"`
	SpellID       string     `json:"spellId,omitempty"`
	Name          string     `json:"name"`
	Quantity      int        `json:"quantity"`
	Location      string     `json:"location"`
	Attuned       bool       `json:"attuned"`
	Acquisition   string     `json:"acquisition"`
	GrantID       string     `json:"grantId,omitempty"`
	Notes         string     `json:"notes"`
	// WeightLb is an authored weight for one unit, used instead of the rules
	// record's weight (custom items, or items whose weight the rules omit).
	WeightLb *float64 `json:"weightLb,omitempty"`
	// BaseItemID and Bonus are the owner's picks for a magic weapon, armor or
	// spellcasting focus whose record offers several base records or bonuses.
	BaseItemID string `json:"baseItemId,omitempty"`
	Bonus      int    `json:"bonus,omitempty"`
	// VariantID is the owner's pick of the record's variants, such as the
	// giant of a Belt of Giant Strength.
	VariantID string `json:"variantId,omitempty"`
}
type Container struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// ItemID is the inventory item that is this container, such as a
	// Backpack; its rules record sets the capacity.
	ItemID string `json:"itemId,omitempty"`
}
type Play struct {
	Conditions     []Condition         `json:"conditions,omitempty"`
	Hands          *Hands              `json:"hands,omitempty"`
	Inspiration    *bool               `json:"inspiration,omitempty"`
	QuickUse       []string            `json:"quickUse,omitempty"`
	Containers     []Container         `json:"containers,omitempty"`
	Concentration  *Concentration      `json:"concentration,omitempty"`
	CoinWeight     *bool               `json:"coinWeight,omitempty"` // false leaves coins out of carried weight
	Rolls          []PlayRoll          `json:"rolls"`
	HP             int                 `json:"hp"`
	TemporaryHP    int                 `json:"temporaryHp"`
	Inventory      []Item              `json:"inventory"`
	Currency       map[string]float64  `json:"currency"`
	ResourceUses   map[string]int      `json:"resourceUses"`
	ActiveFeatures map[string]bool     `json:"activeFeatures"`
	PreparedSpells map[string][]string `json:"preparedSpells"`
	AsOf           string              `json:"asOf"`
}

// Concentration is the spell the character concentrates on. SaveDC is the
// pending save after damage; zero means no save is waiting.
type Concentration struct {
	Ref    string `json:"ref"`
	SaveDC int    `json:"saveDC,omitempty"`
}

type Condition struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
}

type Hands struct {
	Main         string         `json:"main"`
	Off          string         `json:"off"`
	Grip         Grip           `json:"grip"`
	SuspendedOff *SuspendedHand `json:"suspendedOff,omitempty"`
}

// SuspendedHand binds restoration to the exact instance left carried by the
// grip command. Subsequent moves, consumption or edits never get overwritten.
type SuspendedHand struct {
	ItemID             string `json:"itemId"`
	ExpectedItemSHA256 string `json:"expectedItemSha256"`
	BodyPlacement      string `json:"bodyPlacement,omitempty"`
}
type PlayRoll struct {
	Origin   string `json:"origin,omitempty"`
	ID       string `json:"id"`
	Resource string `json:"resource"`
	Die      int    `json:"die"`
	Result   int    `json:"result"`
	At       string `json:"at"`
}
type Effect struct {
	Target EffectTarget `json:"target"`
	Key    string       `json:"key,omitempty"`
	Mode   EffectMode   `json:"mode"`
	Value  int          `json:"value"`
	// Limit bounds an addition to an ability score: it raises the score to at
	// most this value and never lowers a higher one.
	Limit int `json:"limit,omitempty"`
}
type Grant struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Reason         string         `json:"reason"`
	ActorID        string         `json:"actorId"`
	GrantedAt      string         `json:"grantedAt"`
	Active         bool           `json:"active"`
	EffectiveLevel int            `json:"effectiveLevel"`
	ExpiresAt      string         `json:"expiresAt,omitempty"`
	ItemID         string         `json:"itemId,omitempty"`
	Condition      GrantCondition `json:"condition"`
	Feat           *Reference     `json:"feat,omitempty"`
	Effects        []Effect       `json:"effects"`
	Waivers        []string       `json:"waivers"`
}
type Inputs struct {
	Build  Build   `json:"build"`
	Play   Play    `json:"play"`
	Grants []Grant `json:"grants"`
}

// Issue is a problem with the character's inputs. Issue, Term and Explanation
// texts are English. A text the Engine words itself also carries its key in
// the Engine's message catalog (the English wording with {0}-style
// placeholders, as in Text) and the placeholder values, so a client can show
// it in the reader's language. Record names and other data the Engine repeats
// have no key.
type Issue struct {
	ID          string        `json:"id"`
	Target      string        `json:"target"`
	Message     string        `json:"message"`
	MessageKey  string        `json:"messageKey,omitempty"`
	MessageArgs []string      `json:"messageArgs,omitempty"`
	Severity    IssueSeverity `json:"severity"`
	Reference   *Reference    `json:"reference,omitempty"`
}
type Term struct {
	Label     string     `json:"label"`
	LabelKey  string     `json:"labelKey,omitempty"`
	LabelArgs []string   `json:"labelArgs,omitempty"`
	Value     any        `json:"value"`
	Source    *Reference `json:"source,omitempty"`
	GrantID   string     `json:"grantId,omitempty"`
	Status    string     `json:"status,omitempty"`
}
type Explanation struct {
	Label       string      `json:"label"`
	LabelKey    string      `json:"labelKey,omitempty"`
	LabelArgs   []string    `json:"labelArgs,omitempty"`
	Formula     string      `json:"formula"`
	FormulaKey  string      `json:"formulaKey,omitempty"`
	FormulaArgs []string    `json:"formulaArgs,omitempty"`
	Value       any         `json:"value"`
	Unit        string      `json:"unit,omitempty"`
	Minimum     *int        `json:"minimum,omitempty"`
	Maximum     *int        `json:"maximum,omitempty"`
	Terms       []Term      `json:"terms"`
	Sources     []Reference `json:"sources"`
}
type Evidence struct {
	Reference         Reference   `json:"reference"`
	Name              string      `json:"name"`
	Book              string      `json:"book,omitempty"`
	Hash              string      `json:"hash"`
	Summary           string      `json:"summary"`
	Facts             RecordFacts `json:"facts"`
	PackageID         string      `json:"packageId,omitempty"`
	PackageGeneration string      `json:"packageGeneration,omitempty"`
	ContentRevision   string      `json:"contentRevision,omitempty"`
}
type Result struct {
	ContractVersion string                 `json:"contractVersion"`
	Inputs          Inputs                 `json:"inputs"`
	Sheet           Sheet                  `json:"sheet"`
	Guidance        Guidance               `json:"guidance"`
	Plan            Plan                   `json:"plan"`
	SpellOptions    SpellOptions           `json:"spellOptions"`
	Explanations    map[string]Explanation `json:"explanations"`
	Evidence        []Evidence             `json:"evidence"`
	Issues          []Issue                `json:"issues"`
	Ready           bool                   `json:"ready"`
}

// RecordFacts are a rules record's fields without its prose: the provider's
// data the evaluation read, kept for offline reading.
type RecordFacts json.RawMessage

func (facts RecordFacts) MarshalJSON() ([]byte, error) {
	if len(facts) == 0 {
		return []byte("{}"), nil
	}
	return facts, nil
}

func (facts *RecordFacts) UnmarshalJSON(body []byte) error {
	if len(body) == 0 || body[0] != '{' {
		return errors.New("record facts must be an object")
	}
	*facts = append((*facts)[:0], body...)
	return nil
}

func (RecordFacts) JSONSchema() map[string]any { return map[string]any{"type": "object"} }
func (RecordFacts) TypeScriptType() string     { return "Record<string, unknown>" }

func Blank() Inputs {
	return Inputs{Build: Build{Method: MethodPointBuy, BaseScores: map[string]int{}, Rolls: []Roll{}, Levels: []Level{}, Subclasses: map[string]string{}, Choices: []Choice{}, Spells: SpellDecisions{Cantrips: map[string][]string{}, Spellbook: map[string][]string{}, GrantChoices: map[string][]string{}, CastingAbilities: map[string]string{}, Swaps: []SpellSwap{}, Acquisitions: []SpellAcquisition{}}}, Play: Play{Rolls: []PlayRoll{}, Inventory: []Item{}, Currency: map[string]float64{}, ResourceUses: map[string]int{}, ActiveFeatures: map[string]bool{}, PreparedSpells: map[string][]string{}}, Grants: []Grant{}}
}
