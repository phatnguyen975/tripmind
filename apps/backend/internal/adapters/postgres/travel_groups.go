package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres/internal/groupsql"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
)

// TravelGroups persists travel groups and their memberships.
type TravelGroups struct {
	Pool *pgxpool.Pool
}

// CreateGroup inserts the group and its organizer membership in one
// transaction. The deferred organizer key lets the group row come first and
// requires the membership by commit, so a failure at any step leaves neither
// row. The organizer's eligibility is rechecked under a row lock, and an
// account that is no longer an active member gets groups.ErrAccessDenied.
func (s TravelGroups) CreateGroup(ctx context.Context, group groups.NewGroup) (groups.Group, error) {
	var organizer pgtype.UUID
	if err := organizer.Scan(group.OrganizerID); err != nil {
		return groups.Group{}, groups.ErrAccessDenied
	}
	created := pgtype.Timestamptz{Time: group.CreatedAt, Valid: true}

	var out groups.Group
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := groupsql.New(tx)
		displayName, err := queries.LockEligibleOrganizer(ctx, organizer)
		if errors.Is(err, pgx.ErrNoRows) {
			return groups.ErrAccessDenied
		}
		if err != nil {
			return err
		}
		id, err := queries.InsertTravelGroup(ctx, groupsql.InsertTravelGroupParams{
			Name: group.Name, OrganizerAccountID: organizer, CreatedAt: created,
		})
		if err != nil {
			return err
		}
		if err := queries.InsertGroupMembership(ctx, groupsql.InsertGroupMembershipParams{
			GroupID: id, AccountID: organizer, JoinedAt: created,
		}); err != nil {
			return err
		}
		out = groups.Group{
			ID: id.String(), Name: group.Name, IsOrganizer: true,
			Members: []groups.Member{{
				ID: group.OrganizerID, DisplayName: displayName, IsOrganizer: true, AvailableForTrips: true,
			}},
		}
		return nil
	})
	if errors.Is(err, groups.ErrAccessDenied) {
		return groups.Group{}, groups.ErrAccessDenied
	}
	if err != nil {
		return groups.Group{}, fmt.Errorf("create travel group: %w", err)
	}
	return out, nil
}
