# Vietnam Public Holidays

This directory holds versioned releases of Vietnam's national public holiday calendar. Each file covers a declared period within one calendar year and records the official announcements used to establish its dates.

## Release Layout

Group releases by year and name each file `<year>/holidays-VN-<year>-r<revision>.json`. For example, [`2027/holidays-VN-2027-r1.json`](2027/holidays-VN-2027-r1.json) holds revision 1 for 2027.

## JSON Format

Each release is a JSON object conforming to the [holiday calendar schema](../../scripts/holidays/holiday.schema.json). All dates are local civil dates in `YYYY-MM-DD` format.

| Field                         | Meaning                                                                                                                    |
| ----------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `schema_version`              | JSON format version, currently `1`.                                                                                        |
| `dataset`, `country`          | Dataset and country identifiers, `public-holidays` and `VN`.                                                               |
| `year`, `revision`, `version` | Four-digit year, positive revision within that year, and full release identifier such as `VN-2027-r1`.                     |
| `status`                      | `verified` for a release stored here.                                                                                      |
| `coverage`                    | Inclusive `start_date` and `end_date` of one continuous verified period within the release year.                           |
| `sources`                     | One or more entries with `kind` set to `official-announcement`, a public HTTPS `url`, and an optional `retrieved_on` date. |
| `holidays`                    | One entry per holiday date within coverage, with a `date` and a non-empty array of unique `names`.                         |

Within coverage, a date absent from `holidays` is treated as a non-holiday. Dates outside coverage have unknown holiday status.

## Adding a Release

- Start at `r1` for each year. Increment that year's revision when correcting dates, changing names, extending coverage, or revising source information.
- Keep the directory year, filename, and JSON `year`, `revision`, and `version` in agreement. Use the full `version` value as the release identifier.
- Include the complete holiday list for the declared coverage in every revision. Keep earlier release files intact so their contents remain available for reference.
- Cite the specific official announcements used to verify dates and coverage. Follow the [holiday calendar preparation guide](../../scripts/holidays/README.md) to prepare and verify the release before adding it here.
