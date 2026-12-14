package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func serve(api http.Handler) int {
	response := httptest.NewRecorder()
	api.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	return response.Code
}

func TestRestartableAPIReplacesTheHandlerAndItsBackgroundContext(t *testing.T) {
	var contexts []context.Context
	var events []string
	api := newRestartableAPI(func(ctx context.Context) (http.Handler, func(), error) {
		contexts = append(contexts, ctx)
		generation := len(contexts)
		events = append(events, "built")
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200 + generation) }),
			func() {
				if ctx.Err() == nil {
					t.Error("closed before its context was cancelled")
				}
				events = append(events, "closed")
			}, nil
	})

	if err := api.Restart(); err != nil {
		t.Fatal(err)
	}
	if got := serve(api); got != 201 {
		t.Errorf("first handler answered %d", got)
	}
	if err := api.Restart(); err != nil {
		t.Fatal(err)
	}
	if got := serve(api); got != 202 {
		t.Errorf("replaced handler answered %d", got)
	}
	// Agent workers and progress streams live as long as this context, so it
	// must not carry the harness's startup deadline.
	for _, ctx := range contexts {
		if _, bounded := ctx.Deadline(); bounded {
			t.Error("the handler's context has a deadline")
		}
	}
	if len(contexts) != 2 || contexts[0].Err() == nil || contexts[1].Err() != nil {
		t.Errorf("%d contexts, want the first ended and the second live", len(contexts))
	}
	api.Stop()
	if !slices.Equal(events, []string{"built", "closed", "built", "closed"}) {
		t.Errorf("events = %v", events)
	}
	if got := serve(api); got != http.StatusServiceUnavailable {
		t.Errorf("stopped API answered %d", got)
	}
}
