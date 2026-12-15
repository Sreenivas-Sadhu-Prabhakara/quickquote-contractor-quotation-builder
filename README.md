# QuickQuote — Contractor Quotation Builder

A free, single-binary tool that turns a contractor's **measured rooms** into a **priced quotation**:
dimensions in, material and labour quantities out, against the contractor's **own** rate card — with
the measurement, the consumption figure and the wastage printed **beside every line**, so the answer
to "how did you get that number?" is already on the page.

It runs on your own machine, serves a small web interface from the binary itself, and keeps
everything in one local JSON file. It makes **no outbound network connection of any kind**.

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source
software for micro and small businesses in India and the Philippines.

## What it does

A small contractor loses jobs by quoting slowly, and loses money by quoting inconsistently. The slow
part is the arithmetic: a flat with seven rooms, five trades and twenty materials is two evenings of
a calculator and a notebook. The expensive part is that the notebook is never the same twice.

**The quantity expansion engine is the tool.** You measure each room once — length, width, height,
and the doors and windows in it — and pick the trades. The engine works out, for every room and
every trade:

- the **base measurement** it is quantified against: the floor area, the ceiling area, the wall area
  gross or net of openings, the wall run, the opening area, or a count;
- the **quantity of each material and each labour item** that comes out of it, using the consumption
  and coverage figures from **your** norms file;
- the **wastage**, added to the material it belongs to and to nothing else;
- the **price**, from **your** rate card — rounded once, at the line.

A room that is not a rectangle is entered as several rectangles, each with the length of the edge it
shares with what is already there. Two 3 × 4 rooms joined along a full 3-long edge enclose 24 of
floor behind **22** of wall, not 28, and the tool knows the difference.

### Every line shows its working

```
 5  Floor tile                                              9.677   sqm   650.00   6,290.05
    floor area 8.96 sqm · + 8% wastage (0.717 sqm) = 9.677 sqm · at 650.00 per sqm = 6290.05
```

That line is printed on the quotation the client gets, not buried in the tool. A contractor who can
show where a quantity came from does not argue about it twice.

### What it will not do

**It will not price a figure it has not been given.** A missing consumption norm, a missing wastage
allowance, a missing rate or a missing dimension stops that line, names what is missing, and asks the
question — and the line is listed on screen and on the printed sheet as **not priced**. It is never
quietly valued at nothing. If *no* line could be priced, there is **no total at all**: a tidy
`0.00` where a total should be is the most dangerous thing a quotation tool can print.

### The quotation itself

A print-ready A4 page the browser turns into a PDF — your details, the client's, the line items with
their derivations, the totals, the tax bands, the advance and balance, the timeline and the terms.
There is no PDF library in this tool and there is not going to be one: the browser already has one,
and it prints what you see.

## Who it's for

Finishing, renovation and small-build contractors in **India** and the **Philippines** — the ones who
quote from a tape measure and a WhatsApp message, who buy tile by the square metre and cement by the
bag, and who do not have an estimator. It works in **metres and square metres** or in **feet and
square feet**, and converts exactly between a job measured in feet and a rate card priced per square
metre.

## The named rules it implements

This tool implements **no rate**. These are the instruments it names, and what it does about each.

| Rule or figure | What this tool does | Instrument, where one can be named |
| --- | --- | --- |
| GST on a works contract (India) | Ships **no rate**. You enter it, say what you checked it against, and confirm it. Until you do, the quotation is stamped DRAFT and will not issue. | **Central Goods and Services Tax Act, 2017**, with the State or UT GST Act, or the **Integrated Goods and Services Tax Act, 2017** on an inter-State supply. "Works contract" is defined in **section 2(119)** of the CGST Act and is treated as a supply of **services** by **paragraph 6(a) of Schedule II**. The rate comes from the rate notifications, which this tool does not reproduce. |
| VAT on services (Philippines) | Ships **no rate**. Same gate. | **National Internal Revenue Code of 1997, as amended** — VAT on the sale of services under **section 108**. Whether you charge it at all depends on your registration: a non-VAT taxpayer charges none and may instead be liable to the percentage tax under **section 116**. |
| No tax line | A deliberate choice you confirm, not a silent default. | — |
| Deducting openings from a plastered or painted wall area | **You** mark each opening deduct / do not deduct. The tool holds **no threshold** and applies none. | The method of measurement to read before deciding, in India, is **IS 1200** (method of measurement of building and civil engineering works). This tool quotes **no figure** from it. |
| Tile wastage, mortar wastage, board wastage | Shipped **empty**, with the question. Yours to fill in and confirm. | — product- and practice-specific; see below. |
| Paint coverage, adhesive and grout consumption, cement and sand per square metre, framing per square metre, points per room | Shipped **empty**, with the question and the units. | — the product's own data sheet. |
| Your prices | Shipped **empty**. A blank rate blocks the line by name; a rate of nought that you have **set** is a real rate (the client is supplying it). | — |

### Why the norms file ships empty

Coverage, consumption and wastage are properties of a product and of a crew. The litres-per-square-
metre for a paint is on that tin's own data sheet and differs between two tins on the same shelf.
The wastage on a tile run depends on the tile size, the room shape and who is cutting. **A figure
invented here would look authoritative, be wrong, and quietly under-quote your job — and you, not
this tool, would eat the difference.**

So the tool ships the **shape** of the norms file — every figure the work packages need, by name,
with its units and the question it answers — and no values. In India, the method of measurement in
**IS 1200** and a current state or **CPWD** schedule of rates are where quantity surveyors start; in
the Philippines, the **DPWH** schedules and the supplier's own data. This tool quotes nothing from
any of them, and names them only as where to look.

There is a **"load the demonstration figures"** button so you can watch the engine work before you
have typed anything. Every one of those figures is made up, is stamped as made up on every line that
used it, and a quotation built on them **will not issue**.

## Quote arithmetic, on one stated basis

The classic defect in a quotation is tax worked out on a rounded subtotal while the lines, each
rounded on their own, add up to something else. This tool picks one basis and holds to it:

- money is an integer count of **minor units** — paise or centavos — and never a binary float;
- quantities are integer **thousandths** of their unit, factors integer **millionths**, tax and
  advance rates integer **basis points**;
- every unit is carried in the data model **and** shown in the interface and on the quotation;
- a line amount is the rate times the quantity, **rounded half-up to the minor unit, once**;
- the subtotal is the **sum of those rounded lines**, so the lines always add up to it exactly;
- tax is worked out **per line on that rounded line amount**, and the tax total is the sum of the
  line taxes — so the tax bands, the lines and the total all reconcile;
- the advance is a share of the total, rounded half-up, and the **balance is the total less the
  advance**, so the two always add back to the total whatever the rounding did.

Every expansion re-derives all of that and reports any figure that does not agree as a **fault in the
tool**, on the screen, instead of printing it. The conversions between feet and metres are exact
rationals: a foot is exactly 0.3048 m, a square foot exactly 0.09290304 sqm, and nothing here is
approximated.

## Install & run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o quickquote-contractor-quotation-builder .
./quickquote-contractor-quotation-builder

# or run it straight from the source directory
go run .

# choose a different port or data file
./quickquote-contractor-quotation-builder -addr 127.0.0.1:20046 -data ~/quotations.json

# run the tests
go test ./...
```

Then open <http://127.0.0.1:20046/>. It binds to the loopback address, so it is not reachable from
your network unless you deliberately change `-addr`.

**Start here:** put your own details and currency under *Your details & data*, fill in *Your norms*
from your product data sheets, fill in *Your rate card* from your own prices, then start a quotation,
measure the rooms and tick the trades.

To produce the PDF: press **Print / save as PDF** and choose "Save as PDF" in your browser's print
dialogue. Set the paper to **A4** and the margins to your browser's default; the page is laid out for
A4 with 14 mm margins. Turn **background graphics on** if you want the shaded table headings.

## What it stores

One JSON file, at the path given by `-data`, printed when the tool starts and shown in the interface.
It holds your business details, your rate card, your norms and every quotation you have made. It is
written with **owner-only permissions** (0600) and written **atomically** — to a temporary file in
the same directory, then renamed into place — so an interrupted write cannot corrupt what you had.

**Anyone who can read that file can read your rate card**, which is the most commercially sensitive
thing a contractor owns. Keep it where you would keep your prices. Back it up by copying it. The data
file is in `.gitignore` and must never be committed.

Nothing else leaves your machine. The interface is embedded in the binary, the tool binds to
loopback, and it makes **no outbound network call of any kind** — no account, no telemetry, no
analytics, no update check, no third-party script or font, and no price feed.

## Scope and accuracy — what it does NOT do

- **It is not an estimator and it is not a bill of quantities.** It expands the work packages it
  ships against the dimensions you give it. Anything outside them — structural work, earthwork,
  services design, anything measured by a method this tool does not implement — is not in it.
- **It asserts no coverage, consumption or wastage figure.** Every one of them is yours. A figure
  you have not confirmed keeps the quotation in draft.
- **It asserts no tax rate, no HSN or SAC code and no notification number.** It names the Acts above
  and stops there. Whether GST or VAT applies to your contract at all, at what rate, and whether the
  client accounts for it, is for you and your accountant.
- **It is not legal or tax advice, and the shipped terms are not a contract.** The default terms are
  plain-language starting points in this tool's own words. Nobody has drafted or reviewed them as a
  contract. Edit them to say what you mean, or replace them with your own.
- **It does not send anything to anybody.** No email, no WhatsApp, no portal. You print the PDF and
  send it yourself.
- **It holds no photographs, drawings or documents**, and it does not read a plan file.
- **Non-rectangular rooms are modelled as rectangles joined along straight full edges**, which covers
  the L, T and U footprints a finishing contractor meets. A curved or splay-walled room is measured
  outside this tool and entered as a single part with the measured area and wall run.
- **The printed page is laid out for A4**, verified in a real browser at A4 with 14 mm margins: the
  table fits the content width, no cell overflows its column, no line item is taller than a page, and
  the totals, advance, timeline and terms block fits inside one page. Keeping a line item whole
  across a page break rests on your browser honouring `break-inside: avoid`; current Chrome, Edge,
  Safari and Firefox do.
- **It knows only what you typed.** A room you did not measure cannot appear; a dimension typed
  wrongly stays wrong.

## Licence

MIT. See [LICENSE](LICENSE).
