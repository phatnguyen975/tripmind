package domain

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"
)

// EstimateDigestPrefix names the encoding of an estimate digest, so a later
// encoding can coexist.
const EstimateDigestPrefix = "e1."

// EstimateDigest returns the digest of the estimates a spending result shows:
// the prefix e1. followed by the unpadded base64url SHA-256 of a canonical
// JSON array with one entry per stop and participant,
// [stopId, participantId, visitChargeVnd, addOnsVnd]. Entries follow the
// stops of the result, which the caller lists in draft order (trip date, then
// stop position), and each stop's participants in byte order of their IDs. An
// unknown visit charge is JSON null, which hashes differently from 0. Totals,
// estimates, violations and warnings are not part of it.
func EstimateDigest(result SpendingResult) string {
	entries := [][]any{}
	for _, stop := range result.Stops {
		costs := slices.Clone(stop.Costs)
		slices.SortFunc(costs, func(a, b ParticipantCost) int { return cmp.Compare(a.ParticipantID, b.ParticipantID) })
		for _, cost := range costs {
			var charge any // nil encodes as null
			if cost.VisitChargeVnd != nil {
				charge = int64(*cost.VisitChargeVnd)
			}
			entries = append(entries, []any{string(stop.StopID), string(cost.ParticipantID), charge, int64(cost.AddOnsVnd)})
		}
	}
	// The canonical form has no whitespace and no HTML escaping, so the bytes
	// depend only on the values.
	var canonical bytes.Buffer
	encoder := json.NewEncoder(&canonical)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(entries); err != nil {
		panic("estimate digest: " + err.Error()) // strings and integers always encode
	}
	sum := sha256.Sum256(bytes.TrimSuffix(canonical.Bytes(), []byte("\n")))
	return EstimateDigestPrefix + base64.RawURLEncoding.EncodeToString(sum[:])
}
