package model

import (
	"bytes"
	"encoding/json"
)

// compactProposalSchema keeps the existing proposal envelope and day frame.
// Parallel arrays avoid repeating member references and field names per score.
func compactProposalSchema(schema map[string]any, travelers int) map[string]any {
	properties := schema["properties"].(map[string]any)
	candidates := properties["candidates"].(map[string]any)
	item := candidates["items"].(map[string]any)
	fields := item["properties"].(map[string]any)
	item["required"] = []string{"place", "scores", "rationales", "reasonIndexes"}
	fields["scores"] = map[string]any{
		"type": "array", "minItems": travelers, "maxItems": travelers,
		"items": map[string]any{"type": "number", "minimum": 0, "maximum": 10},
	}
	fields["rationales"] = map[string]any{
		"type": "array", "minItems": 1, "maxItems": travelers,
		"items": map[string]any{"type": "string", "minLength": 1},
	}
	fields["reasonIndexes"] = map[string]any{
		"type": "array", "minItems": travelers, "maxItems": travelers,
		"items": map[string]any{"type": "integer", "minimum": 0, "maximum": travelers - 1},
	}
	return schema
}

// expandProposal maps array positions back to run-local member references.
// Planning still validates the expanded schema and checks candidate grounding.
func expandProposal(raw json.RawMessage, travelers []string) json.RawMessage {
	var wire struct {
		Candidates *[]struct {
			Place         string     `json:"place"`
			Scores        []*float64 `json:"scores"`
			Rationales    []*string  `json:"rationales"`
			ReasonIndexes []*int     `json:"reasonIndexes"`
		} `json:"candidates"`
		DayFrame json.RawMessage `json:"dayFrame"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&wire) != nil || wire.Candidates == nil || wire.DayFrame == nil || len(*wire.Candidates) > 12 {
		return nil
	}
	type score struct {
		Member    string  `json:"member"`
		Score     float64 `json:"score"`
		Rationale string  `json:"rationale"`
	}
	type candidate struct {
		Place  string  `json:"place"`
		Scores []score `json:"scores"`
	}
	candidates := make([]candidate, 0, len(*wire.Candidates))
	for _, entry := range *wire.Candidates {
		if len(entry.Scores) != len(travelers) || len(entry.ReasonIndexes) != len(travelers) ||
			len(entry.Rationales) == 0 || len(entry.Rationales) > len(travelers) {
			return nil
		}
		for _, rationale := range entry.Rationales {
			if rationale == nil || *rationale == "" {
				return nil
			}
		}
		scores := make([]score, len(travelers))
		for i, member := range travelers {
			index := entry.ReasonIndexes[i]
			if entry.Scores[i] == nil || index == nil || *index < 0 || *index >= len(entry.Rationales) {
				return nil
			}
			scores[i] = score{Member: member, Score: *entry.Scores[i], Rationale: *entry.Rationales[*index]}
		}
		candidates = append(candidates, candidate{Place: entry.Place, Scores: scores})
	}
	expanded, err := json.Marshal(struct {
		Candidates []candidate     `json:"candidates"`
		DayFrame   json.RawMessage `json:"dayFrame"`
	}{candidates, wire.DayFrame})
	if err != nil {
		return nil
	}
	return expanded
}
