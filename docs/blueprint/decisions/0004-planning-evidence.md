---
status: accepted
date: "2026-11-23"
---

# Versioned Planning Data and External Planning Inputs

## Context and Problem Statement

Planning, spending calculation and validation need consistent checked place and travel data. Weather forecasts and public-holiday dates are external planning inputs. Forecasts change over time and must cover applicable outdoor stop hours within the available seven-day horizon. Evaluation uses supplied inputs without relying on live forecasts (FR-08, FR-11, FR-13, NFR-02, PRD §10).

## Decision Drivers

- **FUN-01:** Use consistent checked facts across planning modes and scopes.
- **QUA-01:** Validate schedules against applicable place, travel, weather and holiday information.
- **QUA-02:** Support reproducible inputs for evaluation.
- **QUA-03:** Allow checked data and external sources to evolve.

See [system design drivers](../system-design.md#1-introduction-and-goals).

## Considered Options

1. **Versioned checked data with separate external inputs.** Pin a checked dataset release to the plan and obtain applicable weather and public-holiday inputs for planning and validation.
2. **Always read the latest mutable data.** Reduces version management, but facts can change between planning and validation and make results difficult to reproduce.
3. **Pin external inputs with the dataset.** Helps replay a past run, but a fixed forecast may no longer be suitable for validating a future trip and holiday information has its own update cycle.

## Decision Outcome

**Decision.** Use an immutable, versioned checked dataset that groups place details, opening hours, admission prices, priced offerings and the precomputed motorbike travel-time matrix. Record the dataset version used for each plan or evaluation. Pin the release for run evidence. Save and Update validate against the current checked release and verify it at commit. Changed costs or warnings require user review and explicit resubmission. Invalid candidates leave the draft or saved schedule intact.

Handle weather forecasts and public-holiday dates separately from the checked dataset. Use applicable inputs for planning and validation and record their provenance. Require usable forecast evidence for outdoor hours within the seven-day horizon and calendar coverage for applicable trip dates. If either required input is unresolved, retain the draft or saved schedule and refuse Save or Update. Dates outside the forecast horizon are not refused solely for lacking a forecast. Evaluation uses supplied inputs.

For a place on a public holiday, use verified holiday-specific opening hours or closure information when available. Otherwise, validate against weekly hours and disclose that holiday hours are unverified.

### Consequences

- **Benefit:** Planning and validation can explain which checked facts they used, and evaluation can replay supplied inputs.
- **Trade-off:** Referenced dataset releases must remain available, and older releases may contain outdated prices or hours. Refreshing a plan requires revalidation.
- **Availability:** Missing required weather can delay Save or Update. Freshness, retention and unavailable-input handling for weather and public-holiday data need concrete policies before implementation.
- **Evolution:** Data sources and providers can change behind the input boundaries, provided their required coverage and provenance remain available.

## Confirmation

Planned checks FF-01 and FF-02 cover dataset consistency, weather and holiday inputs, and evaluation inputs.
