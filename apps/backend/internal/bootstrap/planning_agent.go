package bootstrap

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/phatnguyen975/tripmind/backend/internal/adapters/postgres"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/groups"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/places"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// PlanningAgentProfiles binds the ports of get_profile to the operations that
// Accounts, Places and Travel Groups own. A stage owner gives its Handle method
// to the Agent tool gateway.
func PlanningAgentProfiles(pool *pgxpool.Pool) planning.AgentProfiles {
	return planning.AgentProfiles{
		Parties:   postgres.PlanningAgentWork{Pool: pool},
		Groups:    PlanningGroups(groups.GroupPlanning{Store: postgres.TravelGroups{Pool: pool}}),
		Interests: accounts.ParticipantInterests{Store: postgres.AccountInterests{Pool: pool}},
		Visits:    places.VisitHistoryReader{Store: postgres.PlaceActivity{Pool: pool}},
	}
}
