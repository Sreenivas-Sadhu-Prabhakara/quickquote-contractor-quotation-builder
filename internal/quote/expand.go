package quote

import (
	"fmt"
	"strings"
)

// The quantity expansion engine.
//
// It takes the dimensions, applies the selected work packages, and produces
// one priced line per room, per package, per component — each carrying the
// whole derivation that produced it: which measurement it started from, how
// that measurement was worked out, which norm was applied, what wastage was
// added and at what rate it was priced. A contractor cannot defend a number to
// a client unless the number shows its working, so every line shows its
// working.
//
// Where a figure is missing the engine stops and says which one. It never
// prices a missing norm or a missing rate at zero: a quotation that reads as
// complete and is short by a trade is the expensive kind of mistake.

// MaxLineAmount caps a single priced line, so a mistyped rate cannot overflow
// the totals on the way to a number nobody reads.
const MaxLineAmount = Money(10_000_000_000_000)

// Severity sorts a problem into one that stops the quotation and one that
// merely has to be read.
const (
	Blocking = "blocking"
	Warning  = "warning"
)

// Problem is something wrong with the job, the norms or the rate card, said in
// the words the contractor needs to fix it.
type Problem struct {
	Severity string `json:"severity"`
	Where    string `json:"where"`
	Message  string `json:"message"`
	Fix      string `json:"fix"`
}

// Derivation is where a line's quantity came from. Everything on it is printed
// with the quotation, because this is what the client asks about.
type Derivation struct {
	Base        BaseMeasure `json:"base"`
	BaseLabel   string      `json:"baseLabel"`
	BaseQty     Qty         `json:"baseQty"`
	BaseUnit    Unit        `json:"baseUnit"`
	BaseDetail  string      `json:"baseDetail"`
	RoomCount   int         `json:"roomCount"`
	Repeat      int         `json:"repeat"`
	RepeatLabel string      `json:"repeatLabel"`
	// EffectiveQty is the base after the room count and any repeat, in the
	// unit the norm expects.
	EffectiveQty  Qty      `json:"effectiveQty"`
	EffectiveUnit Unit     `json:"effectiveUnit"`
	NormKey       string   `json:"normKey"`
	NormLabel     string   `json:"normLabel"`
	NormKind      NormKind `json:"normKind"`
	NormValue     Factor   `json:"normValue"`
	NetQty        Qty      `json:"netQty"`
	WastageKey    string   `json:"wastageKey"`
	WastageValue  Factor   `json:"wastageValue"`
	WastageQty    Qty      `json:"wastageQty"`
	Steps         []string `json:"steps"`
}

// Summary is the derivation on one line, for the printed quotation's narrow
// column.
func (d Derivation) Summary() string { return strings.Join(d.Steps, " · ") }

// Line is one priced item on the quotation.
type Line struct {
	Seq         int         `json:"seq"`
	Room        string      `json:"room"`
	Package     string      `json:"package"`
	PackageName string      `json:"packageName"`
	ItemCode    string      `json:"itemCode"`
	Label       string      `json:"label"`
	Kind        LineKind    `json:"kind"`
	Qty         Qty         `json:"qty"`
	Unit        Unit        `json:"unit"`
	Rate        Money       `json:"rate"`
	RateSet     bool        `json:"rateSet"`
	Amount      Money       `json:"amount"`
	TaxRate     BasisPoints `json:"taxRate"`
	Tax         Money       `json:"tax"`
	Derivation  Derivation  `json:"derivation"`
	// Flags are the things the contractor must see on this line: a norm that
	// has not been verified, a demonstration figure that has survived into a
	// real quotation.
	Flags []string `json:"flags"`
	// Blocked, when set, is why this line could not be priced. A blocked line
	// is listed and is NOT counted in any total.
	Blocked string `json:"blocked"`
}

// Priceable reports whether the line carries a real amount.
func (l Line) Priceable() bool { return l.Blocked == "" && l.RateSet }

// Expansion is the whole result: the measurements, the lines, the totals and
// everything that is wrong.
type Expansion struct {
	Ref      string     `json:"ref"`
	Currency string     `json:"currency"`
	System   UnitSystem `json:"system"`
	Measures []Measures `json:"measures"`
	Lines    []Line     `json:"lines"`
	Problems []Problem  `json:"problems"`
	Totals   Totals     `json:"totals"`
	// Complete is false while anything blocking remains. A quotation that is
	// not complete shows no total.
	Complete bool `json:"complete"`
	// UnverifiedNorms lists, by key, every norm a line used that the
	// contractor has not yet confirmed. While this is not empty the quotation
	// is stamped DRAFT and will not issue.
	UnverifiedNorms []string `json:"unverifiedNorms"`
	// DemoFigures is true when any figure used still carries this tool's
	// demonstration stamp.
	DemoFigures bool `json:"demoFigures"`
	// IssueBlockers is why the quotation cannot be issued, in plain words.
	IssueBlockers []string `json:"issueBlockers"`
	Rounding      string   `json:"rounding"`
}

// Expand runs the engine over one job.
//
// It returns an error only when the job itself is unusable — a dimension that
// cannot be measured. Everything else, including every missing figure, comes
// back as a Problem so the contractor sees all of them at once rather than one
// per attempt.
func Expand(job Job, norms NormSet, rates RateCard) (Expansion, error) {
	job.Normalise()
	if err := job.Validate(); err != nil {
		return Expansion{}, err
	}

	out := Expansion{
		Ref:      job.Ref,
		Currency: rates.Currency,
		System:   job.System,
		Measures: []Measures{},
		Lines:    []Line{},
		Problems: []Problem{},
		Rounding: RoundingNote,
	}

	measured := map[string]Measures{}
	for _, room := range job.Rooms {
		m, err := room.Measure(job.System)
		if err != nil {
			out.Problems = append(out.Problems, Problem{
				Severity: Blocking, Where: "Room " + room.Name, Message: err.Error(),
				Fix: "Correct the dimensions for this room.",
			})
			continue
		}
		measured[room.Name] = m
		out.Measures = append(out.Measures, m)
	}

	if len(job.Selections) == 0 {
		out.Problems = append(out.Problems, Problem{
			Severity: Blocking, Where: "Work packages",
			Message: "No work package has been selected, so there is nothing to quantify.",
			Fix:     "Choose the trades this job covers.",
		})
	}

	unverified := map[string]bool{}
	for _, selection := range job.Selections {
		pkg, err := FindPackage(selection.PackageCode)
		if err != nil {
			out.Problems = append(out.Problems, Problem{Severity: Blocking, Where: "Work packages", Message: err.Error()})
			continue
		}
		rooms := job.RoomsFor(selection)
		if len(rooms) == 0 {
			out.Problems = append(out.Problems, Problem{
				Severity: Blocking, Where: pkg.Name,
				Message: "This package is selected but covers no room on the job.",
				Fix:     "Measure a room, or point the package at one.",
			})
			continue
		}
		for _, room := range rooms {
			m, ok := measured[room.Name]
			if !ok {
				continue // its dimensions already failed, and that is reported
			}
			for _, component := range pkg.Components {
				if len(out.Lines) >= MaxLines {
					out.Problems = append(out.Problems, Problem{
						Severity: Blocking, Where: "Quotation",
						Message: fmt.Sprintf("This job produces more than %d lines, which is past what this tool will quote.", MaxLines),
						Fix:     "Split it into separate quotations.",
					})
					out.finish(job, norms, unverified)
					return out, nil
				}
				line, problems := expandComponent(job, pkg, selection, room, m, component, norms, rates)
				line.Seq = len(out.Lines) + 1
				out.Lines = append(out.Lines, line)
				out.Problems = append(out.Problems, problems...)
				for _, key := range []string{line.Derivation.NormKey, line.Derivation.WastageKey} {
					if key == "" {
						continue
					}
					if norm, ok := norms.Get(key); ok && !norm.Verified {
						unverified[key] = true
					}
				}
			}
		}
	}

	out.finish(job, norms, unverified)
	return out, nil
}

// expandComponent is the whole derivation for one component in one room.
func expandComponent(job Job, pkg WorkPackage, selection Selection, room Room, m Measures,
	component Component, norms NormSet, rates RateCard) (Line, []Problem) {

	where := fmt.Sprintf("%s · %s · %s", room.Name, pkg.Name, component.Label)
	line := Line{
		Room: room.Name, Package: pkg.Code, PackageName: pkg.Name,
		ItemCode: component.ItemCode, Label: component.Label, Kind: component.Kind,
		Unit: component.Unit, Flags: []string{},
	}
	problems := []Problem{}
	block := func(message, fix string) (Line, []Problem) {
		line.Blocked = message
		problems = append(problems, Problem{Severity: Blocking, Where: where, Message: message, Fix: fix})
		return line, problems
	}

	baseQty, baseUnit, baseDetail, err := m.Base(pkg.Base)
	if err != nil {
		return block(err.Error(), "Record the missing dimension, or take this package off this room.")
	}
	d := Derivation{
		Base: pkg.Base, BaseLabel: pkg.Base.Label(), BaseQty: baseQty, BaseUnit: baseUnit,
		BaseDetail: baseDetail, RoomCount: room.Count, Repeat: selection.Times, RepeatLabel: pkg.RepeatLabel,
	}
	d.Steps = append(d.Steps, baseDetail)

	effective := baseQty
	if room.Count > 1 {
		effective *= Qty(room.Count)
		d.Steps = append(d.Steps, fmt.Sprintf("× %d identical rooms = %s %s", room.Count, effective.Trimmed(), baseUnit))
	}
	if selection.Times > 1 {
		effective *= Qty(selection.Times)
		d.Steps = append(d.Steps, fmt.Sprintf("× %d %s = %s %s", selection.Times, pkg.RepeatLabel, effective.Trimmed(), baseUnit))
	}
	if effective > MaxQty {
		line.Derivation = d
		return block("the measurement on this line is beyond this tool's size limit",
			"Check the dimensions, the room count and the repeat.")
	}

	var quantity Qty
	if component.NormKey == "" {
		// One of the item per one of the base — but the two may be measured in
		// different units, and that conversion is where a sqft job quoted
		// against a sqm rate card goes wrong.
		converted, err := Convert(effective, baseUnit, component.Unit)
		if err != nil {
			line.Derivation = d
			return block(err.Error(),
				fmt.Sprintf("%s is measured in %s and %s is priced in %s. This package needs a conversion factor between them, which this tool does not have.",
					pkg.Base.Label(), baseUnit, component.Label, component.Unit))
		}
		if converted != effective {
			d.Steps = append(d.Steps, fmt.Sprintf("%s %s = %s %s", effective.Trimmed(), baseUnit, converted.Trimmed(), component.Unit))
		}
		d.EffectiveQty, d.EffectiveUnit = converted, component.Unit
		quantity = converted
	} else {
		norm, ok := norms.Get(component.NormKey)
		if !ok {
			line.Derivation = d
			return block(fmt.Sprintf("this tool has no norm called %q", component.NormKey),
				"This is a fault in the tool, not in your data; report it.")
		}
		d.NormKey, d.NormLabel, d.NormKind, d.NormValue = norm.Key, norm.Label, norm.Kind, norm.Value
		if !norm.Set() {
			line.Derivation = d
			return block(fmt.Sprintf("no figure for %s (%s)", norm.Label, norm.Key), norm.Question)
		}
		converted, err := Convert(effective, baseUnit, norm.BaseUnit)
		if err != nil {
			line.Derivation = d
			return block(err.Error(), fmt.Sprintf("%s is measured in %s and the norm %s is expressed per %s.",
				pkg.Base.Label(), baseUnit, norm.Key, norm.BaseUnit))
		}
		if converted != effective {
			d.Steps = append(d.Steps, fmt.Sprintf("%s %s = %s %s (the norm is per %s)",
				effective.Trimmed(), baseUnit, converted.Trimmed(), norm.BaseUnit, norm.BaseUnit))
		}
		d.EffectiveQty, d.EffectiveUnit = converted, norm.BaseUnit

		switch norm.Kind {
		case NormRate:
			quantity = ApplyFactor(converted, norm.Value)
			d.Steps = append(d.Steps, fmt.Sprintf("× %s %s per %s = %s %s",
				norm.Value.Trimmed(), norm.ItemUnit, norm.BaseUnit, quantity.Trimmed(), norm.ItemUnit))
		case NormCoverage:
			quantity, err = DivideByFactor(converted, norm.Value)
			if err != nil {
				line.Derivation = d
				return block(err.Error(), norm.Question)
			}
			d.Steps = append(d.Steps, fmt.Sprintf("÷ %s %s per %s = %s %s",
				norm.Value.Trimmed(), norm.BaseUnit, norm.ItemUnit, quantity.Trimmed(), norm.ItemUnit))
		default:
			line.Derivation = d
			return block(fmt.Sprintf("norm %s is a %s and cannot be used to work out a quantity", norm.Key, norm.Kind),
				"This is a fault in the tool; report it.")
		}
		if norm.ItemUnit != component.Unit {
			quantity, err = Convert(quantity, norm.ItemUnit, component.Unit)
			if err != nil {
				line.Derivation = d
				return block(err.Error(), fmt.Sprintf("The norm gives %s in %s but %s is priced in %s.",
					component.Label, norm.ItemUnit, component.Label, component.Unit))
			}
			d.Steps = append(d.Steps, fmt.Sprintf("= %s %s", quantity.Trimmed(), component.Unit))
		}
		if !norm.Verified {
			line.Flags = append(line.Flags, fmt.Sprintf("%s is not confirmed as your own figure", norm.Label))
			problems = append(problems, Problem{
				Severity: Warning, Where: where,
				Message: fmt.Sprintf("%s (%s) has not been confirmed as your own figure.", norm.Label, norm.Key),
				Fix:     "Set it from your product data sheet or your own measurements, say where it came from, and confirm it.",
			})
		}
		if strings.HasPrefix(norm.Source, "DEMONSTRATION") {
			line.Flags = append(line.Flags, "uses a demonstration figure that is not a real norm")
		}
	}

	d.NetQty = quantity

	// Wastage goes on the net quantity of the item it belongs to, and nowhere
	// else. Tile is cut to waste; the labour that lays it is not, and the
	// adhesive under it has its own consumption figure already.
	if component.WastageKey != "" {
		norm, ok := norms.Get(component.WastageKey)
		if !ok {
			line.Derivation = d
			return block(fmt.Sprintf("this tool has no norm called %q", component.WastageKey),
				"This is a fault in the tool; report it.")
		}
		d.WastageKey, d.WastageValue = norm.Key, norm.Value
		if !norm.Set() && !norm.Verified {
			line.Derivation = d
			return block(fmt.Sprintf("no wastage allowance for %s (%s)", norm.Label, norm.Key),
				"Enter your own allowance — or enter nought and confirm it, if you allow none on this trade.")
		}
		d.WastageQty = ApplyFactor(quantity, norm.Value)
		quantity += d.WastageQty
		d.Steps = append(d.Steps, fmt.Sprintf("+ %s%% wastage (%s %s) = %s %s",
			percentText(norm.Value), d.WastageQty.Trimmed(), component.Unit, quantity.Trimmed(), component.Unit))
		if !norm.Verified {
			line.Flags = append(line.Flags, fmt.Sprintf("%s is not confirmed as your own figure", norm.Label))
			problems = append(problems, Problem{
				Severity: Warning, Where: where,
				Message: fmt.Sprintf("%s (%s) has not been confirmed as your own figure.", norm.Label, norm.Key),
				Fix:     "Set it from your own measured wastage, say where it came from, and confirm it.",
			})
		}
		if strings.HasPrefix(norm.Source, "DEMONSTRATION") {
			line.Flags = append(line.Flags, "uses a demonstration figure that is not a real norm")
		}
	}

	if quantity > MaxQty {
		line.Derivation = d
		return block("the quantity on this line is beyond this tool's size limit", "Check the dimensions and the norms behind it.")
	}
	line.Qty = quantity
	line.Derivation = d

	item, ok := rates.Get(component.ItemCode)
	if !ok {
		return block(fmt.Sprintf("no rate for %s (%s)", component.Label, component.ItemCode),
			"Add this item to your rate card.")
	}
	if item.Unit != component.Unit {
		return block(fmt.Sprintf("your rate card prices %s in %s, but this package measures it in %s",
			component.Label, item.Unit, component.Unit),
			"Price the item in the unit the package measures it in.")
	}
	if !item.Priced {
		return block(fmt.Sprintf("no rate for %s (%s)", component.Label, component.ItemCode),
			fmt.Sprintf("Set the rate for %s on your rate card. If the client is supplying it, set the rate to nought — that is a rate, and a blank is not.", component.Label))
	}
	line.Rate, line.RateSet = item.Rate, true
	line.Amount = Extend(item.Rate, quantity)
	if line.Amount > MaxLineAmount {
		return block("this line comes to more than this tool will quote on one line", "Check the rate and the quantity.")
	}
	line.Derivation.Steps = append(line.Derivation.Steps,
		fmt.Sprintf("at %s per %s = %s", item.Rate.String(), item.Unit, line.Amount.String()))
	if strings.HasPrefix(item.Note, "DEMONSTRATION") {
		line.Flags = append(line.Flags, "priced at a demonstration rate that is not a real price")
	}

	line.TaxRate = job.Tax.RateFor(component.Kind)
	line.Tax = PercentOf(line.Amount, line.TaxRate)
	return line, problems
}

// percentText writes a wastage fraction as a percentage for the derivation.
func percentText(f Factor) string {
	return BasisPoints(mulDivHalfUp(int64(f), 10_000, FactorScale)).Trimmed()
}

// finish totals the lines and works out whether the quotation can go out.
func (e *Expansion) finish(job Job, norms NormSet, unverified map[string]bool) {
	for key := range unverified {
		e.UnverifiedNorms = append(e.UnverifiedNorms, key)
	}
	sortStrings(e.UnverifiedNorms)

	for _, line := range e.Lines {
		for _, flag := range line.Flags {
			if strings.Contains(flag, "demonstration") {
				e.DemoFigures = true
			}
		}
	}

	e.Complete = true
	for _, problem := range e.Problems {
		if problem.Severity == Blocking {
			e.Complete = false
			break
		}
	}

	e.Totals = Total(e.Lines, job.AdvanceBP)
	if !e.Complete {
		e.Totals.Incomplete = true
	}

	e.IssueBlockers = issueBlockers(job, e, norms)
	if e.UnverifiedNorms == nil {
		e.UnverifiedNorms = []string{}
	}
	if e.IssueBlockers == nil {
		e.IssueBlockers = []string{}
	}
}

// issueBlockers is the list of reasons this quotation is still a draft. While
// it is not empty the quotation prints stamped DRAFT and the tool refuses to
// mark it issued — the unverified state is structural, not a note somebody can
// read past.
func issueBlockers(job Job, e *Expansion, norms NormSet) []string {
	out := []string{}
	blocking := 0
	for _, problem := range e.Problems {
		if problem.Severity == Blocking {
			blocking++
		}
	}
	if blocking > 0 {
		out = append(out, fmt.Sprintf("%d line(s) cannot be priced: a missing norm, a missing rate or a missing dimension.", blocking))
	}
	if len(e.Lines) == 0 {
		out = append(out, "There is nothing on the quotation yet.")
	}
	for _, key := range e.UnverifiedNorms {
		norm, _ := norms.Get(key)
		label := key
		if norm.Label != "" {
			label = norm.Label
		}
		out = append(out, fmt.Sprintf("The figure for %s (%s) has not been confirmed as your own.", label, key))
	}
	if e.DemoFigures {
		out = append(out, "This quotation still uses this tool's demonstration figures, which are made up. Clear them and enter your own.")
	}
	if !job.Tax.Confirmed {
		out = append(out, "The tax treatment has not been confirmed. "+CheckNote)
	}
	return out
}

// sortStrings sorts in place; a tiny helper so this file does not import sort
// for one call.
func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
