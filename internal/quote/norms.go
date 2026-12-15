package quote

import (
	"fmt"
	"sort"
	"strings"
)

// A norm is one of the numbers that turns a measurement into a quantity: how
// many kilogrammes of adhesive go into a square metre of tiling, how many
// square metres a litre of paint covers, how much is cut to waste.
//
// This tool ships none of them as fact, and that is deliberate.
//
// Coverage, consumption and wastage are properties of a product and of a
// crew. The litres-per-square-metre figure for a paint is on that paint's own
// data sheet and differs between two tins on the same shelf; the wastage on a
// tile run depends on the tile size, the room shape and who is cutting. A
// figure invented here would look authoritative, be wrong, and silently
// under-quote the job — and the contractor, not this tool, would eat the
// difference.
//
// So the tool ships the SHAPE of the norms file: every figure the shipped work
// packages need, by name, with its units and the question it answers, and with
// no value in it. The contractor fills it in from their own product data
// sheets, their own measured wastage, and whatever schedule of rates their
// market uses — in India, the method of measurement in IS 1200 and a current
// state or CPWD schedule of rates are where quantity surveyors start; in the
// Philippines, the DPWH schedules and the supplier's own data. This tool
// quotes no figure from any of them.
//
// A norm with no value does not price as zero. The engine refuses the line and
// says which figure is missing.

// NormKind is how a norm is applied to a base measurement.
type NormKind string

const (
	// NormRate multiplies: this much of the item per one unit of the base.
	// "0.6 bags of cement per square metre of plaster."
	NormRate NormKind = "rate"
	// NormCoverage divides: one unit of the item covers this much of the
	// base. "Ten square metres per litre, per coat."
	NormCoverage NormKind = "coverage"
	// NormWastage is a fraction added to a net quantity. "0.08 — eight per
	// cent cut to waste."
	NormWastage NormKind = "wastage"
)

// Label names the kind for the interface.
func (k NormKind) Label() string {
	switch k {
	case NormRate:
		return "per base unit"
	case NormCoverage:
		return "base units covered per unit of material"
	case NormWastage:
		return "fraction added for wastage"
	}
	return string(k)
}

// Norm is one figure in the contractor's norms file.
type Norm struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Kind  NormKind `json:"kind"`
	// Value is zero until the contractor sets it. Zero is not a norm: it means
	// the figure has not been given, and the engine says so instead of pricing
	// a line at nothing.
	Value Factor `json:"value"`
	// ItemUnit is the unit of the thing being consumed (the numerator), and
	// BaseUnit the unit the measurement must be in (the denominator). Both are
	// blank for a wastage fraction, which is dimensionless.
	ItemUnit Unit `json:"itemUnit"`
	BaseUnit Unit `json:"baseUnit"`
	// Question is what the contractor is being asked, in their own terms.
	Question string `json:"question"`
	// Source is where the figure came from, in the contractor's words: a
	// product data sheet with its revision, a schedule of rates with its year,
	// or "measured on our own last three jobs". It is required before a norm
	// can be marked verified.
	Source string `json:"source"`
	// Verified is the contractor's confirmation that this figure is theirs and
	// is current. Until every norm a quotation uses is verified, the quotation
	// is stamped DRAFT and will not issue.
	Verified bool `json:"verified"`
	// SetOn is the date the contractor last changed the value, in their own
	// words or as a date; the tool does not interpret it.
	SetOn string `json:"setOn"`
}

// Set reports whether the figure has been given a value at all.
func (n Norm) Set() bool { return n.Value > 0 }

// Validate checks one norm before it is saved.
func (n Norm) Validate() error {
	if strings.TrimSpace(n.Key) == "" {
		return fmt.Errorf("a norm needs a key")
	}
	if len(n.Key) > MaxTextLen || len(n.Label) > MaxTextLen || len(n.Source) > MaxTextLen ||
		len(n.Question) > MaxTextLen || len(n.SetOn) > MaxTextLen {
		return fmt.Errorf("norm %q has a field longer than %d characters", n.Key, MaxTextLen)
	}
	switch n.Kind {
	case NormRate, NormCoverage, NormWastage:
	default:
		return fmt.Errorf("norm %q has kind %q, which is not rate, coverage or wastage", n.Key, n.Kind)
	}
	if n.Value < 0 || n.Value > MaxFactor {
		return fmt.Errorf("norm %q has a value outside this tool's range", n.Key)
	}
	if n.Kind == NormWastage {
		if n.Value > Factor(FactorScale) {
			return fmt.Errorf("norm %q is a wastage fraction of %s, which is over 100 per cent; enter 0.08 for eight per cent",
				n.Key, n.Value.Trimmed())
		}
	} else {
		if !n.ItemUnit.Known() {
			return fmt.Errorf("norm %q needs the unit of the material or labour it measures", n.Key)
		}
		if !n.BaseUnit.Known() {
			return fmt.Errorf("norm %q needs the unit of the measurement it is applied to", n.Key)
		}
	}
	if n.Verified {
		if strings.TrimSpace(n.Source) == "" {
			return fmt.Errorf("norm %q cannot be marked verified without saying where the figure came from", n.Key)
		}
		if !n.Set() {
			return fmt.Errorf("norm %q cannot be marked verified while it has no value", n.Key)
		}
	}
	return nil
}

// NormSet is the contractor's norms file.
type NormSet struct {
	Norms map[string]Norm `json:"norms"`
}

// NewNormSet builds the norms file the shipped work packages need: every key,
// with its units and the question it answers, and no values at all.
func NewNormSet() NormSet {
	set := NormSet{Norms: map[string]Norm{}}
	for _, norm := range requiredNorms() {
		set.Norms[norm.Key] = norm
	}
	return set
}

// Normalise fills in the keys a newer version of the tool has added, without
// touching any figure the contractor has already set.
func (s *NormSet) Normalise() {
	if s.Norms == nil {
		s.Norms = map[string]Norm{}
	}
	for _, norm := range requiredNorms() {
		existing, ok := s.Norms[norm.Key]
		if !ok {
			s.Norms[norm.Key] = norm
			continue
		}
		// The contractor owns the value, the source and the confirmation. The
		// tool owns the question and the units, which belong to the package.
		existing.Key = norm.Key
		existing.Kind = norm.Kind
		existing.ItemUnit = norm.ItemUnit
		existing.BaseUnit = norm.BaseUnit
		existing.Question = norm.Question
		if strings.TrimSpace(existing.Label) == "" {
			existing.Label = norm.Label
		}
		if existing.Verified && (strings.TrimSpace(existing.Source) == "" || !existing.Set()) {
			existing.Verified = false
		}
		s.Norms[norm.Key] = existing
	}
}

// Get returns one norm.
func (s NormSet) Get(key string) (Norm, bool) {
	norm, ok := s.Norms[key]
	return norm, ok
}

// Put saves one norm, keeping the question and units the package defines.
func (s *NormSet) Put(norm Norm) error {
	if s.Norms == nil {
		s.Norms = map[string]Norm{}
	}
	if existing, ok := s.Norms[norm.Key]; ok {
		norm.Kind = existing.Kind
		norm.ItemUnit = existing.ItemUnit
		norm.BaseUnit = existing.BaseUnit
		norm.Question = existing.Question
		if strings.TrimSpace(norm.Label) == "" {
			norm.Label = existing.Label
		}
	}
	if err := norm.Validate(); err != nil {
		return err
	}
	s.Norms[norm.Key] = norm
	return nil
}

// Sorted lists the norms by key, for the interface and the exports.
func (s NormSet) Sorted() []Norm {
	out := make([]Norm, 0, len(s.Norms))
	for _, norm := range s.Norms {
		out = append(out, norm)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// ClearValues empties every figure, leaving the questions. It is what the
// contractor presses after trying the demonstration figures, so none of them
// can survive into a real quotation.
func (s *NormSet) ClearValues() {
	for key, norm := range s.Norms {
		norm.Value = 0
		norm.Source = ""
		norm.Verified = false
		norm.SetOn = ""
		s.Norms[key] = norm
	}
}

// DemoSource is stamped on every figure the demonstration set loads. It is
// deliberately not a source: the figures exist so the engine can be seen
// working on the worked example, and nothing in this tool treats them as
// verified.
const DemoSource = "DEMONSTRATION FIGURE — made up for this tool's worked example. It is not a published norm, " +
	"not a measured figure, and not safe to quote from. Replace it with the figure from your own product data sheet or your own measured wastage."

// LoadDemoValues puts a plainly-marked illustrative figure against every norm
// so the expansion engine can be seen working end to end. Every one is left
// unverified, so a quotation built on them stays stamped DRAFT and will not
// issue until the contractor has replaced each figure with their own.
func (s *NormSet) LoadDemoValues() {
	for key, value := range demoValues {
		norm, ok := s.Norms[key]
		if !ok {
			continue
		}
		norm.Value = value
		norm.Source = DemoSource
		norm.Verified = false
		norm.SetOn = "demonstration"
		s.Norms[key] = norm
	}
}

// demoValues are round, obviously illustrative numbers. They are listed here,
// in one place, apart from the norms themselves, so that nothing can read them
// as the tool's own answer to the question each norm asks.
var demoValues = map[string]Factor{
	"tile.wastage":               80_000,     // 0.08
	"adhesive.per.area":          4_000_000,  // 4 per sqm
	"grout.per.area":             500_000,    // 0.5 per sqm
	"plaster.cement.per.area":    600_000,    // 0.6 per sqm
	"plaster.sand.per.area":      18_000,     // 0.018 per sqm
	"plaster.wastage":            100_000,    // 0.10
	"paint.coverage":             10_000_000, // 10 sqm per litre per coat
	"waterproof.coverage":        1_000_000,  // 1 sqm per litre
	"board.wastage":              50_000,     // 0.05
	"ceiling.frame.per.area":     1_200_000,  // 1.2 m per sqm
	"electrical.points.per.room": 6_000_000,  // 6 per room
}
