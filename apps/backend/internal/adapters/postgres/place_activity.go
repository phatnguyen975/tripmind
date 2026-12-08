package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/placesql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
)

// PlaceActivity persists a member's saved places, check-ins and ratings.
// Every query is scoped by the session account the caller passes; no query
// takes an account from request input.
type PlaceActivity struct {
	Pool *pgxpool.Pool
}

// ActiveRelease returns the active checked release, or places.ErrUnavailable.
func (a PlaceActivity) ActiveRelease(ctx context.Context) (places.Release, error) {
	return PlaceCatalog{Pool: a.Pool}.ActiveRelease(ctx)
}

// SaveInActiveRelease adds the place to the account's want-to-go list. One
// transaction locks the member against a concurrent suspension, resolves the
// active release, checks that it holds the place and inserts. The release and
// place checks share the write's transaction, so a save never lands on a
// release that was already inactive when the check ran.
//
// When the insert returns no row the place was already saved, possibly by a
// concurrent request that committed first. The original saved time is then
// read in a separate statement, which sees that winner. When a removal has
// committed in between, that statement finds nothing and the save returns
// places.ErrSaveRaced for the caller to try again.
func (a PlaceActivity) SaveInActiveRelease(ctx context.Context, accountID, placeID string, savedAt time.Time) (places.SavedRecord, bool, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return places.SavedRecord{}, false, places.ErrAccessDenied
	}
	var record places.SavedRecord
	var created bool
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		queries := placesql.New(tx)
		facts, err := guardActivityWrite(ctx, queries, account, placeID)
		if err != nil {
			return err
		}
		stored, err := queries.InsertSavedPlace(ctx, placesql.InsertSavedPlaceParams{
			AccountID: account, PlaceID: placeID, SavedAt: pgtype.Timestamptz{Time: savedAt, Valid: true},
		})
		switch {
		case err == nil:
			created = true
		case errors.Is(err, pgx.ErrNoRows):
			stored, err = queries.FindSavedAt(ctx, placesql.FindSavedAtParams{AccountID: account, PlaceID: placeID})
			if errors.Is(err, pgx.ErrNoRows) {
				return places.ErrSaveRaced
			}
			if err != nil {
				return fmt.Errorf("read the saved time of a repeated save: %w", err)
			}
		default:
			return err
		}
		record = savedRecord(facts.ID, facts.NameVi, facts.NameEn, facts.TypeCode, facts.TypeLabelVi, facts.District,
			facts.ImageObjectKey, facts.ImageAuthor, facts.ImageLicense, facts.ImageLicenseUrl, facts.ImageSourcePageUrl, stored.Time)
		return nil
	})
	if err != nil {
		if errors.Is(err, places.ErrAccessDenied) || errors.Is(err, places.ErrUnavailable) || errors.Is(err, places.ErrPlaceNotFound) {
			return places.SavedRecord{}, false, err
		}
		return places.SavedRecord{}, false, fmt.Errorf("save place: %w", err)
	}
	return record, created, nil
}

// guardActivityWrite runs the checks an activity write makes inside its own
// transaction, in the contract's order: it locks the member against a
// concurrent suspension, resolves the active release and requires the place in
// it. It returns the place's facts in that release.
func guardActivityWrite(ctx context.Context, queries *placesql.Queries, account pgtype.UUID, placeID string) (placesql.FindReleaseSavedPlaceFactsRow, error) {
	var none placesql.FindReleaseSavedPlaceFactsRow
	if _, err := queries.LockActivityMember(ctx, account); errors.Is(err, pgx.ErrNoRows) {
		return none, places.ErrAccessDenied
	} else if err != nil {
		return none, err
	}
	release, err := queries.FindActiveRelease(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, places.ErrUnavailable
	}
	if err != nil {
		return none, err
	}
	facts, err := queries.FindReleaseSavedPlaceFacts(ctx, placesql.FindReleaseSavedPlaceFactsParams{ReleaseID: release.ID, PlaceID: placeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return none, places.ErrPlaceNotFound
	}
	if err != nil {
		return none, err
	}
	return facts, nil
}

// savedRecord assembles an entry from the display facts of one release row.
// The image columns are all null when the place has no approved image.
func savedRecord(id, nameVI string, nameEN *string, typeCode, typeLabelVI, district string,
	objectKey, author, license, licenseURL, sourcePageURL *string, savedAt time.Time) places.SavedRecord {
	record := places.SavedRecord{
		ID: id, NameVI: nameVI, NameEN: nameEN, TypeCode: typeCode, TypeLabelVI: typeLabelVI, District: district,
		SavedAt: savedAt.UTC(),
	}
	if objectKey != nil && author != nil && license != nil && sourcePageURL != nil {
		record.Image = &places.ImageRecord{ObjectKey: *objectKey, Author: *author, License: *license, LicenseURL: licenseURL, SourcePageURL: *sourcePageURL}
	}
	return record
}

// RemoveSavedPlace deletes the account's entry for the place. It reads no
// release and checks no place, so a retired, unknown or unsaved place is the
// same successful no-op.
func (a PlaceActivity) RemoveSavedPlace(ctx context.Context, accountID, placeID string) error {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return places.ErrAccessDenied
	}
	if err := placesql.New(a.Pool).DeleteSavedPlace(ctx, placesql.DeleteSavedPlaceParams{AccountID: account, PlaceID: placeID}); err != nil {
		return fmt.Errorf("delete saved place: %w", err)
	}
	return nil
}

// ListSavedPlaces returns one keyset page of the account's want-to-go list.
// It reads no release state of its own: each entry carries the facts of the
// active release when that holds the place and the latest published facts
// otherwise, so the list is served while no release is active.
func (a PlaceActivity) ListSavedPlaces(ctx context.Context, accountID string, after *places.ListPosition, limit int) ([]places.SavedRecord, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return nil, places.ErrAccessDenied
	}
	params := placesql.ListSavedPlacesParams{AccountID: account, RowLimit: int32(limit)}
	if after != nil {
		params.AfterSavedAt = pgtype.Timestamptz{Time: after.At, Valid: true}
		params.AfterPlaceID = &after.PlaceID
	}
	rows, err := placesql.New(a.Pool).ListSavedPlaces(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list saved places: %w", err)
	}
	records := make([]places.SavedRecord, len(rows))
	for i, row := range rows {
		records[i] = savedRecord(row.ID, row.NameVi, row.NameEn, row.TypeCode, row.TypeLabelVi, row.District,
			row.ImageObjectKey, row.ImageAuthor, row.ImageLicense, row.ImageLicenseUrl, row.ImageSourcePageUrl, row.SavedAt.Time)
		records[i].Available = row.Available
	}
	return records, nil
}

// CheckInActiveRelease records a visit to a place of the active release. The
// guards, the insert and the count share one transaction, so the count includes
// this visit and a check-in never lands on a release that was already inactive
// when the check ran.
//
// When the insert returns no row the day already has a visit, possibly of a
// concurrent request that committed first. It is then read in a separate
// statement, which sees that winner. Visits are never edited or deleted, so the
// read always finds it.
func (a PlaceActivity) CheckInActiveRelease(ctx context.Context, accountID, placeID string, at time.Time) (places.Visit, bool, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return places.Visit{}, false, places.ErrAccessDenied
	}
	var visit places.Visit
	var created bool
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		queries := placesql.New(tx)
		if _, err := guardActivityWrite(ctx, queries, account, placeID); err != nil {
			return err
		}
		offered := pgtype.Timestamptz{Time: at, Valid: true}
		stored, err := queries.InsertCheckIn(ctx, placesql.InsertCheckInParams{AccountID: account, PlaceID: placeID, CheckedInAt: offered})
		switch {
		case err == nil:
			created = true
		case errors.Is(err, pgx.ErrNoRows):
			day, err := queries.FindDayCheckIn(ctx, placesql.FindDayCheckInParams{AccountID: account, PlaceID: placeID, CheckedInAt: offered})
			if err != nil {
				return fmt.Errorf("read the visit of a repeated check-in: %w", err)
			}
			stored = placesql.InsertCheckInRow(day)
		default:
			return err
		}
		count, err := queries.CountPlaceCheckIns(ctx, placesql.CountPlaceCheckInsParams{AccountID: account, PlaceID: placeID})
		if err != nil {
			return err
		}
		visit = places.Visit{
			CheckedInAt: stored.CheckedInAt.Time.UTC(), LocalDate: stored.LocalDate.Time.Format(time.DateOnly), VisitCount: int(count),
		}
		return nil
	})
	if err != nil {
		return places.Visit{}, false, fmt.Errorf("check in: %w", err)
	}
	return visit, created, nil
}

// ListVisitedPlaces returns one keyset page of the account's visited places.
// Like the want-to-go list it is served while no release is active.
func (a PlaceActivity) ListVisitedPlaces(ctx context.Context, accountID string, after *places.ListPosition, limit int) ([]places.VisitedPlace, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return nil, places.ErrAccessDenied
	}
	params := placesql.ListVisitedPlacesParams{AccountID: account, RowLimit: int32(limit)}
	if after != nil {
		params.AfterCheckedInAt = pgtype.Timestamptz{Time: after.At, Valid: true}
		params.AfterPlaceID = &after.PlaceID
	}
	rows, err := placesql.New(a.Pool).ListVisitedPlaces(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list visited places: %w", err)
	}
	entries := make([]places.VisitedPlace, len(rows))
	for i, row := range rows {
		entries[i] = places.VisitedPlace{
			ID: row.ID, NameVI: row.NameVi, NameEN: row.NameEn,
			Location:   places.Location{Latitude: row.Latitude, Longitude: row.Longitude, Precision: row.CoordPrecision},
			VisitCount: int(row.VisitCount), LastCheckedInAt: row.LastCheckedInAt.Time.UTC(), Available: row.Available,
		}
		// Both rating columns are null when the member has not rated the place.
		if row.Stars != nil && row.RatedAt.Valid {
			entries[i].Rating = &places.MyRating{Stars: int(*row.Stars), RatedAt: row.RatedAt.Time.UTC()}
		}
	}
	return entries, nil
}

// CheckActivePlace verifies in one transaction that the account is still an
// active member, a checked release is active, and that release contains the
// place.
func (a PlaceActivity) CheckActivePlace(ctx context.Context, accountID, placeID string) error {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return places.ErrAccessDenied
	}
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		_, err := guardActivityWrite(ctx, placesql.New(tx), account, placeID)
		return err
	})
	if err != nil {
		if errors.Is(err, places.ErrAccessDenied) || errors.Is(err, places.ErrUnavailable) || errors.Is(err, places.ErrPlaceNotFound) {
			return err
		}
		return fmt.Errorf("check active place: %w", err)
	}
	return nil
}

// RateInActiveRelease sets or replaces the account's rating for a place of the
// active release. One transaction locks the member against concurrent
// suspension, checks the active release and the place, requires at least one
// check-in by the account at the place, and upserts the rating referencing the
// latest check-in.
func (a PlaceActivity) RateInActiveRelease(ctx context.Context, accountID, placeID string, stars int, ratedAt time.Time) (places.MyRating, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return places.MyRating{}, places.ErrAccessDenied
	}
	var rating places.MyRating
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		queries := placesql.New(tx)
		if _, err := guardActivityWrite(ctx, queries, account, placeID); err != nil {
			return err
		}
		checkInID, err := queries.FindLatestCheckInID(ctx, placesql.FindLatestCheckInIDParams{
			AccountID: account, PlaceID: placeID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return places.ErrCheckInRequired
		}
		if err != nil {
			return err
		}
		stored, err := queries.UpsertPlaceReview(ctx, placesql.UpsertPlaceReviewParams{
			AccountID: account,
			PlaceID:   placeID,
			CheckInID: checkInID,
			Stars:     int16(stars),
			RatedAt:   pgtype.Timestamptz{Time: ratedAt, Valid: true},
		})
		if err != nil {
			return err
		}
		rating = places.MyRating{Stars: int(stored.Stars), RatedAt: stored.RatedAt.Time.UTC()}
		return nil
	})
	if err != nil {
		if errors.Is(err, places.ErrAccessDenied) || errors.Is(err, places.ErrUnavailable) || errors.Is(err, places.ErrPlaceNotFound) || errors.Is(err, places.ErrCheckInRequired) {
			return places.MyRating{}, err
		}
		return places.MyRating{}, fmt.Errorf("rate place: %w", err)
	}
	return rating, nil
}

// ReadPlaceActivity reads one account's saved state, visit summary, today's
// check-in flag in Asia/Ho_Chi_Minh, and current rating for any place published
// in at least one release.
func (a PlaceActivity) ReadPlaceActivity(ctx context.Context, accountID, placeID string, now time.Time) (places.PlaceActivity, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return places.PlaceActivity{}, places.ErrAccessDenied
	}
	row, err := placesql.New(a.Pool).ReadPlaceActivity(ctx, placesql.ReadPlaceActivityParams{
		AccountID: account,
		PlaceID:   placeID,
		Now:       pgtype.Timestamptz{Time: now, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return places.PlaceActivity{}, places.ErrPlaceNotFound
	}
	if err != nil {
		return places.PlaceActivity{}, fmt.Errorf("read place activity: %w", err)
	}
	activity := places.PlaceActivity{
		PlaceID:        row.PlaceID,
		Available:      row.Available,
		VisitCount:     int(row.VisitCount),
		CheckedInToday: row.CheckedInToday,
		CanRate:        row.Available && row.VisitCount > 0,
	}
	if row.SavedAt.Valid {
		savedAt := row.SavedAt.Time.UTC()
		activity.SavedAt = &savedAt
	}
	if row.LastCheckedInAt.Valid {
		lastCheckedIn := row.LastCheckedInAt.Time.UTC()
		activity.LastCheckedInAt = &lastCheckedIn
	}
	if row.Stars != nil && row.RatedAt.Valid {
		activity.MyRating = &places.MyRating{Stars: int(*row.Stars), RatedAt: row.RatedAt.Time.UTC()}
	}
	return activity, nil
}

// ListVisitedPlaceIDsByAccounts reads the distinct place identifiers each
// requested account has checked in at directly from place_check_ins. It
// requires no active checked release and excludes check-in times, visit
// counts, ratings and saved places.
func (a PlaceActivity) ListVisitedPlaceIDsByAccounts(ctx context.Context, accountIDs []string) (map[string][]string, error) {
	if len(accountIDs) == 0 {
		return map[string][]string{}, nil
	}
	uuids := make([]pgtype.UUID, len(accountIDs))
	for i, raw := range accountIDs {
		id, err := parseUUID(raw)
		if err != nil {
			return nil, places.ErrInvalidParticipantID
		}
		uuids[i] = id
	}
	rows, err := placesql.New(a.Pool).ListVisitedPlaceIDsByAccounts(ctx, uuids)
	if err != nil {
		return nil, fmt.Errorf("list visited place ids by accounts: %w", err)
	}
	history := make(map[string][]string, len(accountIDs))
	for _, row := range rows {
		key := row.AccountID.String()
		history[key] = append(history[key], row.PlaceID)
	}
	return history, nil
}
