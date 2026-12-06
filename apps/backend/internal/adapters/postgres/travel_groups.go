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

// GroupForMember reads a group as one of its members sees it. It is the group
// access check: an account that does not belong to the group, or a group that
// does not exist, gets groups.ErrGroupNotFound, so later group operations can
// call it without revealing which of the two it was. The group and its members
// come from one read-only snapshot, so the member list matches the group row.
// Only the requester's own cap is read.
func (s TravelGroups) GroupForMember(ctx context.Context, groupID, accountID string) (groups.Group, error) {
	var group, requester pgtype.UUID
	if err := group.Scan(groupID); err != nil {
		return groups.Group{}, groups.ErrGroupNotFound
	}
	if err := requester.Scan(accountID); err != nil {
		return groups.Group{}, groups.ErrGroupNotFound
	}

	var out groups.Group
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		queries := groupsql.New(tx)
		row, err := queries.GetGroupForMember(ctx, groupsql.GetGroupForMemberParams{ID: group, AccountID: requester})
		if errors.Is(err, pgx.ErrNoRows) {
			return groups.ErrGroupNotFound
		}
		if err != nil {
			return err
		}
		members, err := queries.ListGroupMembers(ctx, group)
		if err != nil {
			return err
		}
		out = groups.Group{
			ID: row.ID.String(), Name: row.Name, IsOrganizer: row.OrganizerAccountID == requester,
			Members: make([]groups.Member, len(members)),
			Limits:  groups.Limits{GroupBudgetVnd: row.BudgetVnd, MyCapVnd: row.PersonalCapVnd},
		}
		for i, member := range members {
			out.Members[i] = groups.Member{
				ID: member.AccountID.String(), DisplayName: member.DisplayName,
				IsOrganizer: member.IsOrganizer, AvailableForTrips: member.AvailableForTrips,
			}
		}
		return nil
	})
	if errors.Is(err, groups.ErrGroupNotFound) {
		return groups.Group{}, groups.ErrGroupNotFound
	}
	if err != nil {
		return groups.Group{}, fmt.Errorf("read travel group: %w", err)
	}
	return out, nil
}

// ListMemberGroups reads at most limit of the account's groups in list order,
// after the keyset position when there is one. Each page is one statement, so
// it sees a single snapshot. The list never reads another account's
// membership: the account is part of every predicate.
func (s TravelGroups) ListMemberGroups(ctx context.Context, accountID string, after *groups.ListPosition, limit int) ([]groups.MemberGroup, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return nil, groups.ErrAccessDenied
	}
	queries := groupsql.New(s.Pool)
	if after == nil {
		rows, err := queries.ListMemberGroupsFirstPage(ctx, groupsql.ListMemberGroupsFirstPageParams{
			AccountID: account, Limit: int32(limit),
		})
		if err != nil {
			return nil, fmt.Errorf("list member groups: %w", err)
		}
		out := make([]groups.MemberGroup, len(rows))
		for i, row := range rows {
			out[i] = memberGroup(row.ID, row.Name, row.IsOrganizer, row.MemberCount, row.JoinedAt)
		}
		return out, nil
	}

	var position pgtype.UUID
	if err := position.Scan(after.GroupID); err != nil {
		return nil, fmt.Errorf("list member groups: cursor group: %w", err)
	}
	rows, err := queries.ListMemberGroupsAfter(ctx, groupsql.ListMemberGroupsAfterParams{
		AccountID: account, JoinedAt: pgtype.Timestamptz{Time: after.JoinedAt, Valid: true},
		GroupID: position, Limit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list member groups: %w", err)
	}
	out := make([]groups.MemberGroup, len(rows))
	for i, row := range rows {
		out[i] = memberGroup(row.ID, row.Name, row.IsOrganizer, row.MemberCount, row.JoinedAt)
	}
	return out, nil
}

func memberGroup(id pgtype.UUID, name string, isOrganizer bool, memberCount int32, joinedAt pgtype.Timestamptz) groups.MemberGroup {
	return groups.MemberGroup{
		GroupSummary: groups.GroupSummary{ID: id.String(), Name: name, IsOrganizer: isOrganizer, MemberCount: int(memberCount)},
		JoinedAt:     joinedAt.Time.UTC(),
	}
}
