# 11: One-Button Confirm Page

**Phase:** Crawl. **Package:** `internal/web`. Command: `venue serve`.

## Goal

A volunteer opens a page on the FOH Mac or an iPad, checks this week's lineup and presses **Apply**.

## Page

- Shows the date and plan title from PCO.
- Lists each slot with its person and input. A dropdown lets the volunteer swap people or inputs.
- Warns about anything that needs attention: people not in the catalog, missing presets, or overflow.
- An **Apply** button runs spec 08 and shows progress live, one line per step, then the final screenshot.
- An **Apply** request from the FOH Mac (localhost) counts as a FOH action for the safety lock (spec 12).

## Notes

- Use plain HTML and a little JS, served with `net/http` and embedded with `embed`. No build step.
- The page must work on a phone or iPad screen.

## Acceptance

- In dry-run, a full run works: PCO fixture → proposed lineup → swap one person → Apply → report.
