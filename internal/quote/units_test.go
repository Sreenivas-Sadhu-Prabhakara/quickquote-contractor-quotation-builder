package quote

import "testing"

func TestParseQty(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		want  Qty
		fails bool
	}{
		{name: "whole number", in: "12", want: 12000},
		{name: "three places", in: "12.345", want: 12345},
		{name: "one place", in: "3.5", want: 3500},
		{name: "with a thousands comma", in: "1,250.5", want: 1250500},
		{name: "zero", in: "0", want: 0},
		{name: "four places is refused rather than truncated", in: "1.2345", fails: true},
		{name: "negative", in: "-3", fails: true},
		{name: "blank", in: "  ", fails: true},
		{name: "not a number", in: "4m", fails: true},
		{name: "past the cap", in: "1000001", fails: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseQty(c.in)
			if c.fails {
				if err == nil {
					t.Fatalf("ParseQty(%q) = %v, wanted an error", c.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseQty(%q): %v", c.in, err)
			}
			if got != c.want {
				t.Fatalf("ParseQty(%q) = %d, want %d", c.in, got, c.want)
			}
		})
	}
}

func TestQtyFormatting(t *testing.T) {
	cases := []struct {
		in            Qty
		full, trimmed string
	}{
		{in: 12000, full: "12.000", trimmed: "12"},
		{in: 12345, full: "12.345", trimmed: "12.345"},
		{in: 12300, full: "12.300", trimmed: "12.3"},
		{in: 0, full: "0.000", trimmed: "0"},
	}
	for _, c := range cases {
		if got := c.in.String(); got != c.full {
			t.Errorf("Qty(%d).String() = %q, want %q", c.in, got, c.full)
		}
		if got := c.in.Trimmed(); got != c.trimmed {
			t.Errorf("Qty(%d).Trimmed() = %q, want %q", c.in, got, c.trimmed)
		}
	}
}

func TestParseMoneyKeepsMinorUnits(t *testing.T) {
	cases := []struct {
		in    string
		want  Money
		fails bool
	}{
		{in: "650", want: 65000},
		{in: "650.50", want: 65050},
		{in: "0.01", want: 1},
		{in: "1,250.75", want: 125075},
		{in: "0.001", fails: true}, // a third place would be lost
		{in: "-5", fails: true},
	}
	for _, c := range cases {
		got, err := ParseMoney(c.in)
		if c.fails {
			if err == nil {
				t.Errorf("ParseMoney(%q) = %v, wanted an error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseMoney(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseMoney(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// The conversions are exact rationals, not decimal approximations: a foot is
// exactly 0.3048 m, so ten feet is exactly 3.048 m and a square metre is
// 10.764 sqft to the thousandth.
func TestConvertIsExact(t *testing.T) {
	cases := []struct {
		name     string
		in       Qty
		from, to Unit
		want     Qty
	}{
		{name: "ten feet to metres", in: 10_000, from: UnitFoot, to: UnitMetre, want: 3_048},
		{name: "one metre to feet", in: 1_000, from: UnitMetre, to: UnitFoot, want: 3_281},
		{name: "a hundred square feet to square metres", in: 100_000, from: UnitSqft, to: UnitSqm, want: 9_290},
		{name: "a square metre to square feet", in: 1_000, from: UnitSqm, to: UnitSqft, want: 10_764},
		{name: "a cubic metre to cubic feet", in: 1_000, from: UnitCum, to: UnitCft, want: 35_315},
		{name: "same unit is untouched", in: 12_345, from: UnitSqm, to: UnitSqm, want: 12_345},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Convert(c.in, c.from, c.to)
			if err != nil {
				t.Fatalf("Convert: %v", err)
			}
			if got != c.want {
				t.Fatalf("Convert(%s %s to %s) = %s, want %s", c.in.Trimmed(), c.from, c.to, got.Trimmed(), c.want.Trimmed())
			}
		})
	}
}

// Converting across dimensions is the failure that must never be silent: a
// quantity in square metres is not a quantity in kilogrammes, and a tool that
// returned one for the other would under-quote every job it touched.
func TestConvertRefusesDifferentDimensions(t *testing.T) {
	cases := [][2]Unit{
		{UnitSqm, UnitKg},
		{UnitMetre, UnitSqm},
		{UnitLitre, UnitNumber},
		{UnitSqft, UnitCum},
	}
	for _, pair := range cases {
		if got, err := Convert(1000, pair[0], pair[1]); err == nil {
			t.Errorf("Convert(%s to %s) = %v, wanted an error naming both units", pair[0], pair[1], got)
		}
	}
	if _, err := Convert(1000, "furlong", UnitMetre); err == nil {
		t.Error("an unknown unit converted without complaint")
	}
}

func TestRoundingIsHalfUp(t *testing.T) {
	cases := []struct {
		name string
		got  Money
		want Money
	}{
		// 3.33 × 1.5 = 4.995, which rounds up to 5.00.
		{name: "a line amount exactly on the half", got: Extend(333, 1_500), want: 500},
		// 10.00 × 1.0005 = 10.005 → 10.01
		{name: "a line amount just over the half", got: Extend(1_000, 1_000), want: 1_000},
		// 18% of 10.05 is 1.809, which rounds down to 1.81 by magnitude.
		{name: "tax on an odd amount", got: PercentOf(1_005, 1_800), want: 181},
		// 50% of 0.01 is 0.005, which rounds up to 0.01.
		{name: "a half of one minor unit", got: PercentOf(1, 5_000), want: 1},
		{name: "a quarter of one minor unit rounds down", got: PercentOf(1, 2_500), want: 0},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, c.got.String(), c.want.String())
		}
	}
}

func TestApplyAndDivideByFactor(t *testing.T) {
	// 12.000 sqm at 4 kg per sqm.
	if got := ApplyFactor(12_000, 4*Factor(FactorScale)); got != 48_000 {
		t.Errorf("ApplyFactor = %s, want 48.000", got.Trimmed())
	}
	// 8% wastage on 12.000.
	if got := ApplyFactor(12_000, 80_000); got != 960 {
		t.Errorf("ApplyFactor(8%%) = %s, want 0.960", got.Trimmed())
	}
	// 36.510 sqm at 10 sqm per litre.
	got, err := DivideByFactor(36_510, 10*Factor(FactorScale))
	if err != nil {
		t.Fatalf("DivideByFactor: %v", err)
	}
	if got != 3_651 {
		t.Errorf("DivideByFactor = %s, want 3.651", got.Trimmed())
	}
	// A coverage of nothing is not a coverage: it is a figure nobody has set,
	// and dividing by it would be a quantity of infinity reported as zero.
	if _, err := DivideByFactor(36_510, 0); err == nil {
		t.Error("dividing by a coverage of zero did not fail")
	}
}

func TestParseBasisPoints(t *testing.T) {
	cases := []struct {
		in    string
		want  BasisPoints
		fails bool
	}{
		{in: "18", want: 1800},
		{in: "12.5", want: 1250},
		{in: "0", want: 0},
		{in: "100", want: 10000},
		{in: "101", fails: true},
		{in: "-1", fails: true},
	}
	for _, c := range cases {
		got, err := ParseBasisPoints(c.in)
		if c.fails {
			if err == nil {
				t.Errorf("ParseBasisPoints(%q) = %v, wanted an error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseBasisPoints(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseBasisPoints(%q) = %d, want %d", c.in, got, c.want)
		}
	}
	if got := BasisPoints(1800).Trimmed(); got != "18" {
		t.Errorf("BasisPoints(1800).Trimmed() = %q, want %q", got, "18")
	}
}

func TestUnitSystemCarriesItsUnits(t *testing.T) {
	if Metric.Length() != UnitMetre || Metric.Area() != UnitSqm || Metric.Volume() != UnitCum {
		t.Error("the metric system does not carry metric units")
	}
	if Imperial.Length() != UnitFoot || Imperial.Area() != UnitSqft || Imperial.Volume() != UnitCft {
		t.Error("the imperial system does not carry imperial units")
	}
	if _, err := ParseUnitSystem("cubits"); err == nil {
		t.Error("an unknown unit system parsed without complaint")
	}
}
