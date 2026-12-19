package matching

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

// KeysetCursor identifies a stable keyset position (timestamp DESC, id DESC) bound to a list scope.
type KeysetCursor struct {
	Timestamp time.Time
	ID        string
}

type cursorPayload struct {
	Scope     string `json:"s"`
	Timestamp int64  `json:"t"`
	ID        string `json:"i"`
}

func encodeCursor(scope string, ts time.Time, id string) string {
	raw, _ := json.Marshal(cursorPayload{
		Scope:     scope,
		Timestamp: ts.UTC().UnixNano(),
		ID:        id,
	})
	return base64.RawURLEncoding.EncodeToString(raw)
}

func validateCursor(expectedScope string, raw *string) (*KeysetCursor, error) {
	if raw == nil {
		return nil, nil
	}
	if strings.TrimSpace(*raw) == "" || len(*raw) > 512 {
		return nil, ErrInvalidQuery
	}
	decoded, err := base64.RawURLEncoding.DecodeString(*raw)
	if err != nil {
		return nil, ErrInvalidQuery
	}
	var payload cursorPayload
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return nil, ErrInvalidQuery
	}
	if payload.Scope != expectedScope || payload.Timestamp <= 0 {
		return nil, ErrInvalidQuery
	}
	if _, err := uuid.Parse(payload.ID); err != nil {
		return nil, ErrInvalidQuery
	}
	return &KeysetCursor{
		Timestamp: time.Unix(0, payload.Timestamp).UTC(),
		ID:        payload.ID,
	}, nil
}
