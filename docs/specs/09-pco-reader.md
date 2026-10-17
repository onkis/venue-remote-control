# 09: PCO Reader

**Phase:** Crawl. **Package:** `internal/pco`.

## Goal

`venue pco next` fetches the next Sunday plan and prints who is playing which role, plus the plan's times.

## Behavior

- Use the Planning Center Services API with a personal access token, read from an environment variable or a local config file. Never commit the token.
- Read three things:
  - The service type, configured in the catalog.
  - The next plan on or after today.
  - The plan's team members and their positions, and its plan times (rehearsal and service).
- Map PCO people to catalog people by `pco_person_id`. Map PCO position names to roles with a mapping table in the catalog.
- Report people who are not in the catalog, and positions that map to no role.
- Count only confirmed members by default. A flag includes pending members.

## Acceptance

- Unit tests parse recorded API JSON fixtures.
- A live run prints next Sunday's lineup.
