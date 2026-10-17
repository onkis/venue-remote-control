# 08: Lineup Apply

**Phase:** Crawl. **Package:** `internal/apply`.

## Goal

`venue apply --lineup lineup.yaml` takes the console from any state to this week's setup.

## Lineup file

```yaml
date: 2026-10-22
assignments:
  - { slot: vox1, person: sarah }
  - { slot: vox2, person: joe }
  - { slot: elec1, person: ana, input: 34 }
```

## Order

1. Check the safety lock (spec 12).
2. Validate the lineup against the catalog. Check for input clashes and unknown people.
3. Load the baseline show (spec 02).
4. For each assignment, in slot order:
   1. Patch the person's input (spec 06).
   2. Load their preset (spec 03).
5. Run the aux guard (spec 07).
6. Take a final screenshot and print a report with a line for each slot: ok, skipped or failed, and why.

## Rules

- Stop at the first failed check. Report what was already done.
- A person with no preset gets the slot's default from the baseline. Print a warning.
- `--dry-run` runs every step against the dry-run session.

## Acceptance

- Unit tests cover the ordering and the error paths, using a fake console.
- Live acceptance on a non-service day: apply a lineup of 3 vocals, 2 electrics and a synth. Check the patch, name, gain, EQ and dynamics on each target channel. Check that non-whitelisted sends and all outputs did not change.
