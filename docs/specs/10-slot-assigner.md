# 10: Slot Assigner

**Phase:** Crawl. **Package:** `internal/assign`.

## Goal

Turn a list of people with roles (from PCO) into a lineup: which slot each person uses and which stage input.

## Rules

1. Each person goes to their preferred slot, if it is free.
2. Everyone else fills the free slots for their role in slot order.
3. For each person, the input is their catalog input. If that input is already taken, use the first free input in the slot's pool.
4. If a role has more people than slots, report the extra people. Do not drop anyone silently.
5. The result is deterministic: the same input always gives the same output.

## Acceptance

- Table-driven tests cover preferred slots, preference conflicts, overflow and input clashes.
