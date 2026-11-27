---
status: accepted
date: "2026-11-27"
---

# Versioned Checked Data and Time-Dependent Evidence

## Context and Problem Statement

Discovery and schedule decisions use a common checked dataset. Forecasts and public-holiday coverage change on different timelines, and reproducible evaluation uses supplied evidence.

## Decision Drivers

- FUN-01 requires consistent place, price, travel and time rules.
- QUA-01 requires valid use of applicable evidence and visible uncertainty.
- QUA-02 requires identifiable evaluation inputs.

See [Goals and Constraints](../system-design.md#1-goals-and-constraints).

## Considered Options

- Use one mutable data source for every read. It simplifies storage but makes past costs and validation hard to reproduce.
- Version checked facts and resolve forecasts and holiday dates independently. It preserves stable planning evidence while allowing current time-dependent checks.
- Bundle forecasts and calendar results into the checked release. It simplifies replay but can serve outdated evidence for a later Save.

For missing time-dependent evidence, holding the write until coverage returns avoids uncertainty and makes Save depend on provider availability. Accepting with an explicit warning preserves usable work while making clear which dates or hours remain unverified.

## Decision Outcome

Publish immutable versions of the checked dataset and holiday calendar independently. Validate each versioned import before switching the active release, and keep prior versions while runs or accepted schedules reference them. Replaying an import with the same version and content leaves the active release unchanged.

Use an applicable forecast from the forecast source and read the published holiday calendar from the Application Store. Save and Update use the current published versions and can succeed with missing-evidence warnings when all remaining rules pass. Record the versions, forecast coverage used and warnings with the accepted revision.

## Consequences

- Known holiday hours and closures override weekly hours. On a known holiday with unverified hours, weekly hours apply with a warning.
- For dates missing calendar coverage, use weekly hours and warn. For missing in-horizon forecast hours, warn while evaluating the available hours, and reject any known rain violation.
- A calendar source outage delays imports. Planning uses the active published calendar and warns about uncovered dates.

## Confirmation

FF-01 covers import replay, activation failure, holiday closures, missing forecast coverage and saved warnings. FF-03 verifies evaluation with supplied inputs. See [Evaluation and Architecture Checks](../system-design.md#8-evaluation-and-architecture-checks) for the planned verification.
