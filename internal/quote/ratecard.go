package quote

import (
	"fmt"
	"sort"
	"strings"
)

// The rate card is the contractor's own prices. The tool ships the list of
// things that need a price — every material and every labour item the shipped
// work packages consume, with the unit each is priced in — and no price at
// all.
//
// An unpriced item is not a free item. A quotation that silently valued a
// missing rate at nothing would read as complete, go out, be accepted, and the
// contractor would find the gap on site. So the engine reports "no rate for
// tile adhesive (tile-adhesive)" by name, the line appears on the screen
// marked as unpriceable, and the quotation will not total or issue until every
// rate it needs is set.

// RateItem is one priced line on the rate card.
type RateItem struct {
	Code  string   `json:"code"`
	Label string   `json:"label"`
	Kind  LineKind `json:"kind"`
	Unit  Unit     `json:"unit"`
	// Rate is the price of one Unit, in minor units.
	Rate Money `json:"rate"`
	// Priced distinguishes "the rate is zero" — a material the client is
	// supplying, which is a real and useful rate — from "nobody has set this
	// rate", which stops a quotation.
	Priced bool   `json:"priced"`
	Note   string `json:"note"`
	SetOn  string `json:"setOn"`
}

// Validate checks one rate before it is saved.
func (r RateItem) Validate() error {
	if strings.TrimSpace(r.Code) == "" {
		return fmt.Errorf("a rate needs an item code")
	}
	if len(r.Code) > MaxTextLen || len(r.Label) > MaxTextLen || len(r.Note) > MaxTextLen || len(r.SetOn) > MaxTextLen {
		return fmt.Errorf("rate %q has a field longer than %d characters", r.Code, MaxTextLen)
	}
	if !r.Unit.Known() {
		return fmt.Errorf("rate %q has no unit; a price without a unit is not a rate", r.Code)
	}
	if _, err := ParseLineKind(string(r.Kind)); err != nil {
		return fmt.Errorf("rate %q: %w", r.Code, err)
	}
	if r.Rate < 0 || r.Rate > MaxMoney {
		return fmt.Errorf("rate %q is outside this tool's range", r.Code)
	}
	return nil
}

// RateCard is every price the contractor has set.
type RateCard struct {
	// Currency is a label only: the tool does no conversion and holds one
	// currency at a time. INR works in paise, PHP in centavos, and both are
	// a hundred minor units to the major one.
	Currency string              `json:"currency"`
	Items    map[string]RateItem `json:"items"`
}

// NewRateCard builds the skeleton the shipped packages need: every item code,
// its unit and its kind, with no price.
func NewRateCard(currency string) RateCard {
	card := RateCard{Currency: currency, Items: map[string]RateItem{}}
	for _, item := range requiredItems() {
		card.Items[item.Code] = item
	}
	return card
}

// requiredItems derives the rate card's rows from the work package catalogue,
// so a package can never ask for an item the card has never heard of.
func requiredItems() []RateItem {
	seen := map[string]RateItem{}
	for _, pkg := range catalogue {
		for _, component := range pkg.Components {
			if existing, ok := seen[component.ItemCode]; ok {
				// Two packages sharing an item — paint, used on walls and on
				// ceilings — must price it the same way, or one of them is
				// wrong.
				if existing.Unit != component.Unit || existing.Kind != component.Kind {
					panic(fmt.Sprintf("quote: item %s is used with two different units or kinds", component.ItemCode))
				}
				continue
			}
			seen[component.ItemCode] = RateItem{
				Code:  component.ItemCode,
				Label: component.Label,
				Kind:  component.Kind,
				Unit:  component.Unit,
			}
		}
	}
	out := make([]RateItem, 0, len(seen))
	for _, item := range seen {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// Normalise adds the rows a newer catalogue needs without touching a price the
// contractor has already set, and keeps the unit and kind in step with the
// package that consumes the item.
func (c *RateCard) Normalise() {
	if c.Items == nil {
		c.Items = map[string]RateItem{}
	}
	if strings.TrimSpace(c.Currency) == "" {
		c.Currency = "INR"
	}
	for _, item := range requiredItems() {
		existing, ok := c.Items[item.Code]
		if !ok {
			c.Items[item.Code] = item
			continue
		}
		existing.Code = item.Code
		existing.Kind = item.Kind
		existing.Unit = item.Unit
		if strings.TrimSpace(existing.Label) == "" {
			existing.Label = item.Label
		}
		c.Items[item.Code] = existing
	}
}

// Get returns one rate.
func (c RateCard) Get(code string) (RateItem, bool) {
	item, ok := c.Items[code]
	return item, ok
}

// Put saves one rate, keeping the unit and kind the catalogue fixes for an
// item it knows, and accepting a contractor's own extra item as given.
func (c *RateCard) Put(item RateItem) error {
	if c.Items == nil {
		c.Items = map[string]RateItem{}
	}
	if existing, ok := c.Items[item.Code]; ok {
		for _, required := range requiredItems() {
			if required.Code == item.Code {
				item.Unit = required.Unit
				item.Kind = required.Kind
				break
			}
		}
		if strings.TrimSpace(item.Label) == "" {
			item.Label = existing.Label
		}
	}
	if err := item.Validate(); err != nil {
		return err
	}
	c.Items[item.Code] = item
	return nil
}

// Sorted lists the rates by code.
func (c RateCard) Sorted() []RateItem {
	out := make([]RateItem, 0, len(c.Items))
	for _, item := range c.Items {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// ClearPrices takes every price off the card, leaving the rows. It is the
// other half of clearing the demonstration figures.
func (c *RateCard) ClearPrices() {
	for code, item := range c.Items {
		item.Rate = 0
		item.Priced = false
		item.Note = ""
		item.SetOn = ""
		c.Items[code] = item
	}
}

// demoRates are plainly illustrative prices, in minor units per unit, carried
// apart from the rate card itself for the same reason the demonstration norms
// are: so that nothing can read them as this tool's view of what anything
// costs.
var demoRates = map[string]Money{
	"tile":                 65_000,
	"tile-adhesive":        2_200,
	"tile-grout":           4_500,
	"tiling-labour":        18_000,
	"cement":               42_000,
	"sand":                 180_000,
	"plaster-labour":       22_000,
	"paint":                35_000,
	"paint-labour":         9_000,
	"waterproof-coating":   48_000,
	"waterproof-labour":    16_000,
	"ceiling-board":        55_000,
	"ceiling-frame":        9_500,
	"false-ceiling-labour": 35_000,
	"skirting":             14_000,
	"skirting-labour":      6_500,
	"electrical-point":     45_000,
	"electrical-labour":    25_000,
	"opening-fitting":      1_200_000,
	"carpentry-labour":     250_000,
}

// LoadDemoRates puts a plainly-marked illustrative price against every item so
// the engine can be seen pricing the worked example. They are stamped, and the
// interface shows the stamp on every line that used one.
func (c *RateCard) LoadDemoRates() {
	for code, rate := range demoRates {
		item, ok := c.Items[code]
		if !ok {
			continue
		}
		item.Rate = rate
		item.Priced = true
		item.Note = DemoRateNote
		item.SetOn = "demonstration"
		c.Items[code] = item
	}
}

// DemoRateNote is stamped on every demonstration price.
const DemoRateNote = "DEMONSTRATION PRICE — made up for this tool's worked example. It is not a market rate. Replace it with your own."
