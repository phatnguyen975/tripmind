# Checked Planning Data

This directory holds versioned snapshots of places, priced items, and estimated motorbike travel times. Each release contains three JSON files for one city. `hcm-r1` is the first TripMind release for Ho Chi Minh City.

## JSON Formats

### Places

`places.json` is an array of place objects.

- **Identity and description.** `id` is the stable place identifier. `name`, nullable `name_en`, `category`, `category_vi`, and `description` describe the place. `category` is a machine-readable code and `category_vi` is its Vietnamese label.
- **Location.** `address` holds the full address and `district` holds the familiar district name. `lat` and `lon` are WGS 84 coordinates. `coord_precision` is `poi` for a point of interest or `street` for an approximate street location.
- **Visit details.** `indoor_outdoor` is `indoor` or `outdoor`. `ticket_price_vnd` is the listed visit price in integer VND and may describe admission or a reference price for an activity. `price_level` is a spending band from 1 to 4, `typical_duration_min` is the typical visit duration in minutes, and `interests` is an array of tags.
- **Opening periods.** `opening_hours` maps `mon` through `sun` to arrays of local-time `["HH:MM", "HH:MM"]` pairs. An empty array means closed, `24:00` marks midnight, and a closing time above `24:00` falls on the following day. Nullable `opening_hours_note` holds free-text details such as exceptions or last admission.
- **Images and sources.** Each `images` entry records `file`, `author`, `license`, nullable `license_url`, and source `page`. Each `sources` entry records a `url` and a `covers` array identifying the information it supports. Places without approved photos use the default image.
- **Verification.** `checked_at` is the source check date in `YYYY-MM-DD` format. `verification` records `status` (`web_sourced`), `confidence` (`low`, `medium`, or `high`), and the Boolean `human_checked` flag. `notes` holds additional context on the record or its sources.

### Priced Items

`menu_items.json` is an array of items with a unique `item_id`, a `place_id` matching a place's `id`, and a display `name`. The `kind` is `ticket`, `food`, `drink`, or `service`, and `price_vnd` is an integer amount in VND. The number of items varies by place.

An item can be listed for discovery even when its relationship to the visit charge is unclear. Planning uses a checked default price or an option known to cover the visit, plus options known to be separate charges. When those facts cannot be established, the affected selection or visit is unavailable for planning.

### Travel Times and Distances

`travel_time_matrix.json` is an object with two square matrices indexed by `place_ids`. For origin `place_ids[i]` and destination `place_ids[j]`, `minutes[i][j]` gives the estimated travel time in whole minutes and `distance_m[i][j]` gives the route distance in whole metres. Diagonal entries are zero, and opposite directions can differ.

`mode` identifies the travel mode, `unit` declares the units, and `method`, `source`, and `computed_at` record how, from what source, and when the estimates were produced. The `hcm-r1` time estimates use the OSRM car profile on OpenStreetMap roads and apply the adjustment recorded in `method`.

## Adding a Release

Preserve supplied source files as release inputs. Validate their structure, associations and source facts during publication.

- Name each release directory `<city-code>-r<revision>`. Start at `r1` for each city and increment the revision when publishing changes for that city.
- Include all three JSON files as a complete snapshot, including records carried forward from the previous release. Preserve IDs for unchanged places and items, cite sources for new or updated records, and keep item references and both matrix axes aligned with the release's place IDs.
- Keep published snapshots intact. The directory name identifies the complete release, such as `hcm-r1`.
- Keep the reviewed price evidence and holiday hours of a release in [`data/release-inputs/<version>/`](../README.md#prepare-a-release).

`hcm-r9` follows `hcm-r1` in this directory. The journey harness and integration tests already use `hcm-r2` through `hcm-r8` for synthetic copies of `hcm-r1` in disposable stores, so those revisions are skipped.
