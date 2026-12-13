package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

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
		displayName, err := queries.LockEligibleMember(ctx, organizer)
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
// Only the requester's own cap is read, plus the lowest cap among active
// members as one aggregate that names no one.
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
		var err error
		out, err = readGroup(ctx, groupsql.New(tx), group, requester)
		return err
	})
	if errors.Is(err, groups.ErrGroupNotFound) {
		return groups.Group{}, groups.ErrGroupNotFound
	}
	if err != nil {
		return groups.Group{}, fmt.Errorf("read travel group: %w", err)
	}
	return out, nil
}

// readGroup reads a group and its members for one of its members. It returns
// groups.ErrGroupNotFound unless the account belongs to the group. It reads
// only that account's own cap and the unattributed effective cap, so every
// group view, including the one read under the group-row lock, shows the same
// limits.
func readGroup(ctx context.Context, queries *groupsql.Queries, group, requester pgtype.UUID) (groups.Group, error) {
	row, err := queries.GetGroupForMember(ctx, groupsql.GetGroupForMemberParams{ID: group, AccountID: requester})
	if errors.Is(err, pgx.ErrNoRows) {
		return groups.Group{}, groups.ErrGroupNotFound
	}
	if err != nil {
		return groups.Group{}, err
	}
	members, err := queries.ListGroupMembers(ctx, group)
	if err != nil {
		return groups.Group{}, err
	}
	var effectiveCap *int64
	if row.HasEffectiveCap {
		effectiveCap = &row.EffectiveCapVnd
	}
	out := groups.Group{
		ID: row.ID.String(), Name: row.Name, IsOrganizer: row.OrganizerAccountID == requester,
		Members: make([]groups.Member, len(members)),
		Limits:  groups.Limits{GroupBudgetVnd: row.BudgetVnd, MyCapVnd: row.PersonalCapVnd, EffectiveCapVnd: effectiveCap},
	}
	for i, member := range members {
		out.Members[i] = groups.Member{
			ID: member.AccountID.String(), DisplayName: member.DisplayName,
			IsOrganizer: member.IsOrganizer, AvailableForTrips: member.AvailableForTrips,
		}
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

// WithGroupLock is the shared group-row lock. In one transaction it checks the
// requester is still an active member, locks the group row for a requester who
// belongs to the group and runs change. The row lock waits for any other
// holder, so changes to one group apply one at a time and the last accepted
// value is kept, and it is released with the transaction: an error from change
// rolls back everything it wrote. The account is locked before the group row,
// the same order group creation uses, so the two cannot deadlock. The caller's
// membership is read under the lock, so joins, which take the same lock, cannot
// change the member list during the change.
func (s TravelGroups) WithGroupLock(ctx context.Context, groupID, accountID string, change func(context.Context, groups.GroupChange) error) error {
	var group, account pgtype.UUID
	if err := group.Scan(groupID); err != nil {
		return groups.ErrGroupNotFound
	}
	if err := account.Scan(accountID); err != nil {
		return groups.ErrAccessDenied
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := groupsql.New(tx)
		if _, err := queries.LockEligibleMember(ctx, account); errors.Is(err, pgx.ErrNoRows) {
			return groups.ErrAccessDenied
		} else if err != nil {
			return err
		}
		isOrganizer, err := queries.LockGroupForMember(ctx, groupsql.LockGroupForMemberParams{ID: group, AccountID: account})
		if errors.Is(err, pgx.ErrNoRows) {
			return groups.ErrGroupNotFound
		}
		if err != nil {
			return err
		}
		return change(ctx, lockedGroup{queries: queries, group: group, requester: account, organizer: isOrganizer})
	})
	if err != nil {
		return fmt.Errorf("change travel group: %w", err)
	}
	return nil
}

// lockedGroup is a group whose row the current transaction holds.
type lockedGroup struct {
	queries   *groupsql.Queries
	group     pgtype.UUID
	requester pgtype.UUID
	organizer bool
}

func (l lockedGroup) IsOrganizer() bool { return l.organizer }

func (l lockedGroup) SetName(ctx context.Context, name string) error {
	return l.queries.UpdateGroupName(ctx, groupsql.UpdateGroupNameParams{ID: l.group, Name: name})
}

func (l lockedGroup) SetBudget(ctx context.Context, vnd int64) error {
	return l.queries.UpdateGroupBudget(ctx, groupsql.UpdateGroupBudgetParams{ID: l.group, BudgetVnd: &vnd})
}

func (l lockedGroup) SetMyCap(ctx context.Context, vnd *int64) error {
	return l.queries.UpdateMemberCap(ctx, groupsql.UpdateMemberCapParams{GroupID: l.group, AccountID: l.requester, PersonalCapVnd: vnd})
}

// IssueInvitation revokes the group's open link and inserts the new one in the
// caller's transaction, under the group-row lock, so the group is left with
// exactly one open link: the last one issued. The creator is the requester.
func (l lockedGroup) IssueInvitation(ctx context.Context, invitation groups.NewInvitation) error {
	issuedAt := pgtype.Timestamptz{Time: invitation.IssuedAt, Valid: true}
	if err := l.queries.RevokeOpenInvitation(ctx, groupsql.RevokeOpenInvitationParams{GroupID: l.group, RevokedAt: issuedAt}); err != nil {
		return err
	}
	return l.queries.InsertInvitation(ctx, groupsql.InsertInvitationParams{
		GroupID: l.group, CreatedBy: l.requester, TokenDigest: invitation.TokenDigest[:],
		CreatedAt: issuedAt, ExpiresAt: pgtype.Timestamptz{Time: invitation.ExpiresAt, Valid: true},
	})
}

// RevokeInvitation revokes the group's open link, expired or not, in the
// caller's transaction. With no open link it changes nothing.
func (l lockedGroup) RevokeInvitation(ctx context.Context, at time.Time) error {
	return l.queries.RevokeOpenInvitation(ctx, groupsql.RevokeOpenInvitationParams{
		GroupID: l.group, RevokedAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
}

// InvitationExpiry reads the open link's expiry and whether it is still usable
// at the given instant. A link that expired or was revoked is not live.
func (l lockedGroup) InvitationExpiry(ctx context.Context, at time.Time) (time.Time, bool, error) {
	expiresAt, err := l.queries.GetLiveInvitationExpiry(ctx, groupsql.GetLiveInvitationExpiryParams{
		GroupID: l.group, ExpiresAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return expiresAt.Time.UTC(), true, nil
}

func (l lockedGroup) Group(ctx context.Context) (groups.Group, error) {
	return readGroup(ctx, l.queries, l.group, l.requester)
}

// UsableInvitationGroup resolves a token digest to the group of its link. It
// reads one statement, so the link and the organizer's account come from one
// snapshot, and every miss is groups.ErrInvitationUnusable: nothing tells an
// unknown digest from a replaced, revoked, expired or suspended link.
func (s TravelGroups) UsableInvitationGroup(ctx context.Context, digest [sha256.Size]byte, at time.Time) (string, error) {
	group, err := groupsql.New(s.Pool).GetUsableInvitationGroup(ctx, groupsql.GetUsableInvitationGroupParams{
		TokenDigest: digest[:], ExpiresAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", groups.ErrInvitationUnusable
	}
	if err != nil {
		return "", fmt.Errorf("resolve invitation: %w", err)
	}
	return group.String(), nil
}

// GroupPreview reads the group's name and how many memberships it has, and
// nothing about any member. A group that cannot be read is reported as
// groups.ErrInvitationUnusable so that a preview never answers differently for
// it.
func (s TravelGroups) GroupPreview(ctx context.Context, groupID string) (groups.InvitationGroupPreview, error) {
	var group pgtype.UUID
	if err := group.Scan(groupID); err != nil {
		return groups.InvitationGroupPreview{}, groups.ErrInvitationUnusable
	}
	row, err := groupsql.New(s.Pool).GetGroupPreview(ctx, group)
	if errors.Is(err, pgx.ErrNoRows) {
		return groups.InvitationGroupPreview{}, groups.ErrInvitationUnusable
	}
	if err != nil {
		return groups.InvitationGroupPreview{}, fmt.Errorf("read group preview: %w", err)
	}
	return groups.InvitationGroupPreview{GroupName: row.Name, MemberCount: int(row.MemberCount)}, nil
}

// JoinGroup applies a join in one transaction at the default READ COMMITTED
// level, so every statement after the lock wait sees what the lock holder
// committed. It locks the joiner's account and then the group row, the order
// every group write uses, and under that lock judges again, at the same
// instant, that the token's digest is still this group's usable link, which
// includes an active organizer. An unusable link is
// groups.ErrInvitationUnusable even for a current member; a current member then
// gets their membership unchanged; anyone else is refused with
// groups.ErrGroupFull when the group already has groups.MaxMembers memberships
// and otherwise inserted with no cap. The count is read under the group-row
// lock, so joins to one group never take it past the limit. The answer is the
// group as the joiner now sees it.
func (s TravelGroups) JoinGroup(ctx context.Context, join groups.InvitationJoinRequest) (groups.JoinedGroup, error) {
	var group, account pgtype.UUID
	if err := group.Scan(join.GroupID); err != nil {
		return groups.JoinedGroup{}, groups.ErrInvitationUnusable
	}
	if err := account.Scan(join.AccountID); err != nil {
		return groups.JoinedGroup{}, groups.ErrAccessDenied
	}
	at := pgtype.Timestamptz{Time: join.At, Valid: true}

	var out groups.JoinedGroup
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := groupsql.New(tx)
		if _, err := queries.LockEligibleMember(ctx, account); errors.Is(err, pgx.ErrNoRows) {
			return groups.ErrAccessDenied
		} else if err != nil {
			return err
		}
		if _, err := queries.LockGroup(ctx, group); errors.Is(err, pgx.ErrNoRows) {
			return groups.ErrInvitationUnusable
		} else if err != nil {
			return err
		}
		usable, err := queries.GetUsableInvitationGroup(ctx, groupsql.GetUsableInvitationGroupParams{
			TokenDigest: join.Digest[:], ExpiresAt: at,
		})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && usable != group) {
			return groups.ErrInvitationUnusable
		}
		if err != nil {
			return err
		}
		member, err := queries.IsGroupMember(ctx, groupsql.IsGroupMemberParams{GroupID: group, AccountID: account})
		if err != nil {
			return err
		}
		if !member {
			count, err := queries.CountGroupMembers(ctx, group)
			if err != nil {
				return err
			}
			if int(count) >= groups.MaxMembers {
				return groups.ErrGroupFull
			}
			if err := queries.InsertGroupMembership(ctx, groupsql.InsertGroupMembershipParams{
				GroupID: group, AccountID: account, JoinedAt: at,
			}); err != nil {
				return err
			}
		}
		joined, err := readGroup(ctx, queries, group, account)
		out = groups.JoinedGroup{Group: joined, Created: !member}
		return err
	})
	switch {
	case errors.Is(err, groups.ErrAccessDenied):
		return groups.JoinedGroup{}, groups.ErrAccessDenied
	case errors.Is(err, groups.ErrInvitationUnusable):
		return groups.JoinedGroup{}, groups.ErrInvitationUnusable
	case errors.Is(err, groups.ErrGroupFull):
		return groups.JoinedGroup{}, groups.ErrGroupFull
	case err != nil:
		return groups.JoinedGroup{}, fmt.Errorf("join travel group: %w", err)
	}
	return out, nil
}

// CountInvitationAttempt adds one attempt to the account's window with a single
// atomic upsert that commits on its own, outside any group transaction, and
// returns the count including this attempt. Nothing in the call names a token
// or a group.
func (s TravelGroups) CountInvitationAttempt(ctx context.Context, accountID string, action groups.AttemptAction, windowStart time.Time) (int, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return 0, groups.ErrAccessDenied
	}
	count, err := groupsql.New(s.Pool).CountInvitationAttempt(ctx, groupsql.CountInvitationAttemptParams{
		AccountID: account, Action: string(action), WindowStartedAt: pgtype.Timestamptz{Time: windowStart, Valid: true},
	})
	if err != nil {
		return 0, fmt.Errorf("count invitation attempt: %w", err)
	}
	return int(count), nil
}

// PlanningInputsForMember reads the group budget and every member for
// Itinerary Planning in one statement, so the budget, the membership, the
// eligibility and the caps come from one snapshot. It returns
// groups.ErrGroupNotFound unless the account belongs to the group, and it
// selects a cap only for a member whose account is an active member. Nothing
// here is cached or reserved; the caller rechecks under its own lock.
func (s TravelGroups) PlanningInputsForMember(ctx context.Context, groupID, accountID string) (groups.PlanningInputs, error) {
	group, requester, ok := planningIdentifiers(groupID, accountID)
	if !ok {
		return groups.PlanningInputs{}, groups.ErrGroupNotFound
	}
	return readPlanningInputs(ctx, groupsql.New(s.Pool), group, requester)
}

// MemberGroupIDs returns the identifier of every group the account belongs to,
// in identifier order, from one statement. A malformed account identifier
// belongs to no group. The result is never nil. Travel Groups owns this read so
// that planning SQL never reads group memberships.
func (s TravelGroups) MemberGroupIDs(ctx context.Context, accountID string) ([]string, error) {
	var account pgtype.UUID
	if err := account.Scan(accountID); err != nil {
		return []string{}, nil
	}
	rows, err := groupsql.New(s.Pool).ListMemberGroupIDs(ctx, account)
	if err != nil {
		return nil, fmt.Errorf("list member group ids: %w", err)
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.String()
	}
	return ids, nil
}

func hasPlanningGroupMembership(ctx context.Context, tx pgx.Tx, group, actor pgtype.UUID) (bool, error) {
	return groupsql.New(tx).HasPlanningGroupMembership(ctx, groupsql.HasPlanningGroupMembershipParams{
		GroupID: group, AccountID: actor,
	})
}

// LockedGroupPlanningInputs is the transaction-bound form of
// PlanningInputsForMember for Itinerary Planning's Save. It runs on the
// caller's transaction: it takes the group row FOR UPDATE, so group budget,
// cap and membership writes wait until that transaction ends, and then reads
// the budget, the members, their eligibility and the caps of eligible members
// from a snapshot taken after the lock is held. It returns
// groups.ErrGroupNotFound, with no data and no lock, unless the account
// belongs to the group. Travel Groups owns this query so that planning SQL
// never reads group memberships or personal caps. The transaction must run
// under READ COMMITTED; a stricter level fixes its snapshot before the lock.
func LockedGroupPlanningInputs(ctx context.Context, tx pgx.Tx, groupID, accountID string) (groups.PlanningInputs, error) {
	group, requester, ok := planningIdentifiers(groupID, accountID)
	if !ok {
		return groups.PlanningInputs{}, groups.ErrGroupNotFound
	}
	queries := groupsql.New(tx)
	if _, err := queries.LockGroupForPlanning(ctx, groupsql.LockGroupForPlanningParams{ID: group, AccountID: requester}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return groups.PlanningInputs{}, groups.ErrGroupNotFound
		}
		return groups.PlanningInputs{}, fmt.Errorf("lock group for planning: %w", err)
	}
	return readPlanningInputs(ctx, queries, group, requester)
}

// planningIdentifiers parses the group and requesting account identifiers. A
// malformed one reports false, which callers treat as an unknown group.
func planningIdentifiers(groupID, accountID string) (group, requester pgtype.UUID, ok bool) {
	if err := group.Scan(groupID); err != nil {
		return group, requester, false
	}
	if err := requester.Scan(accountID); err != nil {
		return group, requester, false
	}
	return group, requester, true
}

// readPlanningInputs runs the planning members statement and maps its rows. It
// returns groups.ErrGroupNotFound when the requester is not in the group.
func readPlanningInputs(ctx context.Context, queries *groupsql.Queries, group, requester pgtype.UUID) (groups.PlanningInputs, error) {
	rows, err := queries.ListGroupPlanningMembers(ctx, groupsql.ListGroupPlanningMembersParams{ID: group, AccountID: requester})
	if err != nil {
		return groups.PlanningInputs{}, fmt.Errorf("read group planning inputs: %w", err)
	}
	if len(rows) == 0 {
		return groups.PlanningInputs{}, groups.ErrGroupNotFound
	}
	out := groups.PlanningInputs{GroupBudgetVnd: rows[0].BudgetVnd, Members: make([]groups.PlanningMember, len(rows))}
	for i, row := range rows {
		member := groups.PlanningMember{
			AccountID: row.AccountID.String(), DisplayName: row.DisplayName,
			IsOrganizer: row.IsOrganizer, Eligible: row.Eligible,
		}
		if row.HasPersonalCap {
			capVnd := row.PersonalCapVnd
			member.PersonalCapVnd = &capVnd
		}
		out.Members[i] = member
	}
	return out, nil
}
