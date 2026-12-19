package matchingapi

import (
	"time"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/matching"
)

type consentResponse struct {
	OptedIn      bool       `json:"optedIn"`
	OptedInAt    *time.Time `json:"optedInAt"`
	HasInterests bool       `json:"hasInterests"`
}

func consentBody(s matching.ConsentState) consentResponse {
	var optedInAt *time.Time
	if s.OptedInAt != nil {
		t := s.OptedInAt.UTC()
		optedInAt = &t
	}
	return consentResponse{
		OptedIn:      s.OptedIn,
		OptedInAt:    optedInAt,
		HasInterests: s.HasInterests,
	}
}
