# incident

Stamp: 1.9.0

Notes on outages: what happened, what was done, a cause, who wrote it and when. An outage is its device id and the second it went down (the `T` of the `dev` event to down, which is also `Live.Since`).

## Files

| File | Job |
|---|---|
| `incident.go` | `Store`: `incidents.json`, `Add`, `Remove`, `List`, `Get`, `Outage.Cause` |

## Interface

- `Open(path)`, `Add(dev, name, start, by, text, cause)`, `Remove(dev, start, id, by, admin)`, `List(dev, from)`, `Get(dev, start)`.
- `Causes` lists the cause words; the window and the report have their own plain words for them.

## The rules

- A note has text, a cause, or both; text is cut to 1000 letters and keeps its line breaks but no other control characters.
- Only the writer or an admin removes a note (`server` passes who and whether they are an admin).
- At most 30 notes per outage and 5000 outages; outages older than 400 days are dropped when the file is saved.

## Gotchas

- A damaged file is moved to `incidents.json.damaged` and Fanar starts with no notes, rather than not starting.
- The device's name is kept with the outage, so notes on a deleted device still read well.
