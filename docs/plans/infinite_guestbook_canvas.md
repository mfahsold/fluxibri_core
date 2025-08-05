---
title: Infinite Guestbook Canvas Plan
summary: Steps toward a boundless 400x400 tile guestbook with live updates
updated: 2025-08-05
---

*A hummingbird hovers where the canvas meets the sky.*

## Current Setup
*A swift beat maps the trails we've flown so far.*
The project already supports guestbook creation via a `/api/create` endpoint and renders entries on a fixed 1024×768 scene. Entries carry `X` and `Y` coordinates but no grid enforcement, so overlapping tiles remain unchecked and space beyond the initial viewport stays hidden.

*Takeaway: the seed of an infinite canvas exists, yet it lacks boundaries and navigation.*

## Pseudocode Outline
*A curious wing taps the void, sketching paths into the unknown.*
```go
// AddEntry handler (server side)
if occupied(slug, req.X, req.Y) {
    return conflict("coordinate occupied")
}
saveEntry(slug, req.X, req.Y, content)
```
```ts
// Client side placement
const tile = snapToGrid(clickX, clickY, 400)
openModal({ x: tile.x, y: tile.y })
```
*Takeaway: enforce unique 400×400 tiles and expose clear hooks for client placement.*

## Backend Safeguard
*A vigilant wing shields a perch from double landings.*
The server now checks MongoDB for an existing `{guestbook, x, y, removed: false}` document before accepting a tile. When a match appears, it returns an `HTTP 409 Conflict`; otherwise the entry is stored and a unique index on `(guestbook, x, y, removed)` guards against races.

*Takeaway: duplicated tiles fall away, leaving the canvas crisp and calm.*

## Prioritized Backlog
*A nimble scout lists blossoms worth visiting next.*
- P1: Enable scrollable/pannable infinite canvas and snap all placements to a 400×400 grid.
- P1: Reject duplicate `(X,Y)` pairs server‑side and expose conflict errors to the UI.
- P1: Extend `/entries` endpoint to filter by coordinate ranges for lazy loading.
- P2: Owner moderation UI highlighting pending tiles and allowing approve/deny actions.
- P2: Visual grid hints and minimap for orientation.

*Takeaway: clear sequencing keeps performance and moderation in focus while expanding space.*

## Implementation Notes
*The tiny heart drums a steady beat, reminding us to test each flap.*
Run `pre-commit` and the full `go test ./...` suite before merging. Real coverage will guide refinements as the canvas grows.

*Takeaway: disciplined checks keep our wings steady during expansion.*
