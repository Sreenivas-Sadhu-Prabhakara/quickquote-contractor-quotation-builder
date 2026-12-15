package quote

import (
	"strings"
	"testing"
)

// hall is the worked example: a 4 × 3 m room, 3 m high, with one door and two
// windows. Every figure in the tests below can be checked on paper.
func hall() Room {
	return Room{
		Name: "Hall", Count: 1, Height: 3_000,
		Parts: []Part{{Label: "main", Length: 4_000, Width: 3_000}},
		Openings: []Opening{
			{Label: "door", Count: 1, Width: 900, Height: 2_100, Deduct: true},
			{Label: "window", Count: 2, Width: 1_200, Height: 1_500, Deduct: true},
		},
	}
}

func TestMeasureDeductsOpeningsFromTheWallArea(t *testing.T) {
	cases := []struct {
		name                                 string
		room                                 Room
		floor, perimeter, gross, deduct, net Qty
		openingArea, keptArea                Qty
		openings                             int
	}{
		{
			name: "a plain room with a door and two windows",
			// 4 × 3 = 12.000 sqm floor; wall run 14.000 m; 14 × 3 = 42.000 sqm
			// gross; door 1.890 + windows 2 × 1.800 = 5.490 deducted;
			// 42.000 − 5.490 = 36.510 net.
			room: hall(), floor: 12_000, perimeter: 14_000, gross: 42_000,
			deduct: 5_490, net: 36_510, openingArea: 5_490, openings: 3,
		},
		{
			name: "an opening the contractor chose not to deduct",
			room: Room{
				Name: "Store", Count: 1, Height: 3_000,
				Parts: []Part{{Length: 4_000, Width: 3_000}},
				Openings: []Opening{
					{Label: "door", Count: 1, Width: 900, Height: 2_100, Deduct: true},
					{Label: "vent", Count: 1, Width: 600, Height: 600, Deduct: false},
				},
			},
			floor: 12_000, perimeter: 14_000, gross: 42_000,
			deduct: 1_890, net: 40_110, openingArea: 2_250, keptArea: 360, openings: 2,
		},
		{
			name: "no openings at all leaves the wall area gross",
			room: Room{
				Name: "Shaft", Count: 1, Height: 2_500,
				Parts: []Part{{Length: 2_000, Width: 1_500}},
			},
			floor: 3_000, perimeter: 7_000, gross: 17_500, net: 17_500,
		},
		{
			name: "an L-shaped footprint: two rectangles sharing a 2 m edge",
			// 4 × 3 = 12.000 and 2 × 2 = 4.000 gives 16.000 sqm of floor. The
			// wall run is 14.000 + 8.000 less twice the 2.000 shared edge =
			// 18.000 m, which is what you get tracing the outline on paper —
			// not the 22.000 m the two perimeters add to.
			room: Room{
				Name: "L-shaped living room", Count: 1, Height: 3_000,
				Parts: []Part{
					{Label: "main", Length: 4_000, Width: 3_000},
					{Label: "bay", Length: 2_000, Width: 2_000, JoinLength: 2_000},
				},
			},
			floor: 16_000, perimeter: 18_000, gross: 54_000, net: 54_000,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := c.room.Measure(Metric)
			if err != nil {
				t.Fatalf("Measure: %v", err)
			}
			check := func(what string, got, want Qty) {
				t.Helper()
				if got != want {
					t.Errorf("%s = %s, want %s", what, got.Trimmed(), want.Trimmed())
				}
			}
			check("floor area", m.FloorArea, c.floor)
			check("wall run", m.Perimeter, c.perimeter)
			check("wall area gross", m.WallGrossArea, c.gross)
			check("deducted opening area", m.DeductedArea, c.deduct)
			check("kept opening area", m.KeptArea, c.keptArea)
			check("wall area net", m.WallNetArea, c.net)
			check("opening area", m.OpeningArea, c.openingArea)
			if m.OpeningCount != c.openings {
				t.Errorf("opening count = %d, want %d", m.OpeningCount, c.openings)
			}
			if m.AreaUnit != UnitSqm || m.LengthUnit != UnitMetre {
				t.Errorf("the measurement did not carry its units: %s / %s", m.LengthUnit, m.AreaUnit)
			}
			if len(m.Working) == 0 {
				t.Error("the measurement carries no working, so nothing on the quotation can show where it came from")
			}
		})
	}
}

// The same room measured in feet comes out in square feet, and says so.
func TestMeasureCarriesTheJobsUnits(t *testing.T) {
	room := Room{Name: "Shop", Count: 1, Height: 10_000,
		Parts: []Part{{Length: 10_000, Width: 10_000}}}
	m, err := room.Measure(Imperial)
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	if m.FloorArea != 100_000 || m.AreaUnit != UnitSqft || m.LengthUnit != UnitFoot {
		t.Fatalf("got %s %s with a run in %s, want 100.000 sqft in ft", m.FloorArea.Trimmed(), m.AreaUnit, m.LengthUnit)
	}
	if m.Perimeter != 40_000 {
		t.Fatalf("wall run = %s ft, want 40.000", m.Perimeter.Trimmed())
	}
}

// A room measured twice over, which is how a flat with four identical bedrooms
// is quoted. The per-room measurement does not carry the multiplier: the
// expansion engine applies it and says so on the line.
func TestMeasureKeepsTheRoomCountOutOfTheMeasurement(t *testing.T) {
	room := hall()
	room.Count = 4
	m, err := room.Measure(Metric)
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	if m.FloorArea != 12_000 {
		t.Fatalf("floor area = %s, want the single-room figure 12.000", m.FloorArea.Trimmed())
	}
	if m.Count != 4 {
		t.Fatalf("count = %d, want 4", m.Count)
	}
}

func TestMeasureRefusesImpossibleRooms(t *testing.T) {
	cases := []struct {
		name string
		room Room
		want string
	}{
		{
			name: "openings larger than the wall they sit in",
			room: Room{Name: "Cupboard", Count: 1, Height: 500,
				Parts:    []Part{{Length: 1_000, Width: 1_000}},
				Openings: []Opening{{Count: 1, Width: 2_000, Height: 2_000, Deduct: true}}},
			want: "openings to deduct",
		},
		{
			name: "no dimensions at all",
			room: Room{Name: "Nowhere", Count: 1},
			want: "no dimensions",
		},
		{
			name: "a zero width",
			room: Room{Name: "Flat", Count: 1, Parts: []Part{{Length: 3_000, Width: 0}}},
			want: "length or width of zero",
		},
		{
			name: "a first part that shares an edge with nothing",
			room: Room{Name: "Odd", Count: 1, Parts: []Part{{Length: 3_000, Width: 3_000, JoinLength: 1_000}}},
			want: "cannot share an edge",
		},
		{
			name: "a shared edge longer than the part it belongs to",
			room: Room{Name: "Odd", Count: 1, Parts: []Part{
				{Length: 4_000, Width: 3_000},
				{Length: 2_000, Width: 2_000, JoinLength: 5_000}}},
			want: "longer than its own longest side",
		},
		{
			name: "no name",
			room: Room{Count: 1, Parts: []Part{{Length: 3_000, Width: 3_000}}},
			want: "needs a name",
		},
		{
			name: "a count of nothing",
			room: Room{Name: "Hall", Count: 0, Parts: []Part{{Length: 3_000, Width: 3_000}}},
			want: "count of 0",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := c.room.Measure(Metric)
			if err == nil {
				t.Fatal("the room measured without complaint")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

// A base measure that cannot be worked out is an error naming the room, never
// a zero. A quotation showing no plastering for a room with walls, and nothing
// to say why, is the worst thing this engine could produce.
func TestBaseMeasureFailsLoudlyRatherThanReturningZero(t *testing.T) {
	noHeight := Room{Name: "Terrace", Count: 1, Parts: []Part{{Length: 4_000, Width: 3_000}}}
	m, err := noHeight.Measure(Metric)
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	for _, base := range []BaseMeasure{BaseWallGrossArea, BaseWallNetArea} {
		got, _, _, err := m.Base(base)
		if err == nil {
			t.Fatalf("%s came back as %s with no height recorded", base, got.Trimmed())
		}
		if !strings.Contains(err.Error(), "no height recorded") {
			t.Fatalf("%s: error %q does not say the height is missing", base, err)
		}
	}
	for _, base := range []BaseMeasure{BaseOpeningArea, BaseOpeningCount} {
		if got, _, _, err := m.Base(base); err == nil {
			t.Fatalf("%s came back as %s with no openings recorded", base, got.Trimmed())
		}
	}
	if _, _, _, err := m.Base("wall_thickness"); err == nil {
		t.Fatal("an unknown base measure came back without complaint")
	}
}

func TestBaseMeasuresReturnTheRightUnits(t *testing.T) {
	m, err := hall().Measure(Metric)
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	cases := []struct {
		base BaseMeasure
		qty  Qty
		unit Unit
	}{
		{base: BaseFloorArea, qty: 12_000, unit: UnitSqm},
		{base: BaseCeilingArea, qty: 12_000, unit: UnitSqm},
		{base: BaseWallGrossArea, qty: 42_000, unit: UnitSqm},
		{base: BaseWallNetArea, qty: 36_510, unit: UnitSqm},
		{base: BasePerimeter, qty: 14_000, unit: UnitMetre},
		{base: BaseOpeningArea, qty: 5_490, unit: UnitSqm},
		{base: BaseOpeningCount, qty: 3_000, unit: UnitNumber},
		{base: BaseRoomCount, qty: 1_000, unit: UnitNumber},
	}
	for _, c := range cases {
		qty, unit, detail, err := m.Base(c.base)
		if err != nil {
			t.Errorf("%s: %v", c.base, err)
			continue
		}
		if qty != c.qty || unit != c.unit {
			t.Errorf("%s = %s %s, want %s %s", c.base, qty.Trimmed(), unit, c.qty.Trimmed(), c.unit)
		}
		if detail == "" {
			t.Errorf("%s came back with no explanation of how it was measured", c.base)
		}
		if c.base.Dimension() != unit.Dimension() {
			t.Errorf("%s says it is a %s but came back in %s", c.base, c.base.Dimension(), unit)
		}
	}
}
