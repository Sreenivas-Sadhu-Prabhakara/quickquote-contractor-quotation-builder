package quote

import (
	"fmt"
	"strings"
)

// BaseMeasure names the measurement a work package is quantified against. It
// is the first step of every derivation on the printed quotation: before any
// factor or wastage, a line starts from one of these, measured off the room.
type BaseMeasure string

const (
	// BaseFloorArea is the footprint, used for tiling, screed and flooring.
	BaseFloorArea BaseMeasure = "floor_area"
	// BaseCeilingArea equals the footprint, used for ceiling finishes.
	BaseCeilingArea BaseMeasure = "ceiling_area"
	// BaseWallGrossArea is the wall run times the height, with nothing taken
	// out — what a plasterer measures before anybody argues about openings.
	BaseWallGrossArea BaseMeasure = "wall_gross_area"
	// BaseWallNetArea is the gross wall area less the openings marked for
	// deduction.
	BaseWallNetArea BaseMeasure = "wall_net_area"
	// BasePerimeter is the wall run at floor level, used for skirting and
	// cornice.
	BasePerimeter BaseMeasure = "perimeter"
	// BaseOpeningArea is the area of the openings themselves, used for
	// shutters, grills and glazing.
	BaseOpeningArea BaseMeasure = "opening_area"
	// BaseOpeningCount counts the openings, used for frames and fittings.
	BaseOpeningCount BaseMeasure = "opening_count"
	// BaseRoomCount counts the rooms, used for anything priced per room.
	BaseRoomCount BaseMeasure = "room_count"
)

// Label names the base measure in the words a contractor uses.
func (b BaseMeasure) Label() string {
	switch b {
	case BaseFloorArea:
		return "floor area"
	case BaseCeilingArea:
		return "ceiling area"
	case BaseWallGrossArea:
		return "wall area, gross"
	case BaseWallNetArea:
		return "wall area, net of openings"
	case BasePerimeter:
		return "wall run (perimeter)"
	case BaseOpeningArea:
		return "opening area"
	case BaseOpeningCount:
		return "number of openings"
	case BaseRoomCount:
		return "number of rooms"
	}
	return string(b)
}

// AllBaseMeasures lists the base measures, for the interface.
func AllBaseMeasures() []BaseMeasure {
	return []BaseMeasure{BaseFloorArea, BaseCeilingArea, BaseWallGrossArea, BaseWallNetArea,
		BasePerimeter, BaseOpeningArea, BaseOpeningCount, BaseRoomCount}
}

// Dimension says which kind of unit a base measure comes out in, so the engine
// can refuse a package whose factor is expressed per square metre against a
// base measured in metres.
func (b BaseMeasure) Dimension() Dimension {
	switch b {
	case BasePerimeter:
		return DimLength
	case BaseOpeningCount, BaseRoomCount:
		return DimCount
	default:
		return DimArea
	}
}

// Part is one rectangle of a room's footprint.
//
// A room that is not a rectangle is given as several rectangles. JoinLength is
// the length of the edge each part shares with the parts already laid down,
// and it is what makes the wall run come out right: two 3×4 rooms joined along
// a full 3-long edge enclose 24 of area behind 22 of wall, not 28.
//
// shortcut: parts are assumed to join along straight full edges, which covers
// the L, T and U footprints a finishing contractor meets. A curved or
// splay-walled room is measured outside this tool and entered as a single part
// with the measured area and wall run.
type Part struct {
	Label      string `json:"label"`
	Length     Qty    `json:"length"`
	Width      Qty    `json:"width"`
	JoinLength Qty    `json:"joinLength"`
}

// Opening is a door, window or other hole in the wall, with however many of
// that size there are.
//
// Deduct is the contractor's call, not this tool's. Measurement practice
// differs on whether a small opening comes out of the plastering or painting
// area at all, and the threshold below which it does not is a convention of
// the trade and of the contract, so the tool asks instead of assuming. The
// standard to read before deciding, in India, is IS 1200 — the method of
// measurement of building and civil engineering works — and this tool quotes
// no figure from it.
type Opening struct {
	Label  string `json:"label"`
	Count  int    `json:"count"`
	Width  Qty    `json:"width"`
	Height Qty    `json:"height"`
	Deduct bool   `json:"deduct"`
}

// Room is a measured space. Count is how many identical ones there are, so
// four identical bedrooms are measured once.
type Room struct {
	Name     string    `json:"name"`
	Count    int       `json:"count"`
	Height   Qty       `json:"height"`
	Parts    []Part    `json:"parts"`
	Openings []Opening `json:"openings"`
	Note     string    `json:"note"`
}

// Measures holds everything derived from one room's dimensions, per single
// room, with the units it is in. The engine multiplies by Room.Count and says
// so on the line, rather than hiding the multiplier in here.
type Measures struct {
	Room          string `json:"room"`
	Count         int    `json:"count"`
	LengthUnit    Unit   `json:"lengthUnit"`
	AreaUnit      Unit   `json:"areaUnit"`
	FloorArea     Qty    `json:"floorArea"`
	Perimeter     Qty    `json:"perimeter"`
	Height        Qty    `json:"height"`
	WallGrossArea Qty    `json:"wallGrossArea"`
	OpeningArea   Qty    `json:"openingArea"`
	DeductedArea  Qty    `json:"deductedArea"`
	KeptArea      Qty    `json:"keptArea"`
	WallNetArea   Qty    `json:"wallNetArea"`
	OpeningCount  int    `json:"openingCount"`
	// Working is the derivation, one line per step, shown in the interface so
	// the contractor can check the arithmetic against the plan.
	Working []string `json:"working"`
}

// Validate checks a room's shape well enough to store it.
//
// It deliberately allows a dimension of zero. A contractor adds a room and then
// types its length, and a tool that refused to hold the half-typed room would
// be unusable; the quotation reports the blank dimension as a blocking problem
// instead, and Measure refuses to derive anything from it. What Validate will
// not hold is a room whose shape makes no sense at all — no name, a count of
// nothing, more parts than this tool carries, or a part sharing an edge longer
// than its own longest side.
func (r Room) Validate(system UnitSystem) error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("a room needs a name")
	}
	if len(r.Name) > MaxTextLen {
		return fmt.Errorf("the name of room %.20q is too long", r.Name)
	}
	if r.Count < 1 || r.Count > MaxRoomCount {
		return fmt.Errorf("room %q has a count of %d; it must be between 1 and %d", r.Name, r.Count, MaxRoomCount)
	}
	if len(r.Parts) > MaxParts {
		return fmt.Errorf("room %q has more than %d parts", r.Name, MaxParts)
	}
	if r.Height < 0 || r.Height > MaxQty {
		return fmt.Errorf("room %q has an impossible height", r.Name)
	}
	for index, part := range r.Parts {
		if part.Length > MaxQty || part.Width > MaxQty {
			return fmt.Errorf("part %d of room %q is beyond this tool's size limit", index+1, r.Name)
		}
		longest := part.Length
		if part.Width > longest {
			longest = part.Width
		}
		if index == 0 {
			if part.JoinLength != 0 {
				return fmt.Errorf("the first part of room %q cannot share an edge with anything: leave the join at zero", r.Name)
			}
			continue
		}
		if part.JoinLength < 0 || part.JoinLength > longest {
			return fmt.Errorf("part %d of room %q shares an edge of %s %s, which is longer than its own longest side (%s %s)",
				index+1, r.Name, part.JoinLength.Trimmed(), system.Length(), longest.Trimmed(), system.Length())
		}
	}
	if len(r.Openings) > MaxOpenings {
		return fmt.Errorf("room %q has more than %d opening entries", r.Name, MaxOpenings)
	}
	for index, opening := range r.Openings {
		if opening.Count < 1 || opening.Count > MaxRoomCount {
			return fmt.Errorf("opening %d of room %q has a count of %d", index+1, r.Name, opening.Count)
		}
		if opening.Width > MaxQty || opening.Height > MaxQty {
			return fmt.Errorf("opening %d of room %q is beyond this tool's size limit", index+1, r.Name)
		}
	}
	return nil
}

// measurable checks that every dimension needed to derive a quantity has
// actually been typed in. A blank dimension stops the room being measured and
// is reported by name; it is never taken as nought and quantified away.
func (r Room) measurable() error {
	if len(r.Parts) == 0 {
		return fmt.Errorf("room %q has no dimensions: give it at least one length and width", r.Name)
	}
	for index, part := range r.Parts {
		if part.Length <= 0 || part.Width <= 0 {
			return fmt.Errorf("part %d of room %q has a length or width of zero", index+1, r.Name)
		}
	}
	for index, opening := range r.Openings {
		if opening.Width <= 0 || opening.Height <= 0 {
			return fmt.Errorf("opening %d of room %q has a width or height of zero", index+1, r.Name)
		}
	}
	return nil
}

// Measure derives every measurement from a room's dimensions.
//
// It fails rather than return a comfortable number: openings larger than the
// wall they sit in mean a dimension was typed wrongly, and a wall area of zero
// reported as a fact would be quoted, invoiced and built.
func (r Room) Measure(system UnitSystem) (Measures, error) {
	if err := r.Validate(system); err != nil {
		return Measures{}, err
	}
	if err := r.measurable(); err != nil {
		return Measures{}, err
	}
	length, area := system.Length(), system.Area()
	m := Measures{Room: r.Name, Count: r.Count, LengthUnit: length, AreaUnit: area, Height: r.Height}

	for index, part := range r.Parts {
		partArea := Area(part.Length, part.Width)
		partRun := 2 * (part.Length + part.Width)
		m.FloorArea += partArea
		m.Perimeter += partRun - 2*part.JoinLength
		label := part.Label
		if label == "" {
			label = fmt.Sprintf("part %d", index+1)
		}
		step := fmt.Sprintf("%s: %s × %s %s = %s %s, wall run %s %s",
			label, part.Length.Trimmed(), part.Width.Trimmed(), length,
			partArea.Trimmed(), area, partRun.Trimmed(), length)
		if part.JoinLength > 0 {
			step += fmt.Sprintf(" less 2 × %s %s shared edge", part.JoinLength.Trimmed(), length)
		}
		m.Working = append(m.Working, step)
	}
	if m.Perimeter <= 0 {
		return Measures{}, fmt.Errorf("room %q works out to a wall run of %s %s: check the shared edges between its parts",
			r.Name, m.Perimeter.Trimmed(), length)
	}
	if len(r.Parts) > 1 {
		m.Working = append(m.Working, fmt.Sprintf("floor area %s %s over %d parts, wall run %s %s",
			m.FloorArea.Trimmed(), area, len(r.Parts), m.Perimeter.Trimmed(), length))
	}

	m.WallGrossArea = Area(m.Perimeter, r.Height)
	if r.Height > 0 {
		m.Working = append(m.Working, fmt.Sprintf("wall area gross: wall run %s %s × height %s %s = %s %s",
			m.Perimeter.Trimmed(), length, r.Height.Trimmed(), length, m.WallGrossArea.Trimmed(), area))
	}

	for index, opening := range r.Openings {
		each := Area(opening.Width, opening.Height)
		total := each * Qty(opening.Count)
		m.OpeningArea += total
		m.OpeningCount += opening.Count
		if opening.Deduct {
			m.DeductedArea += total
		} else {
			m.KeptArea += total
		}
		label := opening.Label
		if label == "" {
			label = fmt.Sprintf("opening %d", index+1)
		}
		verb := "not deducted from the wall area"
		if opening.Deduct {
			verb = "deducted from the wall area"
		}
		m.Working = append(m.Working, fmt.Sprintf("%s: %d × (%s × %s %s) = %s %s, %s",
			label, opening.Count, opening.Width.Trimmed(), opening.Height.Trimmed(), length,
			total.Trimmed(), area, verb))
	}

	if r.Height > 0 && m.DeductedArea > m.WallGrossArea {
		return Measures{}, fmt.Errorf("room %q has %s %s of openings to deduct from %s %s of wall: check the dimensions",
			r.Name, m.DeductedArea.Trimmed(), area, m.WallGrossArea.Trimmed(), area)
	}
	m.WallNetArea = m.WallGrossArea - m.DeductedArea
	if m.DeductedArea > 0 {
		m.Working = append(m.Working, fmt.Sprintf("wall area net: %s − %s = %s %s",
			m.WallGrossArea.Trimmed(), m.DeductedArea.Trimmed(), m.WallNetArea.Trimmed(), area))
	}
	return m, nil
}

// Base returns one base measure for a single room, with the unit it is in.
//
// A wall measurement from a room whose height nobody recorded is an error, not
// a zero: the quotation would otherwise show no plastering at all for a room
// that plainly has walls, and nothing on the page would say why.
func (m Measures) Base(base BaseMeasure) (Qty, Unit, string, error) {
	switch base {
	case BaseFloorArea:
		return m.FloorArea, m.AreaUnit, fmt.Sprintf("floor area %s %s", m.FloorArea.Trimmed(), m.AreaUnit), nil
	case BaseCeilingArea:
		return m.FloorArea, m.AreaUnit, fmt.Sprintf("ceiling area %s %s (the footprint)", m.FloorArea.Trimmed(), m.AreaUnit), nil
	case BaseWallGrossArea, BaseWallNetArea:
		if m.Height <= 0 {
			return 0, "", "", fmt.Errorf("room %q has no height recorded, so its wall area cannot be worked out", m.Room)
		}
		if base == BaseWallGrossArea {
			return m.WallGrossArea, m.AreaUnit, fmt.Sprintf("wall run %s %s × height %s %s = %s %s gross",
				m.Perimeter.Trimmed(), m.LengthUnit, m.Height.Trimmed(), m.LengthUnit, m.WallGrossArea.Trimmed(), m.AreaUnit), nil
		}
		detail := fmt.Sprintf("wall run %s %s × height %s %s = %s %s gross, less %s %s of openings = %s %s net",
			m.Perimeter.Trimmed(), m.LengthUnit, m.Height.Trimmed(), m.LengthUnit,
			m.WallGrossArea.Trimmed(), m.AreaUnit, m.DeductedArea.Trimmed(), m.AreaUnit,
			m.WallNetArea.Trimmed(), m.AreaUnit)
		return m.WallNetArea, m.AreaUnit, detail, nil
	case BasePerimeter:
		return m.Perimeter, m.LengthUnit, fmt.Sprintf("wall run %s %s", m.Perimeter.Trimmed(), m.LengthUnit), nil
	case BaseOpeningArea:
		if m.OpeningCount == 0 {
			return 0, "", "", fmt.Errorf("room %q has no openings recorded, so there is no opening area to price", m.Room)
		}
		return m.OpeningArea, m.AreaUnit, fmt.Sprintf("%d openings, %s %s in all", m.OpeningCount, m.OpeningArea.Trimmed(), m.AreaUnit), nil
	case BaseOpeningCount:
		if m.OpeningCount == 0 {
			return 0, "", "", fmt.Errorf("room %q has no openings recorded, so there is nothing to price per opening", m.Room)
		}
		return Qty(m.OpeningCount) * Qty(QtyScale), UnitNumber, fmt.Sprintf("%d openings", m.OpeningCount), nil
	case BaseRoomCount:
		return Qty(QtyScale), UnitNumber, "1 room", nil
	}
	return 0, "", "", fmt.Errorf("%q is not a base measure this tool knows", base)
}
