package planning_test

import (
	"encoding/hex"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/modules/planning"
)

// The digests below were computed outside this code with
//
//	printf '%s' '<canonical JSON>' | shasum -a 256
//
// over the canonical JSON of the four reviewed values with sorted keys and no
// whitespace, so they pin the encoding and not just its stability.
const (
	reviewedDigest = "a4e3bc112adb568331d79d99c21428be1e30a9c75ba99d72be1f8d8185a34a7a"
	// draftRevision 6 instead of 5.
	nextDraftDigest = "1ba3abfa7ea5fcd277c12ff6ebc177f6e3376594d4f70eb0917d46dc370e38cb"
)

// FEAT-004-T05.2-AC-03: the request digest is the SHA-256 of the sorted-key
// canonical JSON of the session, the revisions and the estimate digest.
func TestRequestDigestIsTheSHA256OfTheCanonicalSubmission(t *testing.T) {
	reviewed := planning.SaveSubmission{
		SessionID: "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13", InputRevision: 2, DraftRevision: 5,
		EstimateDigest: "e1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e",
	}
	digest := reviewed.RequestDigest()
	if got := hex.EncodeToString(digest[:]); got != reviewedDigest {
		t.Fatalf("digest = %s, want %s", got, reviewedDigest)
	}

	next := reviewed
	next.DraftRevision = 6
	if got := next.RequestDigest(); hex.EncodeToString(got[:]) != nextDraftDigest {
		t.Fatalf("digest with draftRevision 6 = %x, want %s", got, nextDraftDigest)
	}
}

// FEAT-004-T05.2-AC-03: changing any one of the four values changes the digest.
func TestRequestDigestChangesWithEachSubmittedValue(t *testing.T) {
	base := planning.SaveSubmission{
		SessionID: "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13", InputRevision: 2, DraftRevision: 5,
		EstimateDigest: "e1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e",
	}
	changes := map[string]func(*planning.SaveSubmission){
		"sessionId":      func(s *planning.SaveSubmission) { s.SessionID = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b14" },
		"inputRevision":  func(s *planning.SaveSubmission) { s.InputRevision = 3 },
		"draftRevision":  func(s *planning.SaveSubmission) { s.DraftRevision = 6 },
		"estimateDigest": func(s *planning.SaveSubmission) { s.EstimateDigest = "e1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6f" },
	}
	want := base.RequestDigest()
	seen := map[[32]byte]string{want: "the reviewed submission"}
	for name, change := range changes {
		changed := base
		change(&changed)
		got := changed.RequestDigest()
		if got == want {
			t.Errorf("changing %s kept the digest", name)
		}
		if other, dup := seen[got]; dup {
			t.Errorf("changing %s gave the same digest as %s", name, other)
		}
		seen[got] = name
	}
	if again := base.RequestDigest(); again != want {
		t.Errorf("the digest of one submission changed between calls")
	}
}
