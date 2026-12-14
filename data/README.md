# TripMind — Planning Data Operations

Run the commands in this guide from the repository root using the Go version in [the backend module](../apps/backend/go.mod). The wrapper runs the importer from `apps/backend/` and resolves input paths from the repository root.

## Prepare a Release

Keep the three [checked-data files](checked-data/README.md) together in `data/checked-data/<version>/`. Put the two reviewed inputs in `data/release-inputs/<version>/` and set each document's `version` to the checked release version. Track the inputs used to publish each version in Git so CI, tests and later publications can replay the release. The inputs of `hcm-r1` were not retained.

- **`price-evidence.json`** contains `version`, `default_visits` and `options`. Each default has `place_id`, `price_vnd` matching the listed visit price and `evidence`. Each menu item must appear once in `options` with `item_id`, `visit_price_effect` and `evidence`.
- **Price evidence** includes a `reason` and either `source_file` set to `menu_items.json` with the applicable `source_id`, or `source_url` with `checked_at` in `YYYY-MM-DD`. Use `covers_visit` for a substitute visit charge, `add_on` for a separate charge and `unresolved` when the relationship is unclear.
- **`holiday-hours.json`** contains `version` and `overrides`. Each override has `place_id`, `local_date`, `periods`, `source_url` and `checked_at`. Use local `HH:MM` pairs and an empty `periods` array for verified closure.
- Select [verified holiday calendars](vn-public-holidays/README.md) containing every override date. Supply one release per year using a repeatable `-calendar` flag.

Validate the complete snapshot offline.

```sh
go run ./data/planning.go validate -version "<version>" -calendar "<first-calendar-path>" -calendar "<second-calendar-path>"
```

## Publish Images

The importer reads image entries from `places.json` in snapshot order. Entries without a supported publication license are counted and skipped. The downloader supports Wikimedia Commons file pages and Flickr photo pages.

```sh
go run ./data/planning.go fetch-images -version "<version>"
```

Review the files under `.agenix/images/checked-data/<version>/images/<place-id>/`. The downloader reuses existing image files, and retries once within its wait limit when a source returns HTTP 429. If throttling persists, run the same command again after the source's retry window.

Confirm the bucket target and obtain authorization for publication to a shared bucket. Set the object storage options from the [backend environment template](../apps/backend/.env.example) in the process environment or `apps/backend/.env`. Publish the staged files.

```sh
go run ./data/planning.go publish-images -version "<version>"
```

Publication uses keys under `checked-data/<version>/images/<place-id>/`. The command verifies the published bytes against the local SHA-256 and accepts an existing object if the bytes match. Use a new release version for changed image content.

## Seed and Sync

Confirm the database target and obtain authorization for a shared environment. Apply the [backend migrations](../apps/backend/README.md#manage-database-migrations) and set `DATABASE_URL` for the target database. For initial and later releases, pass the calendars used to validate the checked data.

```sh
go run ./data/planning.go seed -version "<version>" -calendar "<first-calendar-path>" -calendar "<second-calendar-path>"
```

Seed verifies referenced images before publishing database records. It keeps source pages, authors and licenses for attribution. Places without a published image use the default image.

Use `seed-calendars` to publish calendars independently.

```sh
go run ./data/planning.go seed-calendars -calendar "<calendar-path>"
```

Each release is activated in its own transaction. Replaying identical content leaves activation unchanged, and a version conflict requires a new version.

### Local Media Preview

Use `-local-preview` with `publish-images` or `seed` to review a subset of downloaded images using loopback services. Seed requires loopback PostgreSQL in this mode. Use a disposable database so the preview release's digest stays separate from a full publication.

## Check the Wrapper

```sh
go test ./data/planning.go ./data/planning_test.go
go vet ./data/planning.go ./data/planning_test.go
```
