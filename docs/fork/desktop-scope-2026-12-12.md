# Desktop release scope at 0.1.60 (2026-12-12)

Written under R8's item 6, which asked for a **decidable** scope statement before C04 is closed.

## What ships

The release workflow stages one desktop artifact: the **Windows x64 installer**. Nothing else under
`clients/desktop` is published by the kernel release.

## What the dependency record says, and why it is not a gap

`release/dependencies.json` records `clients/desktop` with policy `report`. That policy means a pin
behind the branch tip is *recorded, never fatal*, and the reason is in the same entry: the delta
between the pin and the tip is Linux packaging files (deb/rpm/pacman packageName, the linux-after-*
scripts, metainfo). The shipped artifact is the Windows installer, which that delta does not change;
`version.json` and the nested dashboard gitlink are identical on both sides.

So the observation row in `release/pin-runs.json` says `relation: behind` with policy `report`, and
that is the accurate state, not a failure.

## What is deliberately out of scope

Linux and macOS desktop packaging. If either becomes a shipped artifact, it gets its own acceptance
row: a real package build on that platform, an install/launch check, and the pin delta re-read
against that artifact rather than against the whole tree.

## What closes C04

The client owner confirming in writing that the formal desktop artifact for this round remains the
Windows x64 installer, with the other desktop platforms as separate acceptance scope. Until that
sentence exists, the row stays DECIDE and this document is its statement of the current scope.
