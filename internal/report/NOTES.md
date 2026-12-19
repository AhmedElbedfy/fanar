# report

Stamp: 1.9.0

The uptime report: totals for a period from the engine's daily history, the text for Telegram and Discord, a PDF, and the weekly schedule.

## Files

| File | Job |
|---|---|
| `report.go` | `Source`, `Build`, `Period`, `Title`, `Text`, `Weekly` (when to send, `report.json`) |
| `pdfreport.go` | `PDF(Report)`: the one-page-or-more layout |
| `pdf.go` | A small PDF writer: Helvetica, text, rectangles, lines, pages. No outside library |

## Interface

- `Build(Source, from, to) Report`. `Source` holds functions (`Config`, `Totals`, `Events`, `ISP`) so tests need no engine.
- `PDF(Report) []byte`, `Text(Report)`, `Title(Report)`.
- `NewWeekly(path, src, send)`, `Loop(stop)`, `Send(now)`. It sends once per week on `ReportDay` at `ReportHour`, and remembers in `report.json`.

## The rules

- Periods are whole days from midnight, up to today's midnight.
- Uptime comes from the engine's daily totals: answered checks out of all checks, without time in maintenance.
- Outages come from the event log: each `dev` event to down until the next one from down. Maintenance events don't count. A device still down at the end is marked `StillOut`.
- Areas are the zone each device sits in (`Config.AreaOf`).
- `Source.Notes` (may be nil) gives notes on outages; outages that started in the period are listed in `Report.Notes`, in the text and in the PDF.

## How to change it

- `report_test.go` builds a report from made-up totals and events, and checks the PDF's structure (xref, stream lengths, escaping). Run it after any change to `pdf.go`.

## Gotchas

- The PDF uses the standard Helvetica font in WinAnsi, so Arabic and other non-Latin letters show as `?`. The window and Telegram show them properly.
- Widths are estimated per letter, so keep long names cut with `cut`.
