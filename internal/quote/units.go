// Package quote turns a contractor's measured dimensions into material and
// labour quantities, prices them against a rate card the contractor owns, and
// adds up a quotation whose every figure can be traced back to the measurement
// and the factor it came from.
//
// Three rules hold everywhere in this package.
//
// Money is an integer count of minor units — paise or centavos — and never a
// binary float. Quantities are an integer count of thousandths of their unit,
// which is exact for the three decimal places a bill of quantities is measured
// to. Factors are an integer count of millionths, which is exact for a
// consumption figure off a product data sheet.
//
// Every unit is carried in the data model beside its number. A quantity
// without its unit is not a quantity, and converting between two units of
// different dimensions is an error that is reported, never a zero.
//
// Rounding is half-up on the magnitude, applied at the line, and it is stated
// in the interface, in the printed quotation and in the README rather than
// left for somebody to discover.
package quote

import (
	"errors"
	"fmt"
	"strings"
)

// QtyScale is the number of integer steps in one unit of quantity: quantities
// are held in thousandths, so 1.250 sqm is Qty(1250).
const QtyScale int64 = 1000

// FactorScale is the number of integer steps in one whole factor: factors are
// held in millionths, so 0.0125 bags per sqm is Factor(12500).
const FactorScale int64 = 1_000_000

// Caps. They exist so a mistyped dimension or rate cannot overflow an int64
// part-way through an arithmetic chain and produce a negative total. Each one
// is far beyond any job a small contractor quotes, and a figure past the cap
// is refused at the form with the cap named.
const (
	// MaxQty is one million units — a million square metres of tiling.
	MaxQty = Qty(1_000_000 * QtyScale)
	// MaxMoney is ten million in major units per line, in minor units.
	MaxMoney = Money(1_000_000_000)
	// MaxFactor is one thousand of a thing per base unit.
	MaxFactor = Factor(1_000 * FactorScale)
)

// Qty is a quantity in thousandths of its unit. The unit travels beside it in
// the field that holds it; Qty on its own says nothing about what was measured.
type Qty int64

// Money is an amount in minor units: paise for INR, centavos for PHP.
type Money int64

// Factor is a dimensionless multiplier in millionths — a consumption rate, a
// wastage fraction or a coverage figure.
type Factor int64

// BasisPoints is a rate in hundredths of a per cent, so 18% is 1800 and 12.5%
// is 1250. Tax rates and the advance percentage are both held this way because
// both are quoted to two decimal places in practice.
type BasisPoints int32

// MaxBasisPoints caps a rate at 100%. Nothing this tool computes — a tax rate,
// an advance share, a wastage allowance expressed as a percentage — is
// meaningful above it.
const MaxBasisPoints = BasisPoints(10_000)

// ---------- units ----------

// Unit is the unit a quantity is measured or priced in. The set is closed:
// every unit this tool understands is listed here, and an unknown unit string
// is an error rather than a silently unconverted number.
type Unit string

const (
	// Lengths.
	UnitMetre Unit = "m"
	UnitFoot  Unit = "ft"
	// Areas.
	UnitSqm  Unit = "sqm"
	UnitSqft Unit = "sqft"
	// Volumes.
	UnitCum Unit = "cum"
	UnitCft Unit = "cft"
	// Counts and the units materials and labour are sold in.
	UnitNumber Unit = "nos"
	UnitKg     Unit = "kg"
	UnitBag    Unit = "bag"
	UnitLitre  Unit = "litre"
	UnitDay    Unit = "day"
	UnitHour   Unit = "hour"
	UnitLump   Unit = "lump sum"
)

// Dimension is what a unit measures. Two quantities convert into one another
// only inside one dimension.
type Dimension string

const (
	DimLength Dimension = "length"
	DimArea   Dimension = "area"
	DimVolume Dimension = "volume"
	DimCount  Dimension = "count"
	DimMass   Dimension = "mass"
	DimLiquid Dimension = "liquid"
	DimTime   Dimension = "time"
	DimLump   Dimension = "lump"
)

var unitDimension = map[Unit]Dimension{
	UnitMetre:  DimLength,
	UnitFoot:   DimLength,
	UnitSqm:    DimArea,
	UnitSqft:   DimArea,
	UnitCum:    DimVolume,
	UnitCft:    DimVolume,
	UnitNumber: DimCount,
	UnitKg:     DimMass,
	UnitBag:    DimCount,
	UnitLitre:  DimLiquid,
	UnitDay:    DimTime,
	UnitHour:   DimTime,
	UnitLump:   DimLump,
}

// AllUnits lists every unit, for the interface's pickers.
func AllUnits() []Unit {
	return []Unit{UnitMetre, UnitFoot, UnitSqm, UnitSqft, UnitCum, UnitCft,
		UnitNumber, UnitKg, UnitBag, UnitLitre, UnitDay, UnitHour, UnitLump}
}

// ParseUnit reads a unit, rejecting anything not in the closed set.
func ParseUnit(raw string) (Unit, error) {
	candidate := Unit(strings.ToLower(strings.TrimSpace(raw)))
	if candidate == "lump" || candidate == "lumpsum" || candidate == "lump_sum" {
		candidate = UnitLump
	}
	if _, ok := unitDimension[candidate]; !ok {
		return "", fmt.Errorf("%q is not a unit this tool understands", raw)
	}
	return candidate, nil
}

// Dimension reports what the unit measures.
func (u Unit) Dimension() Dimension { return unitDimension[u] }

// Known reports whether the unit is in the closed set.
func (u Unit) Known() bool { _, ok := unitDimension[u]; return ok }

// UnitSystem is the system a job's dimensions are entered and measured in. A
// contractor in Bengaluru measures a room in feet and a contractor in Manila
// may measure the same room in metres; the quotation has to say which.
type UnitSystem string

const (
	Metric   UnitSystem = "metric"
	Imperial UnitSystem = "imperial"
)

// ParseUnitSystem reads a unit system.
func ParseUnitSystem(raw string) (UnitSystem, error) {
	switch UnitSystem(strings.ToLower(strings.TrimSpace(raw))) {
	case Metric, "":
		return Metric, nil
	case Imperial, "feet", "ft":
		return Imperial, nil
	}
	return "", fmt.Errorf("%q is not a unit system: use metric or imperial", raw)
}

// Length is the unit dimensions are entered in under this system.
func (s UnitSystem) Length() Unit {
	if s == Imperial {
		return UnitFoot
	}
	return UnitMetre
}

// Area is the unit areas come out in under this system.
func (s UnitSystem) Area() Unit {
	if s == Imperial {
		return UnitSqft
	}
	return UnitSqm
}

// Volume is the unit volumes come out in under this system.
func (s UnitSystem) Volume() Unit {
	if s == Imperial {
		return UnitCft
	}
	return UnitCum
}

// Label names the system for the interface.
func (s UnitSystem) Label() string {
	if s == Imperial {
		return "feet and square feet"
	}
	return "metres and square metres"
}

// ---------- exact conversion ----------
//
// Each conversion is one exact rational, reduced so the numerator stays inside
// an int64 for any quantity up to MaxQty. The foot is exactly 0.3048 m, so the
// square foot is exactly 0.09290304 sqm and the cubic foot exactly
// 0.028316846592 cum. Nothing here is approximated.

type ratio struct{ num, den int64 }

var conversions = map[[2]Unit]ratio{
	{UnitFoot, UnitMetre}: {381, 1250},            // 0.3048
	{UnitMetre, UnitFoot}: {1250, 381},            //
	{UnitSqft, UnitSqm}:   {145161, 1562500},      // 0.09290304
	{UnitSqm, UnitSqft}:   {1562500, 145161},      //
	{UnitCft, UnitCum}:    {55306341, 1953125000}, // 0.028316846592
	{UnitCum, UnitCft}:    {1953125000, 55306341},
}

// Convert changes a quantity from one unit to another, rounding half-up at the
// last thousandth. Converting between dimensions is refused by name: a
// quantity in square metres is not a quantity in kilogrammes, and a tool that
// quietly returned one for the other would under-quote a job.
func Convert(q Qty, from, to Unit) (Qty, error) {
	if !from.Known() {
		return 0, fmt.Errorf("%q is not a unit this tool understands", from)
	}
	if !to.Known() {
		return 0, fmt.Errorf("%q is not a unit this tool understands", to)
	}
	if from == to {
		return q, nil
	}
	if from.Dimension() != to.Dimension() {
		return 0, fmt.Errorf("cannot convert %s (%s) to %s (%s): they measure different things",
			from, from.Dimension(), to, to.Dimension())
	}
	r, ok := conversions[[2]Unit{from, to}]
	if !ok {
		return 0, fmt.Errorf("this tool has no conversion from %s to %s", from, to)
	}
	return mulDivHalfUp(int64(q), r.num, r.den), nil
}

// ---------- integer arithmetic ----------

// mulDivHalfUp computes a*b/den with the result rounded half-up on its
// magnitude. It panics on a zero denominator, which only a programming mistake
// in this package can produce.
func mulDivHalfUp(a, b, den int64) Qty {
	if den == 0 {
		panic("quote: division by zero in mulDivHalfUp")
	}
	product := a * b
	negative := (product < 0) != (den < 0)
	if product < 0 {
		product = -product
	}
	d := den
	if d < 0 {
		d = -d
	}
	out := (product*2 + d) / (d * 2)
	if negative {
		return Qty(-out)
	}
	return Qty(out)
}

// ApplyFactor multiplies a quantity by a factor, rounding half-up to the
// thousandth. Used for consumption ("this much material per square metre")
// and for wastage.
func ApplyFactor(q Qty, f Factor) Qty {
	return mulDivHalfUp(int64(q), int64(f), FactorScale)
}

// DivideByFactor divides a quantity by a factor, rounding half-up, for a
// coverage figure expressed the other way round — "ten square metres per
// litre" gives litres from square metres. A zero factor is not a coverage of
// nothing: it means the operator has not set the figure, and the caller must
// report that rather than divide.
func DivideByFactor(q Qty, f Factor) (Qty, error) {
	if f <= 0 {
		return 0, errors.New("a coverage figure of zero is not a coverage figure: set it before pricing")
	}
	return mulDivHalfUp(int64(q), FactorScale, int64(f)), nil
}

// Area multiplies two lengths in the same unit, giving an area in that unit's
// square, rounded half-up to the thousandth.
func Area(a, b Qty) Qty { return mulDivHalfUp(int64(a), int64(b), QtyScale) }

// Extend prices a quantity at a rate per unit, rounding half-up to the minor
// unit. This is the only place a line amount is produced.
func Extend(rate Money, q Qty) Money {
	return Money(mulDivHalfUp(int64(rate), int64(q), QtyScale))
}

// PercentOf takes a share of an amount in basis points, rounded half-up to the
// minor unit.
func PercentOf(amount Money, bp BasisPoints) Money {
	return Money(mulDivHalfUp(int64(amount), int64(bp), 10_000))
}

// ---------- parsing and formatting ----------

// parseScaled reads a decimal string into an integer count of 1/scale units,
// refusing anything that would lose a digit. It is deliberately strict: a
// dimension or a rate with more decimal places than the scale holds is a
// mistake the operator should see at the form, not a number quietly truncated.
func parseScaled(raw string, scale int64, what string) (int64, error) {
	text := strings.TrimSpace(raw)
	text = strings.ReplaceAll(text, ",", "")
	text = strings.ReplaceAll(text, " ", "")
	if text == "" {
		return 0, fmt.Errorf("%s is blank", what)
	}
	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	whole, frac, _ := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	digits := 0
	for scale > 1 {
		scale /= 10
		digits++
	}
	if len(frac) > digits {
		return 0, fmt.Errorf("%s %q has more than %d decimal places; this tool keeps %d", what, raw, digits, digits)
	}
	for len(frac) < digits {
		frac += "0"
	}
	out := int64(0)
	for _, part := range []string{whole, frac} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("%s %q is not a number", what, raw)
			}
			next := out*10 + int64(r-'0')
			if next < out {
				return 0, fmt.Errorf("%s %q is too large for this tool", what, raw)
			}
			out = next
		}
	}
	if negative {
		out = -out
	}
	return out, nil
}

// formatScaled writes an integer count of 1/scale units as a decimal with
// exactly the scale's number of places, so a printed quantity never hides a
// digit it is carrying.
func formatScaled(value, scale int64) string {
	sign := ""
	if value < 0 {
		sign, value = "-", -value
	}
	digits := 0
	for s := scale; s > 1; s /= 10 {
		digits++
	}
	whole := value / scale
	frac := value % scale
	if digits == 0 {
		return fmt.Sprintf("%s%d", sign, whole)
	}
	return fmt.Sprintf("%s%d.%0*d", sign, whole, digits, frac)
}

// ParseQty reads a quantity to three decimal places.
func ParseQty(raw string) (Qty, error) {
	value, err := parseScaled(raw, QtyScale, "quantity")
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, fmt.Errorf("a quantity cannot be negative: %q", raw)
	}
	if Qty(value) > MaxQty {
		return 0, fmt.Errorf("%q is beyond this tool's limit of %s units", raw, formatScaled(int64(MaxQty), QtyScale))
	}
	return Qty(value), nil
}

// String writes the quantity to three decimal places.
func (q Qty) String() string { return formatScaled(int64(q), QtyScale) }

// Trimmed writes the quantity without trailing zeros in the fraction, for
// places where "2" reads better than "2.000". The full value is unchanged.
func (q Qty) Trimmed() string {
	text := q.String()
	if !strings.Contains(text, ".") {
		return text
	}
	text = strings.TrimRight(text, "0")
	return strings.TrimSuffix(text, ".")
}

// ParseMoney reads an amount in major units with at most two decimal places
// and returns it in minor units.
func ParseMoney(raw string) (Money, error) {
	value, err := parseScaled(raw, 100, "amount")
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, fmt.Errorf("an amount cannot be negative: %q", raw)
	}
	if Money(value) > MaxMoney {
		return 0, fmt.Errorf("%q is beyond this tool's limit of %s per unit", raw, formatScaled(int64(MaxMoney), 100))
	}
	return Money(value), nil
}

// String writes the amount in major units with two decimal places.
func (m Money) String() string { return formatScaled(int64(m), 100) }

// ParseFactor reads a factor to six decimal places.
func ParseFactor(raw string) (Factor, error) {
	value, err := parseScaled(raw, FactorScale, "factor")
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, fmt.Errorf("a factor cannot be negative: %q", raw)
	}
	if Factor(value) > MaxFactor {
		return 0, fmt.Errorf("%q is beyond this tool's limit of %s", raw, formatScaled(int64(MaxFactor), FactorScale))
	}
	return Factor(value), nil
}

// String writes the factor to six decimal places.
func (f Factor) String() string { return formatScaled(int64(f), FactorScale) }

// Trimmed writes the factor without trailing zeros.
func (f Factor) Trimmed() string {
	text := strings.TrimRight(f.String(), "0")
	return strings.TrimSuffix(text, ".")
}

// ParseBasisPoints reads a percentage like "18" or "12.5" into basis points.
func ParseBasisPoints(raw string) (BasisPoints, error) {
	value, err := parseScaled(raw, 100, "percentage")
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, fmt.Errorf("a percentage cannot be negative: %q", raw)
	}
	if BasisPoints(value) > MaxBasisPoints {
		return 0, fmt.Errorf("%q is over 100 per cent", raw)
	}
	return BasisPoints(value), nil
}

// String writes the rate as a percentage with two decimal places.
func (bp BasisPoints) String() string { return formatScaled(int64(bp), 100) }

// Trimmed writes the rate as a percentage without trailing zeros.
func (bp BasisPoints) Trimmed() string {
	text := strings.TrimRight(bp.String(), "0")
	return strings.TrimSuffix(text, ".")
}

// RoundingNote is the one sentence this tool says everywhere about how its
// arithmetic rounds. The interface, the printed quotation and the README all
// show this exact string, so there is one statement of it and not three.
const RoundingNote = "Quantities are exact to three decimal places and money to the minor unit (paise / centavos). " +
	"Each line is rounded half-up when the quantity meets the rate; tax is then computed on that rounded line amount. " +
	"The subtotal is the sum of the rounded lines, so the lines always add up to the figure tax is charged on."
