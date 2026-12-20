package config

import (
	"errors"
	"math/big"
	"strings"
)

// AgentSpendCap is the spending cap recorded for the model credential, in
// micro-USD over a day or a month. The provider enforces it; the backend only
// reports it next to the spend.
type AgentSpendCap struct {
	Micros int64
	Period string
}

// AgentSpendCap reads the optional cap. The amount and its period come
// together. Errors name a variable and never quote its value.
func (get Settings) AgentSpendCap() (*AgentSpendCap, error) {
	const (
		amountName = "AGENT_MODEL_SPEND_CAP_USD"
		periodName = "AGENT_MODEL_SPEND_CAP_PERIOD"
	)
	amount, period := strings.TrimSpace(get(amountName)), strings.TrimSpace(get(periodName))
	switch {
	case amount == "" && period == "":
		return nil, nil
	case amount == "":
		return nil, errors.New(amountName + " is required with " + periodName)
	case period == "":
		return nil, errors.New(periodName + " is required with " + amountName)
	case period != "day" && period != "month":
		return nil, errors.New(periodName + " must be day or month")
	}
	value, ok := decimalPrice(amount)
	if !ok {
		return nil, errors.New(amountName + " must be a positive decimal number of USD")
	}
	micros := value.Mul(value, big.NewRat(1_000_000, 1))
	if micros.Sign() <= 0 || !micros.IsInt() || !micros.Num().IsInt64() {
		return nil, errors.New(amountName + " must be a positive whole number of micro-USD, up to six decimal places")
	}
	return &AgentSpendCap{Micros: micros.Num().Int64(), Period: period}, nil
}
