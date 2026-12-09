package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
)

type accountControl struct {
	pool      *pgxpool.Pool
	smtp      *smtpCapture
	google    *googleStub
	passwords *accounts.Passwords
}

func registerAccountControlRoutes(
	mux *http.ServeMux,
	pool *pgxpool.Pool,
	smtp *smtpCapture,
	google *googleStub,
	passwords *accounts.Passwords,
) {
	c := &accountControl{
		pool:      pool,
		smtp:      smtp,
		google:    google,
		passwords: passwords,
	}
	mux.HandleFunc("GET /emails/latest", c.handleLatestEmail)
	mux.HandleFunc("POST /emails/reject", c.handleRejectEmail)
	mux.HandleFunc("POST /google/sign-token", c.handleSignGoogleToken)
	mux.HandleFunc("POST /accounts/seed-member", c.handleSeedMember)
	mux.HandleFunc("POST /accounts/seed-backdated-failures", c.handleSeedBackdatedFailures)
	mux.HandleFunc("POST /accounts/backdate-latest-challenge", c.handleBackdateLatestChallenge)
	mux.HandleFunc("GET /accounts/db-check", c.handleDBCheck)
	mux.HandleFunc("GET /accounts/admin-state", c.handleAdminState)
	mux.HandleFunc("POST /accounts/seed-managed-account", c.handleSeedManagedAccount)
	mux.HandleFunc("POST /accounts/status", c.handleSetStatus)
	mux.HandleFunc("POST /admin/run-setup", c.handleRunAdminSetup)
}

func (c *accountControl) handleLatestEmail(w http.ResponseWriter, r *http.Request) {
	email := r.URL.Query().Get("email")
	writeJSON(w, http.StatusOK, c.smtp.Latest(email))
}

func (c *accountControl) handleRejectEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email  string `json:"email"`
		Reject bool   `json:"reject"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Email) == "" {
		http.Error(w, "email required", http.StatusBadRequest)
		return
	}
	c.smtp.RejectNext(req.Email, req.Reject)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *accountControl) handleSignGoogleToken(w http.ResponseWriter, r *http.Request) {
	var req signTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	token, err := c.google.SignToken(req, time.Now().UTC())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"idToken": token})
}

func (c *accountControl) handleSeedMember(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string  `json:"email"`
		DisplayName string  `json:"displayName"`
		Password    string  `json:"password"`
		Role        string  `json:"role"`
		AvatarURL   *string `json:"avatarUrl"`
		GoogleSub   string  `json:"googleSub"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	email := accounts.CanonicalEmail(req.Email)
	if email == "" || strings.TrimSpace(req.DisplayName) == "" {
		http.Error(w, "email and displayName required", http.StatusBadRequest)
		return
	}
	role := req.Role
	switch role {
	case "":
		role = accounts.RoleMember
	case accounts.RoleMember, accounts.RoleBusiness, accounts.RoleAdmin:
	default:
		http.Error(w, "role must be member, business or admin", http.StatusBadRequest)
		return
	}
	var passwordHash *string
	if req.Password != "" {
		hash, err := c.passwords.Hash(r.Context(), req.Password)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		passwordHash = &hash
	}
	var accountID string
	err := c.pool.QueryRow(r.Context(), `
		INSERT INTO accounts (id, email, display_name, role, status, password_hash, avatar_url, activated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, 'active', $4, $5, now())
		RETURNING id::text
	`, email, strings.TrimSpace(req.DisplayName), role, passwordHash, req.AvatarURL).Scan(&accountID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if req.GoogleSub != "" {
		if _, err := c.pool.Exec(r.Context(), `
			INSERT INTO account_identities (provider_key, provider_subject, account_id, linked_at)
			VALUES ('google', $1, $2::uuid, now())
		`, req.GoogleSub, accountID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]string{"accountId": accountID, "email": email})
}

func (c *accountControl) handleSeedBackdatedFailures(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email        string `json:"email"`
		MinutesAgo   int    `json:"minutesAgo"`
		FailureCount int    `json:"failureCount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	email := accounts.CanonicalEmail(req.Email)
	if email == "" {
		http.Error(w, "email required", http.StatusBadRequest)
		return
	}
	if req.MinutesAgo <= 0 {
		req.MinutesAgo = 40
	}
	if req.FailureCount <= 0 {
		req.FailureCount = 5
	}
	createdAt := time.Now().UTC().Add(-time.Duration(req.MinutesAgo) * time.Minute)
	expiresAt := createdAt.Add(10 * time.Minute)

	var accountID string
	err := c.pool.QueryRow(r.Context(), `
		SELECT id::text FROM accounts
		WHERE email = $1 AND status = 'pending_activation'
	`, email).Scan(&accountID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	_, err = c.pool.Exec(r.Context(), `
		INSERT INTO member_activation_challenges (id, account_id, email, code_digest, failed_attempts, created_at, expires_at, revoked_at)
		VALUES (gen_random_uuid(), $1::uuid, $2, decode(repeat('00', 32), 'hex'), $3, $4, $5, $5)
	`, accountID, email, req.FailureCount, createdAt, expiresAt)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accountId": accountID, "failuresSeeded": req.FailureCount})
}

func (c *accountControl) handleBackdateLatestChallenge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email      string `json:"email"`
		SecondsAgo int    `json:"secondsAgo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	email := accounts.CanonicalEmail(req.Email)
	if email == "" {
		http.Error(w, "email required", http.StatusBadRequest)
		return
	}
	if req.SecondsAgo <= 0 {
		req.SecondsAgo = 90
	}
	_, err := c.pool.Exec(r.Context(), `
		UPDATE member_activation_challenges
		SET created_at = created_at - ($2 * interval '1 second')
		WHERE id = (
			SELECT id FROM member_activation_challenges
			WHERE email = $1 AND consumed_at IS NULL AND revoked_at IS NULL
			ORDER BY created_at DESC
			LIMIT 1
		)
	`, email, req.SecondsAgo)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleSetStatus suspends or reactivates an activated account. Protected
// requests read the current status, so the change applies to existing sessions.
func (c *accountControl) handleSetStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email  string `json:"email"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	email := accounts.CanonicalEmail(req.Email)
	if email == "" || (req.Status != accounts.StatusActive && req.Status != accounts.StatusSuspended) {
		http.Error(w, "email and status active or suspended required", http.StatusBadRequest)
		return
	}
	var accountID string
	err := c.pool.QueryRow(r.Context(), `
		UPDATE accounts SET status = $2
		WHERE email = $1 AND status <> 'pending_activation'
		RETURNING id::text
	`, email, req.Status).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "no activated account with that email", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"accountId": accountID, "status": req.Status})
}

func (c *accountControl) handleDBCheck(w http.ResponseWriter, r *http.Request) {
	email := accounts.CanonicalEmail(r.URL.Query().Get("email"))
	if email == "" {
		http.Error(w, "email required", http.StatusBadRequest)
		return
	}
	var (
		id           string
		role         string
		status       string
		avatarURL    *string
		interestTags []string
		googleLinked bool
	)
	err := c.pool.QueryRow(r.Context(), `
		SELECT a.id::text, a.role, a.status, a.avatar_url, a.interest_tags,
		       EXISTS (
		         SELECT 1 FROM account_identities g
		         WHERE g.account_id = a.id AND g.provider_key = 'google'
		       )
		FROM accounts a
		WHERE a.email = $1
	`, email).Scan(&id, &role, &status, &avatarURL, &interestTags, &googleLinked)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"exists": false})
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if interestTags == nil {
		interestTags = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"exists":       true,
		"id":           id,
		"role":         role,
		"status":       status,
		"avatarUrl":    avatarURL,
		"interestTags": interestTags,
		"googleLinked": googleLinked,
	})
}

func (c *accountControl) handleRunAdminSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Administrators []accounts.InitialAdministratorInput `json:"administrators"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	provisioned, err := (accounts.InitialAdministratorSetup{
		Store:     postgres.InitialAdministrators{Pool: c.pool},
		Passwords: c.passwords,
	}).Run(ctx, req.Administrators)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"provisioned": provisioned})
}

func (c *accountControl) handleSeedManagedAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email                  string   `json:"email"`
		DisplayName            string   `json:"displayName"`
		Role                   string   `json:"role"`
		Status                 string   `json:"status"`
		Activated              *bool    `json:"activated"`
		Password               string   `json:"password"`
		GoogleSub              string   `json:"googleSub"`
		InterestTags           []string `json:"interestTags"`
		SavePlace              bool     `json:"savePlace"`
		PersonalCapVnd         *int64   `json:"personalCapVnd"`
		OpenBusinessInvitation bool     `json:"openBusinessInvitation"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	email := accounts.CanonicalEmail(req.Email)
	if email == "" || strings.TrimSpace(req.DisplayName) == "" {
		http.Error(w, "email and displayName required", http.StatusBadRequest)
		return
	}
	role := req.Role
	if role == "" {
		role = accounts.RoleMember
	}
	status := req.Status
	if status == "" {
		status = accounts.StatusActive
	}
	activated := status == accounts.StatusActive
	if req.Activated != nil {
		activated = *req.Activated
	}
	var passwordHash *string
	if req.Password != "" {
		hash, err := c.passwords.Hash(r.Context(), req.Password)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		passwordHash = &hash
	}
	tags := req.InterestTags
	if tags == nil {
		tags = []string{}
	}
	var accountID string
	err := c.pool.QueryRow(r.Context(), `
		INSERT INTO accounts (id, email, display_name, role, status, password_hash, interest_tags, activated_at)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, CASE WHEN $7 THEN now() ELSE NULL END)
		RETURNING id::text
	`, email, strings.TrimSpace(req.DisplayName), role, status, passwordHash, tags, activated).Scan(&accountID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if req.GoogleSub != "" {
		if _, err := c.pool.Exec(r.Context(), `
			INSERT INTO account_identities (provider_key, provider_subject, account_id, linked_at)
			VALUES ('google', $1, $2::uuid, now())
		`, req.GoogleSub, accountID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if req.SavePlace {
		if _, err := c.pool.Exec(r.Context(), `
			INSERT INTO saved_places (account_id, place_id)
			SELECT $1::uuid, id FROM places LIMIT 1
			ON CONFLICT DO NOTHING
		`, accountID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if req.PersonalCapVnd != nil {
		tx, err := c.pool.Begin(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer func() { _ = tx.Rollback(r.Context()) }()
		if _, err := tx.Exec(r.Context(), `SET CONSTRAINTS ALL DEFERRED`); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		var groupID string
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO travel_groups (id, name, organizer_account_id, created_at)
			VALUES (gen_random_uuid(), 'Journey Cap Group', $1::uuid, now())
			RETURNING id::text
		`, accountID).Scan(&groupID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO group_memberships (group_id, account_id, personal_cap_vnd, joined_at)
			VALUES ($1::uuid, $2::uuid, $3, now())
		`, groupID, accountID, *req.PersonalCapVnd); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if req.OpenBusinessInvitation {
		if _, err := c.pool.Exec(r.Context(), `
			INSERT INTO business_invitations (id, account_id, token_digest, expires_at, created_by_account_id)
			VALUES (gen_random_uuid(), $1::uuid, encode(gen_random_bytes(32), 'hex'), now() + interval '7 days', $1::uuid)
		`, accountID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, http.StatusCreated, map[string]string{"accountId": accountID, "email": email})
}

func (c *accountControl) handleAdminState(w http.ResponseWriter, r *http.Request) {
	email := accounts.CanonicalEmail(r.URL.Query().Get("email"))
	if email == "" {
		http.Error(w, "email required", http.StatusBadRequest)
		return
	}
	var (
		id                 string
		role               string
		status             string
		activatedAt        *time.Time
		authVersion        int32
		interestTags       []string
		googleLinked       bool
		activeRefreshCount int
		openInvCount       int
		openChallengeCount int
		savedPlaceCount    int
		personalCapVnd     *int64
	)
	err := c.pool.QueryRow(r.Context(), `
		SELECT a.id::text, a.role, a.status, a.activated_at, a.auth_version, a.interest_tags,
		       EXISTS (SELECT 1 FROM account_identities g WHERE g.account_id = a.id AND g.provider_key = 'google'),
		       (SELECT count(*) FROM refresh_grants rg WHERE rg.account_id = a.id AND rg.revoked_at IS NULL AND rg.expires_at > now()),
		       (SELECT count(*) FROM business_invitations bi WHERE bi.account_id = a.id AND bi.revoked_at IS NULL AND bi.accepted_at IS NULL),
		       (SELECT count(*) FROM member_activation_challenges mac WHERE mac.account_id = a.id AND mac.revoked_at IS NULL AND mac.consumed_at IS NULL),
		       (SELECT count(*) FROM saved_places sp WHERE sp.account_id = a.id),
		       (SELECT gm.personal_cap_vnd FROM group_memberships gm WHERE gm.account_id = a.id LIMIT 1)
		FROM accounts a
		WHERE a.email = $1
	`, email).Scan(
		&id, &role, &status, &activatedAt, &authVersion, &interestTags,
		&googleLinked, &activeRefreshCount, &openInvCount, &openChallengeCount,
		&savedPlaceCount, &personalCapVnd,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"exists": false})
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if interestTags == nil {
		interestTags = []string{}
	}
	rows, err := c.pool.Query(r.Context(), `
		SELECT action, reason, actor_account_id::text, delivery_state, delivery_error_code, created_at
		FROM account_status_actions
		WHERE target_account_id = $1::uuid
		ORDER BY created_at DESC, id DESC
	`, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	type actionRow struct {
		Action            string    `json:"action"`
		Reason            *string   `json:"reason,omitempty"`
		ActorAccountID    string    `json:"actorAccountId"`
		DeliveryState     string    `json:"deliveryState"`
		DeliveryErrorCode *string   `json:"deliveryErrorCode,omitempty"`
		CreatedAt         time.Time `json:"createdAt"`
	}
	actions := []actionRow{}
	for rows.Next() {
		var row actionRow
		if err := rows.Scan(&row.Action, &row.Reason, &row.ActorAccountID, &row.DeliveryState, &row.DeliveryErrorCode, &row.CreatedAt); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		actions = append(actions, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"exists":                  true,
		"id":                      id,
		"email":                   email,
		"role":                    role,
		"status":                  status,
		"activatedAt":             activatedAt,
		"authVersion":             authVersion,
		"interestTags":            interestTags,
		"googleLinked":            googleLinked,
		"activeRefreshGrantCount": activeRefreshCount,
		"openInvitationCount":     openInvCount,
		"openChallengeCount":      openChallengeCount,
		"savedPlaceCount":         savedPlaceCount,
		"personalCapVnd":          personalCapVnd,
		"statusActions":           actions,
	})
}
