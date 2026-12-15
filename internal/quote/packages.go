package quote

import (
	"fmt"
	"sort"
	"strings"
)

// A work package is the shape of a trade: which measurement it is quantified
// against, and which materials and labour come out of that measurement. The
// shape is this tool's; the numbers inside it are not.
//
// A component says "tiling consumes adhesive, priced by the kilogramme, at the
// rate in norm adhesive.per.area, with no wastage allowance". How much
// adhesive is the norms file's answer, and what a kilogramme costs is the rate
// card's. That separation is the whole design: this file can ship, because it
// asserts nothing about a product or a price.

// LineKind sorts a priced line into materials, labour, equipment or anything
// else, because a client reads a quotation that way and because the tax rate
// on supply and on service is not always the same.
type LineKind string

const (
	KindMaterial  LineKind = "material"
	KindLabour    LineKind = "labour"
	KindEquipment LineKind = "equipment"
	KindOther     LineKind = "other"
)

// AllLineKinds lists the kinds in the order a quotation groups them.
func AllLineKinds() []LineKind {
	return []LineKind{KindMaterial, KindLabour, KindEquipment, KindOther}
}

// Label names the kind for the interface and the printed quotation.
func (k LineKind) Label() string {
	switch k {
	case KindMaterial:
		return "Materials"
	case KindLabour:
		return "Labour"
	case KindEquipment:
		return "Equipment"
	case KindOther:
		return "Other"
	}
	return string(k)
}

// ParseLineKind reads a line kind.
func ParseLineKind(raw string) (LineKind, error) {
	switch LineKind(strings.ToLower(strings.TrimSpace(raw))) {
	case KindMaterial:
		return KindMaterial, nil
	case KindLabour:
		return KindLabour, nil
	case KindEquipment:
		return KindEquipment, nil
	case KindOther:
		return KindOther, nil
	}
	return "", fmt.Errorf("%q is not material, labour, equipment or other", raw)
}

// Component is one priced item a work package produces.
type Component struct {
	ItemCode string   `json:"itemCode"`
	Label    string   `json:"label"`
	Kind     LineKind `json:"kind"`
	// Unit is the unit the item is measured and priced in. The rate card must
	// price it in this unit; a mismatch is reported, never assumed away.
	Unit Unit `json:"unit"`
	// NormKey names the consumption or coverage figure. Empty means one unit
	// of the item per one unit of the base measurement — a square metre of
	// tile for a square metre of floor — which still needs the base converting
	// into the item's unit when the two differ.
	NormKey string `json:"normKey"`
	// WastageKey names the wastage fraction, if the trade has one. Empty means
	// no allowance: the quantity is the measured quantity.
	WastageKey string `json:"wastageKey"`
	Note       string `json:"note"`
}

// WorkPackage is one selectable trade.
type WorkPackage struct {
	Code        string      `json:"code"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Base        BaseMeasure `json:"base"`
	// RepeatLabel is what a repeat of this package is called, where repeating
	// it is meaningful — coats of paint. Empty means the package is done once
	// and a repeat count above one is refused.
	RepeatLabel string      `json:"repeatLabel"`
	Components  []Component `json:"components"`
}

// catalogue is the shipped work packages. Adding one here adds its norms and
// its rate-card items everywhere, because both are derived from this list.
var catalogue = []WorkPackage{
	{
		Code: "floor-tiling", Name: "Floor tiling", Base: BaseFloorArea,
		Description: "Tiles laid on the floor area, with adhesive and grout.",
		Components: []Component{
			{ItemCode: "tile", Label: "Floor tile", Kind: KindMaterial, Unit: UnitSqm,
				WastageKey: "tile.wastage", Note: "One square metre of tile per square metre of floor, plus the cut-to-waste allowance."},
			{ItemCode: "tile-adhesive", Label: "Tile adhesive", Kind: KindMaterial, Unit: UnitKg,
				NormKey: "adhesive.per.area"},
			{ItemCode: "tile-grout", Label: "Tile grout", Kind: KindMaterial, Unit: UnitKg,
				NormKey: "grout.per.area"},
			{ItemCode: "tiling-labour", Label: "Tiling labour", Kind: KindLabour, Unit: UnitSqm},
		},
	},
	{
		Code: "wall-plaster", Name: "Wall plastering", Base: BaseWallNetArea,
		Description: "Cement plaster on the wall area, with the openings you marked for deduction taken out.",
		Components: []Component{
			{ItemCode: "cement", Label: "Cement", Kind: KindMaterial, Unit: UnitBag,
				NormKey: "plaster.cement.per.area", WastageKey: "plaster.wastage"},
			{ItemCode: "sand", Label: "Sand", Kind: KindMaterial, Unit: UnitCum,
				NormKey: "plaster.sand.per.area", WastageKey: "plaster.wastage"},
			{ItemCode: "plaster-labour", Label: "Plastering labour", Kind: KindLabour, Unit: UnitSqm},
		},
	},
	{
		Code: "wall-paint", Name: "Wall painting", Base: BaseWallNetArea, RepeatLabel: "coats",
		Description: "Paint on the wall area, priced by the coat.",
		Components: []Component{
			{ItemCode: "paint", Label: "Paint", Kind: KindMaterial, Unit: UnitLitre,
				NormKey: "paint.coverage", Note: "Litres from the coverage on the tin's own data sheet, per coat."},
			{ItemCode: "paint-labour", Label: "Painting labour", Kind: KindLabour, Unit: UnitSqm},
		},
	},
	{
		Code: "ceiling-paint", Name: "Ceiling painting", Base: BaseCeilingArea, RepeatLabel: "coats",
		Description: "Paint on the ceiling area, priced by the coat.",
		Components: []Component{
			{ItemCode: "paint", Label: "Paint", Kind: KindMaterial, Unit: UnitLitre, NormKey: "paint.coverage"},
			{ItemCode: "paint-labour", Label: "Painting labour", Kind: KindLabour, Unit: UnitSqm},
		},
	},
	{
		Code: "waterproofing", Name: "Waterproofing", Base: BaseFloorArea,
		Description: "Liquid-applied waterproofing over the floor area of a wet area.",
		Components: []Component{
			{ItemCode: "waterproof-coating", Label: "Waterproofing coating", Kind: KindMaterial, Unit: UnitLitre,
				NormKey: "waterproof.coverage"},
			{ItemCode: "waterproof-labour", Label: "Waterproofing labour", Kind: KindLabour, Unit: UnitSqm},
		},
	},
	{
		Code: "false-ceiling", Name: "False ceiling", Base: BaseCeilingArea,
		Description: "Board on a frame across the ceiling area.",
		Components: []Component{
			{ItemCode: "ceiling-board", Label: "Ceiling board", Kind: KindMaterial, Unit: UnitSqm,
				WastageKey: "board.wastage"},
			{ItemCode: "ceiling-frame", Label: "Ceiling framing", Kind: KindMaterial, Unit: UnitMetre,
				NormKey: "ceiling.frame.per.area"},
			{ItemCode: "false-ceiling-labour", Label: "False ceiling labour", Kind: KindLabour, Unit: UnitSqm},
		},
	},
	{
		Code: "skirting", Name: "Skirting", Base: BasePerimeter,
		Description: "Skirting along the wall run at floor level.",
		Components: []Component{
			{ItemCode: "skirting", Label: "Skirting", Kind: KindMaterial, Unit: UnitMetre,
				WastageKey: "tile.wastage"},
			{ItemCode: "skirting-labour", Label: "Skirting labour", Kind: KindLabour, Unit: UnitMetre},
		},
	},
	{
		Code: "electrical-points", Name: "Electrical points", Base: BaseRoomCount,
		Description: "Points wired per room, at the number of points a room of this kind takes on your jobs.",
		Components: []Component{
			{ItemCode: "electrical-point", Label: "Point materials", Kind: KindMaterial, Unit: UnitNumber,
				NormKey: "electrical.points.per.room"},
			{ItemCode: "electrical-labour", Label: "Electrical labour", Kind: KindLabour, Unit: UnitNumber,
				NormKey: "electrical.points.per.room"},
		},
	},
	{
		Code: "opening-fittings", Name: "Opening fittings", Base: BaseOpeningCount,
		Description: "Frames, shutters and fittings, one set per opening recorded in the room.",
		Components: []Component{
			{ItemCode: "opening-fitting", Label: "Frame and shutter", Kind: KindMaterial, Unit: UnitNumber},
			{ItemCode: "carpentry-labour", Label: "Carpentry labour", Kind: KindLabour, Unit: UnitNumber},
		},
	},
}

// Packages lists the shipped work packages.
func Packages() []WorkPackage {
	out := make([]WorkPackage, len(catalogue))
	copy(out, catalogue)
	return out
}

// FindPackage looks a package up by code, reporting a miss by name rather than
// returning an empty package that would quantify to nothing.
func FindPackage(code string) (WorkPackage, error) {
	for _, pkg := range catalogue {
		if pkg.Code == code {
			return pkg, nil
		}
	}
	return WorkPackage{}, fmt.Errorf("%q is not a work package in this tool", code)
}

// normTemplates is the questions behind the figures, one per norm key the
// catalogue uses. The values are not here; they are the contractor's.
var normTemplates = []Norm{
	{Key: "tile.wastage", Label: "Tile wastage", Kind: NormWastage,
		Question: "What fraction of tile do you cut to waste on a room of this kind? Enter 0.08 for eight per cent. It depends on the tile size, the room shape and who is cutting."},
	{Key: "adhesive.per.area", Label: "Tile adhesive per square metre", Kind: NormRate, ItemUnit: UnitKg, BaseUnit: UnitSqm,
		Question: "How many kilogrammes of adhesive per square metre, at the notch size you use? The figure is on the adhesive bag's data sheet."},
	{Key: "grout.per.area", Label: "Grout per square metre", Kind: NormRate, ItemUnit: UnitKg, BaseUnit: UnitSqm,
		Question: "How many kilogrammes of grout per square metre, at your joint width and tile size? The data sheet gives it per joint width."},
	{Key: "plaster.cement.per.area", Label: "Cement per square metre of plaster", Kind: NormRate, ItemUnit: UnitBag, BaseUnit: UnitSqm,
		Question: "How many bags of cement per square metre, at your mix and plaster thickness?"},
	{Key: "plaster.sand.per.area", Label: "Sand per square metre of plaster", Kind: NormRate, ItemUnit: UnitCum, BaseUnit: UnitSqm,
		Question: "How many cubic metres of sand per square metre, at your mix and plaster thickness?"},
	{Key: "plaster.wastage", Label: "Mortar wastage", Kind: NormWastage,
		Question: "What fraction of mortar is lost to droppings and the mixing board? Enter 0.10 for ten per cent."},
	{Key: "paint.coverage", Label: "Paint coverage", Kind: NormCoverage, ItemUnit: UnitLitre, BaseUnit: UnitSqm,
		Question: "How many square metres does one litre cover, per coat, on your surface? It is printed on the tin and differs between products."},
	{Key: "waterproof.coverage", Label: "Waterproofing coverage", Kind: NormCoverage, ItemUnit: UnitLitre, BaseUnit: UnitSqm,
		Question: "How many square metres does one litre of the coating cover, at the number of coats the maker specifies?"},
	{Key: "board.wastage", Label: "Ceiling board wastage", Kind: NormWastage,
		Question: "What fraction of board is cut to waste? Enter 0.05 for five per cent."},
	{Key: "ceiling.frame.per.area", Label: "Framing per square metre of ceiling", Kind: NormRate, ItemUnit: UnitMetre, BaseUnit: UnitSqm,
		Question: "How many metres of channel or batten per square metre, at your grid spacing?"},
	{Key: "electrical.points.per.room", Label: "Points per room", Kind: NormRate, ItemUnit: UnitNumber, BaseUnit: UnitNumber,
		Question: "How many points does a room of this kind take on your jobs?"},
}

// requiredNorms returns the norms file's questions, with no values.
func requiredNorms() []Norm {
	out := make([]Norm, len(normTemplates))
	copy(out, normTemplates)
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// CatalogueNormKeys lists every norm key the catalogue uses, so a check can
// prove the shipped packages and the shipped norms file agree.
func CatalogueNormKeys() []string {
	seen := map[string]bool{}
	for _, pkg := range catalogue {
		for _, component := range pkg.Components {
			if component.NormKey != "" {
				seen[component.NormKey] = true
			}
			if component.WastageKey != "" {
				seen[component.WastageKey] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for key := range seen {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
