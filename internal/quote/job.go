package quote

import (
	"fmt"
	"sort"
	"strings"
)

// Limits. Every one of them exists so a mistyped figure or a broken import
// cannot fill the disk or overflow the arithmetic, and every one is far beyond
// a renovation job a small contractor quotes.
const (
	MaxTextLen     = 300
	MaxLongTextLen = 2000
	MaxRoomCount   = 999
	MaxParts       = 12
	MaxOpenings    = 24
	MaxRooms       = 200
	MaxSelections  = 200
	MaxLines       = 4000
	MaxJobs        = 500
	MaxMilestones  = 24
	MaxTerms       = 30
	MaxRepeat      = 20
)

// Party is a name and the details that go on the quotation beside it.
type Party struct {
	Name    string `json:"name"`
	Contact string `json:"contact"`
	Address string `json:"address"`
	// Registration is the number the quotation has to carry where one applies
	// — a GSTIN in India, a TIN in the Philippines. The tool neither validates
	// it nor sends it anywhere; it prints what you typed.
	Registration string `json:"registration"`
}

func (p Party) validate(what string) error {
	if len(p.Name) > MaxTextLen || len(p.Contact) > MaxTextLen || len(p.Registration) > MaxTextLen {
		return fmt.Errorf("the %s details have a field longer than %d characters", what, MaxTextLen)
	}
	if len(p.Address) > MaxLongTextLen {
		return fmt.Errorf("the %s address is too long", what)
	}
	return nil
}

// TaxProfile is how this quotation handles GST in India or VAT in the
// Philippines.
//
// The tool ships no rate. The instruments are named below because they exist
// and can be cited; the rate that applies to a particular works contract, for
// a particular client, in a particular month, is set by notification and has
// been changed more than once, and a figure guessed here would be quoted on
// somebody's letterhead. So the rate is yours to enter, it is shown in the
// interface as unconfirmed until you confirm it, and a quotation with an
// unconfirmed rate is stamped DRAFT and will not issue.
type TaxProfile struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	// Instrument names the law the line comes under, where this tool can name
	// one with confidence. It never carries a rate, an HSN or SAC code, or a
	// notification number.
	Instrument string `json:"instrument"`
	// Rates is the rate charged on each kind of line, in basis points, as the
	// contractor has entered it. A works contract usually carries one rate on
	// the whole contract value, in which case the kinds are all set the same;
	// a supply-only quotation may differ, which is why they are separate.
	Rates map[LineKind]BasisPoints `json:"rates"`
	// Source is what the contractor checked: the notification, circular or
	// revenue memorandum, with its date, or their accountant's written advice.
	Source string `json:"source"`
	// Confirmed is the contractor's statement that the rates above are the
	// current ones for this work. Nothing in this tool sets it.
	Confirmed bool `json:"confirmed"`
	// ReverseCharge records, for the quotation's own note, that the client
	// accounts for the tax rather than the contractor. The tool does not work
	// out whether that is so.
	ReverseCharge bool   `json:"reverseCharge"`
	Note          string `json:"note"`
}

// CheckNote is the sentence the interface and the printed quotation both show
// against an unconfirmed tax rate. It is one string so there is one wording.
const CheckNote = "Check current rules: this tool ships no tax rate. The rate on a works contract is set by notification and has changed; confirm it for this work, this client and this month before the quotation goes out."

// TaxProfiles are the starting points the interface offers. Each names the law
// and carries no rate at all.
func TaxProfiles() []TaxProfile {
	return []TaxProfile{
		{
			Code: "in-gst", Label: "GST — India",
			Instrument: "Central Goods and Services Tax Act, 2017, with the State or Union Territory GST Act " +
				"(or the Integrated Goods and Services Tax Act, 2017 on an inter-State supply). " +
				"A works contract is defined in section 2(119) of the CGST Act and is treated as a supply of services " +
				"by paragraph 6(a) of Schedule II to that Act. The rate itself comes from the rate notifications, " +
				"which this tool does not reproduce.",
			Rates: map[LineKind]BasisPoints{},
			Note:  CheckNote,
		},
		{
			Code: "ph-vat", Label: "VAT — Philippines",
			Instrument: "National Internal Revenue Code of 1997, as amended — value-added tax on the sale of services " +
				"under section 108. Whether you charge it at all depends on your registration: a non-VAT taxpayer " +
				"charges no VAT and may instead be liable to the percentage tax under section 116. " +
				"This tool reproduces no rate and no threshold.",
			Rates: map[LineKind]BasisPoints{},
			Note:  CheckNote,
		},
		{
			Code: "none", Label: "No tax line on this quotation",
			Instrument: "No tax is added. Use this when you are not registered, or when the client accounts for the tax. " +
				"It is a statement about this quotation, not a finding about your liability.",
			Rates:     map[LineKind]BasisPoints{},
			Confirmed: false,
			Note:      "Confirm that no tax line is right for this work before the quotation goes out.",
		},
	}
}

// RateFor is the tax rate on one kind of line.
func (t TaxProfile) RateFor(kind LineKind) BasisPoints {
	if t.Rates == nil {
		return 0
	}
	return t.Rates[kind]
}

// Charges reports whether any tax rate is above zero.
func (t TaxProfile) Charges() bool {
	for _, rate := range t.Rates {
		if rate > 0 {
			return true
		}
	}
	return false
}

func (t TaxProfile) validate() error {
	if len(t.Label) > MaxTextLen || len(t.Source) > MaxTextLen {
		return fmt.Errorf("the tax details have a field longer than %d characters", MaxTextLen)
	}
	if len(t.Instrument) > MaxLongTextLen || len(t.Note) > MaxLongTextLen {
		return fmt.Errorf("the tax note is too long")
	}
	for kind, rate := range t.Rates {
		if _, err := ParseLineKind(string(kind)); err != nil {
			return fmt.Errorf("tax rate: %w", err)
		}
		if rate < 0 || rate > MaxBasisPoints {
			return fmt.Errorf("the tax rate on %s is outside 0 to 100 per cent", kind)
		}
	}
	if t.Confirmed && strings.TrimSpace(t.Source) == "" {
		return fmt.Errorf("the tax rate cannot be confirmed without saying what you checked it against")
	}
	return nil
}

// Milestone is one step of the timeline printed with the quotation.
type Milestone struct {
	Label string `json:"label"`
	When  string `json:"when"`
}

// Selection is one work package applied to some or all of the rooms.
type Selection struct {
	PackageCode string `json:"packageCode"`
	// Rooms names the rooms this package applies to. Empty means every room on
	// the job — convenient, and the expansion still lists each room separately
	// so nothing is hidden inside a single line.
	Rooms []string `json:"rooms"`
	// Times is how many coats, or whatever the package calls a repeat. One
	// unless the package has a repeat label.
	Times int    `json:"times"`
	Note  string `json:"note"`
}

// JobStatus is draft until the contractor issues the quotation, and returns to
// draft the moment anything behind it changes.
type JobStatus string

const (
	StatusDraft  JobStatus = "draft"
	StatusIssued JobStatus = "issued"
)

// Job is one quotation.
type Job struct {
	Ref      string     `json:"ref"`
	QuotedOn string     `json:"quotedOn"`
	Client   Party      `json:"client"`
	Site     string     `json:"site"`
	Scope    string     `json:"scope"`
	System   UnitSystem `json:"system"`
	// ValidDays is how long the quotation stands, printed on it.
	ValidDays  int         `json:"validDays"`
	Rooms      []Room      `json:"rooms"`
	Selections []Selection `json:"selections"`
	Tax        TaxProfile  `json:"tax"`
	// AdvanceBP is the advance the quotation asks for, as a share of the
	// total, in basis points.
	AdvanceBP BasisPoints `json:"advanceBP"`
	Timeline  []Milestone `json:"timeline"`
	Terms     []string    `json:"terms"`
	Status    JobStatus   `json:"status"`
	IssuedOn  string      `json:"issuedOn"`
}

// NewJob starts a quotation with the tool's own default terms, which are a
// starting point in plain words and not a form of contract.
func NewJob(ref string) Job {
	return Job{
		Ref:        ref,
		System:     Metric,
		ValidDays:  15,
		Status:     StatusDraft,
		Tax:        TaxProfiles()[0],
		AdvanceBP:  0,
		Rooms:      []Room{},
		Selections: []Selection{},
		Timeline:   []Milestone{},
		Terms:      append([]string{}, DefaultTerms...),
	}
}

// DefaultTerms are plain-language starting points the contractor edits. They
// are this tool's wording, not a model contract, and nothing here has been
// drafted or reviewed by a lawyer.
var DefaultTerms = []string{
	"Quantities are derived from the dimensions recorded on this quotation. If the measurements on site differ, the quantities and the price change with them.",
	"Rates hold for the validity period shown. Material prices move; after that date the quotation is re-priced.",
	"Anything not listed as a work package on this quotation is not included in it.",
	"The balance is payable on completion of the work covered by this quotation.",
	"This is a quotation, not an invoice. No tax is payable on it.",
}

// Normalise fills in what a job needs to be worked with, without changing a
// figure the contractor typed.
func (j *Job) Normalise() {
	if j.System == "" {
		j.System = Metric
	}
	if j.Status == "" {
		j.Status = StatusDraft
	}
	if j.Rooms == nil {
		j.Rooms = []Room{}
	}
	if j.Selections == nil {
		j.Selections = []Selection{}
	}
	if j.Timeline == nil {
		j.Timeline = []Milestone{}
	}
	if j.Terms == nil {
		j.Terms = []string{}
	}
	if j.Tax.Rates == nil {
		j.Tax.Rates = map[LineKind]BasisPoints{}
	}
	for index := range j.Rooms {
		if j.Rooms[index].Count < 1 {
			j.Rooms[index].Count = 1
		}
		if j.Rooms[index].Openings == nil {
			j.Rooms[index].Openings = []Opening{}
		}
		if j.Rooms[index].Parts == nil {
			j.Rooms[index].Parts = []Part{}
		}
	}
	for index := range j.Selections {
		if j.Selections[index].Times < 1 {
			j.Selections[index].Times = 1
		}
		if j.Selections[index].Rooms == nil {
			j.Selections[index].Rooms = []string{}
		}
	}
}

// Validate checks the whole job before anything is derived from it.
func (j Job) Validate() error {
	if strings.TrimSpace(j.Ref) == "" {
		return fmt.Errorf("a quotation needs a reference")
	}
	if len(j.Ref) > MaxTextLen {
		return fmt.Errorf("the quotation reference is too long")
	}
	if _, err := ParseUnitSystem(string(j.System)); err != nil {
		return err
	}
	if err := j.Client.validate("client"); err != nil {
		return err
	}
	if len(j.Site) > MaxTextLen || len(j.QuotedOn) > MaxTextLen || len(j.IssuedOn) > MaxTextLen {
		return fmt.Errorf("a job field is longer than %d characters", MaxTextLen)
	}
	if len(j.Scope) > MaxLongTextLen {
		return fmt.Errorf("the scope note is too long")
	}
	if j.ValidDays < 0 || j.ValidDays > 3650 {
		return fmt.Errorf("the validity period must be between 0 and 3650 days")
	}
	if j.AdvanceBP < 0 || j.AdvanceBP > MaxBasisPoints {
		return fmt.Errorf("the advance must be between 0 and 100 per cent")
	}
	if err := j.Tax.validate(); err != nil {
		return err
	}
	if len(j.Rooms) > MaxRooms {
		return fmt.Errorf("a job cannot hold more than %d rooms", MaxRooms)
	}
	if len(j.Selections) > MaxSelections {
		return fmt.Errorf("a job cannot hold more than %d work packages", MaxSelections)
	}
	if len(j.Timeline) > MaxMilestones {
		return fmt.Errorf("the timeline cannot hold more than %d steps", MaxMilestones)
	}
	if len(j.Terms) > MaxTerms {
		return fmt.Errorf("the terms cannot hold more than %d points", MaxTerms)
	}
	for _, milestone := range j.Timeline {
		if len(milestone.Label) > MaxTextLen || len(milestone.When) > MaxTextLen {
			return fmt.Errorf("a timeline step is too long")
		}
	}
	for _, term := range j.Terms {
		if len(term) > MaxLongTextLen {
			return fmt.Errorf("a term is too long")
		}
	}

	seen := map[string]bool{}
	for _, room := range j.Rooms {
		if err := room.Validate(j.System); err != nil {
			return err
		}
		name := strings.ToLower(strings.TrimSpace(room.Name))
		if seen[name] {
			return fmt.Errorf("there are two rooms called %q; give them different names so the quotation can tell them apart", room.Name)
		}
		seen[name] = true
	}

	for _, selection := range j.Selections {
		pkg, err := FindPackage(selection.PackageCode)
		if err != nil {
			return err
		}
		if selection.Times < 1 || selection.Times > MaxRepeat {
			return fmt.Errorf("%s has a repeat of %d; it must be between 1 and %d", pkg.Name, selection.Times, MaxRepeat)
		}
		if selection.Times > 1 && pkg.RepeatLabel == "" {
			return fmt.Errorf("%s cannot be repeated: it is done once", pkg.Name)
		}
		if len(selection.Note) > MaxLongTextLen {
			return fmt.Errorf("the note on %s is too long", pkg.Name)
		}
		for _, name := range selection.Rooms {
			if !seen[strings.ToLower(strings.TrimSpace(name))] {
				return fmt.Errorf("%s is set against a room called %q, which is not on this job", pkg.Name, name)
			}
		}
	}
	return nil
}

// RoomsFor resolves which rooms a selection covers, in the order they were
// measured. An empty list means every room.
func (j Job) RoomsFor(selection Selection) []Room {
	if len(selection.Rooms) == 0 {
		return j.Rooms
	}
	wanted := map[string]bool{}
	for _, name := range selection.Rooms {
		wanted[strings.ToLower(strings.TrimSpace(name))] = true
	}
	out := []Room{}
	for _, room := range j.Rooms {
		if wanted[strings.ToLower(strings.TrimSpace(room.Name))] {
			out = append(out, room)
		}
	}
	return out
}

// RoomNames lists the rooms, for the interface's pickers.
func (j Job) RoomNames() []string {
	out := make([]string, 0, len(j.Rooms))
	for _, room := range j.Rooms {
		out = append(out, room.Name)
	}
	return out
}

// Clone deep-copies a quotation.
//
// A shallow copy of a Job shares its rooms, its openings and its tax rates with
// the original, so a caller that copied one and then edited a dimension would
// be editing the stored quotation too — and the check that unissues a changed
// quotation would see nothing to compare against. Storage hands out copies and
// keeps copies.
func (j Job) Clone() Job {
	// Every list is made with make, never with append onto a nil slice:
	// appending nothing to nil gives nil back, which encodes as null and turns
	// every list in the interface into something that cannot be added to.
	out := j
	out.Rooms = make([]Room, len(j.Rooms))
	for index, room := range j.Rooms {
		parts := make([]Part, len(room.Parts))
		copy(parts, room.Parts)
		openings := make([]Opening, len(room.Openings))
		copy(openings, room.Openings)
		room.Parts, room.Openings = parts, openings
		out.Rooms[index] = room
	}
	out.Selections = make([]Selection, len(j.Selections))
	for index, selection := range j.Selections {
		rooms := make([]string, len(selection.Rooms))
		copy(rooms, selection.Rooms)
		selection.Rooms = rooms
		out.Selections[index] = selection
	}
	out.Timeline = make([]Milestone, len(j.Timeline))
	copy(out.Timeline, j.Timeline)
	out.Terms = make([]string, len(j.Terms))
	copy(out.Terms, j.Terms)
	out.Tax.Rates = map[LineKind]BasisPoints{}
	for kind, rate := range j.Tax.Rates {
		out.Tax.Rates[kind] = rate
	}
	return out
}

// Document is everything the tool holds: the contractor's own details, their
// rate card, their norms, and their quotations. It is one JSON file on their
// own machine.
type Document struct {
	Contractor Party    `json:"contractor"`
	Footer     string   `json:"footer"`
	Rates      RateCard `json:"rates"`
	Norms      NormSet  `json:"norms"`
	Jobs       []Job    `json:"jobs"`
	CurrentRef string   `json:"currentRef"`
}

// NewDocument starts an empty document with the rate card and the norms file
// laid out and unfilled.
func NewDocument() *Document {
	return &Document{
		Rates: NewRateCard("INR"),
		Norms: NewNormSet(),
		Jobs:  []Job{},
	}
}

// Normalise brings a loaded document up to date with the shipped catalogue
// without touching anything the contractor has typed.
func (d *Document) Normalise() {
	d.Rates.Normalise()
	d.Norms.Normalise()
	if d.Jobs == nil {
		d.Jobs = []Job{}
	}
	for index := range d.Jobs {
		d.Jobs[index].Normalise()
	}
	if d.CurrentRef != "" && d.FindJob(d.CurrentRef) == nil {
		d.CurrentRef = ""
	}
	if d.CurrentRef == "" && len(d.Jobs) > 0 {
		d.CurrentRef = d.Jobs[0].Ref
	}
}

// CopyJob returns a deep copy of one quotation for a caller that is going to
// read it or edit it. A miss is a miss: the caller reports it rather than
// quietly working on an empty job.
func (d *Document) CopyJob(ref string) (Job, bool) {
	found := d.FindJob(ref)
	if found == nil {
		return Job{}, false
	}
	return found.Clone(), true
}

// FindJob returns a pointer to one quotation, or nil, for the tool's own
// in-place edits. Anything that hands a quotation outside this package uses
// CopyJob.
func (d *Document) FindJob(ref string) *Job {
	for index := range d.Jobs {
		if d.Jobs[index].Ref == ref {
			return &d.Jobs[index]
		}
	}
	return nil
}

// PutJob saves a quotation, adding it if the reference is new.
//
// Any change to an issued quotation returns it to draft, and the interface
// says so. A quotation that has gone to a client and then been changed behind
// its reference is how a contractor ends up arguing about which version was
// agreed.
func (d *Document) PutJob(job Job) error {
	job = job.Clone()
	job.Normalise()
	if err := job.Validate(); err != nil {
		return err
	}
	for index := range d.Jobs {
		if d.Jobs[index].Ref == job.Ref {
			if d.Jobs[index].Status == StatusIssued && job.Status == StatusIssued && !sameQuotation(d.Jobs[index], job) {
				job.Status = StatusDraft
				job.IssuedOn = ""
			}
			d.Jobs[index] = job
			d.CurrentRef = job.Ref
			return nil
		}
	}
	if len(d.Jobs) >= MaxJobs {
		return fmt.Errorf("this tool holds at most %d quotations; archive the file and start a new one", MaxJobs)
	}
	d.Jobs = append(d.Jobs, job)
	d.CurrentRef = job.Ref
	return nil
}

// sameQuotation compares the parts of a job that a client would read, so that
// fixing a typo in a note does not unissue a quotation but changing a
// dimension does.
func sameQuotation(a, b Job) bool {
	if a.System != b.System || a.AdvanceBP != b.AdvanceBP || len(a.Rooms) != len(b.Rooms) ||
		len(a.Selections) != len(b.Selections) {
		return false
	}
	for index := range a.Rooms {
		left, right := a.Rooms[index], b.Rooms[index]
		if left.Name != right.Name || left.Count != right.Count || left.Height != right.Height ||
			len(left.Parts) != len(right.Parts) || len(left.Openings) != len(right.Openings) {
			return false
		}
		for i := range left.Parts {
			if left.Parts[i] != right.Parts[i] {
				return false
			}
		}
		for i := range left.Openings {
			if left.Openings[i] != right.Openings[i] {
				return false
			}
		}
	}
	for index := range a.Selections {
		left, right := a.Selections[index], b.Selections[index]
		if left.PackageCode != right.PackageCode || left.Times != right.Times || len(left.Rooms) != len(right.Rooms) {
			return false
		}
		for i := range left.Rooms {
			if left.Rooms[i] != right.Rooms[i] {
				return false
			}
		}
	}
	return a.Tax.Confirmed == b.Tax.Confirmed && sameRates(a.Tax.Rates, b.Tax.Rates)
}

func sameRates(a, b map[LineKind]BasisPoints) bool {
	keys := map[LineKind]bool{}
	for key := range a {
		keys[key] = true
	}
	for key := range b {
		keys[key] = true
	}
	for key := range keys {
		if a[key] != b[key] {
			return false
		}
	}
	return true
}

// RemoveJob deletes a quotation, reporting a miss.
func (d *Document) RemoveJob(ref string) error {
	for index := range d.Jobs {
		if d.Jobs[index].Ref == ref {
			d.Jobs = append(d.Jobs[:index], d.Jobs[index+1:]...)
			if d.CurrentRef == ref {
				d.CurrentRef = ""
				if len(d.Jobs) > 0 {
					d.CurrentRef = d.Jobs[0].Ref
				}
			}
			return nil
		}
	}
	return fmt.Errorf("there is no quotation with the reference %q", ref)
}

// JobRefs lists the quotations, newest reference last as they were entered.
func (d *Document) JobRefs() []string {
	out := make([]string, 0, len(d.Jobs))
	for _, job := range d.Jobs {
		out = append(out, job.Ref)
	}
	sort.Strings(out)
	return out
}
