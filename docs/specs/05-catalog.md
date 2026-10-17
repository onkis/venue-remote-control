# 05: Catalog

**Phase:** Walk. **Package:** `internal/catalog`.

## Goal

One YAML file is the source of truth for the people, slots and rules. It is checked into the repo. `venue catalog check` validates it.

## Shape (sketch)

```yaml
baseline_show: "Baseline"
preset_folder: "People"
aux_whitelist: [3, 4]            # aux sends a preset may change; all other sends are restored (spec 07)
inputs:
  wireless: [5, 6, 7, 8, 9, 10]  # skip wx1 and wx2 for now
slots:
  - id: vox1
    role: vocals
    channel: 17
    input: { pool: wireless }    # the stage input is chosen per person from this pool
  - id: elec1
    role: electric
    channel: 25
    input: { choices: [33, 34] } # fixed stage-box inputs
  - id: drums
    role: drums
    channels: [1, 12]            # fixed in the baseline; no preset loads here
    fixed: true
people:
  - id: sarah
    name: Sarah
    pco_person_id: "12345"
    roles: [vocals]
    preferred_slot: vox2
    preset: Sarah
    input: 7                     # her wireless pack
```

## Validation

- Every ID is unique.
- Each person's roles exist, their preferred slot matches their role, and their input is allowed for that slot.
- Each channel belongs to only one slot.
- Every aux whitelist entry is a valid aux number.

## Acceptance

- Table-driven tests cover each validation rule.
- `venue catalog check` prints a readable list of errors.
