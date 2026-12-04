package places

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type filterStoreStub struct {
	release       Release
	releaseErr    error
	types         []PlaceType
	districts     []string
	valuesErr     error
	releaseCalls  int
	valuesCalls   int
	valuesRelease string
}

func (s *filterStoreStub) ActiveRelease(context.Context) (Release, error) {
	s.releaseCalls++
	return s.release, s.releaseErr
}

func (s *filterStoreStub) FilterValues(_ context.Context, releaseID string) ([]PlaceType, []string, error) {
	s.valuesCalls++
	s.valuesRelease = releaseID
	return s.types, s.districts, s.valuesErr
}

func TestFilterOptionsReaderReadsOneActiveRelease(t *testing.T) {
	store := &filterStoreStub{
		release:   Release{ID: "release-1", Version: "hcm-r1"},
		types:     []PlaceType{{Code: "market", LabelVI: "Chợ"}, {Code: "museum", LabelVI: "Bảo tàng"}},
		districts: []string{"Củ Chi", "Quận 1"},
	}
	got, err := FilterOptionsReader{Store: store}.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.Release != store.release || !slices.Equal(got.Types, store.types) || !slices.Equal(got.Districts, store.districts) {
		t.Fatalf("options = %+v, want the release and values of the store", got)
	}
	if !slices.Equal(got.PriceLevels, []int{1, 2, 3, 4}) {
		t.Fatalf("price levels = %v, want [1 2 3 4]", got.PriceLevels)
	}
	if store.releaseCalls != 1 || store.valuesCalls != 1 || store.valuesRelease != "release-1" {
		t.Fatalf("release resolved %d times and values read %d times for %q, want once for release-1",
			store.releaseCalls, store.valuesCalls, store.valuesRelease)
	}
}

func TestFilterOptionsReaderReportsMissingActiveRelease(t *testing.T) {
	store := &filterStoreStub{releaseErr: ErrUnavailable}
	_, err := FilterOptionsReader{Store: store}.Read(t.Context())
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
	if store.valuesCalls != 0 {
		t.Fatalf("values were read %d times without an active release", store.valuesCalls)
	}
}

func TestFilterOptionsReaderKeepsStorageFailuresDistinctFromUnavailable(t *testing.T) {
	failure := errors.New("connection reset")
	for name, store := range map[string]*filterStoreStub{
		"release lookup": {releaseErr: failure},
		"value read":     {release: Release{ID: "release-1", Version: "hcm-r1"}, valuesErr: failure},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := FilterOptionsReader{Store: store}.Read(t.Context())
			if !errors.Is(err, failure) || errors.Is(err, ErrUnavailable) {
				t.Fatalf("error = %v, want the storage failure and not ErrUnavailable", err)
			}
		})
	}
}

func TestResolveActiveReleaseRejectsAReleaseWithoutIdentity(t *testing.T) {
	_, err := ResolveActiveRelease(t.Context(), &filterStoreStub{release: Release{}})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable for a release without an id", err)
	}
}
