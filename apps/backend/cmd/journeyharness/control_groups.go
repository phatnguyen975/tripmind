package main

import (
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type groupControl struct {
	pool *pgxpool.Pool
}

func registerGroupControlRoutes(mux *http.ServeMux, pool *pgxpool.Pool) {
	c := &groupControl{pool: pool}
	mux.HandleFunc("GET /groups/state", c.handleGroupState)
}

type groupStateMember struct {
	AccountID      string `json:"accountId"`
	Email          string `json:"email"`
	PersonalCapVND *int64 `json:"personalCapVnd"`
}

type groupStateInvitation struct {
	TokenDigestHex string     `json:"tokenDigestHex"`
	CreatedAt      time.Time  `json:"createdAt"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	RevokedAt      *time.Time `json:"revokedAt"`
}

// handleGroupState returns a group's persisted rows for journey assertions.
// Invitations carry only the stored token digest, never a usable link.
func (c *groupControl) handleGroupState(w http.ResponseWriter, r *http.Request) {
	var groupID pgtype.UUID
	if err := groupID.Scan(r.URL.Query().Get("groupId")); err != nil {
		http.Error(w, "groupId must be a UUID", http.StatusBadRequest)
		return
	}
	ctx := r.Context()

	var (
		name        string
		organizerID string
		budgetVND   *int64
	)
	err := c.pool.QueryRow(ctx, `
		SELECT name, organizer_account_id::text, budget_vnd
		FROM travel_groups WHERE id = $1
	`, groupID).Scan(&name, &organizerID, &budgetVND)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "group not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	memberRows, err := c.pool.Query(ctx, `
		SELECT m.account_id::text, a.email, m.personal_cap_vnd
		FROM group_memberships m JOIN accounts a ON a.id = m.account_id
		WHERE m.group_id = $1
		ORDER BY m.joined_at, m.account_id
	`, groupID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	members, err := pgx.CollectRows(memberRows, func(row pgx.CollectableRow) (groupStateMember, error) {
		var m groupStateMember
		err := row.Scan(&m.AccountID, &m.Email, &m.PersonalCapVND)
		return m, err
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	invitationRows, err := c.pool.Query(ctx, `
		SELECT token_digest, created_at, expires_at, revoked_at
		FROM group_invitations WHERE group_id = $1
		ORDER BY created_at, id
	`, groupID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	invitations, err := pgx.CollectRows(invitationRows, func(row pgx.CollectableRow) (groupStateInvitation, error) {
		var (
			inv    groupStateInvitation
			digest []byte
		)
		err := row.Scan(&digest, &inv.CreatedAt, &inv.ExpiresAt, &inv.RevokedAt)
		inv.TokenDigestHex = hex.EncodeToString(digest)
		return inv, err
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"groupId":            r.URL.Query().Get("groupId"),
		"name":               name,
		"organizerAccountId": organizerID,
		"budgetVnd":          budgetVND,
		"members":            members,
		"invitations":        invitations,
	})
}
