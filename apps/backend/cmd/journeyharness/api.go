package main

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
)

type handlerBuilder func(context.Context) (http.Handler, func(), error)

type apiInstance struct {
	handler http.Handler
	stop    func()
}

// restartableAPI serves a product handler that can be replaced in place, as a
// restarted server process would be. The listener and its address stay.
type restartableAPI struct {
	build handlerBuilder

	// mu keeps restarts and stops apart; requests only read current.
	mu      sync.Mutex
	current atomic.Pointer[apiInstance]
}

func newRestartableAPI(build handlerBuilder) *restartableAPI {
	return &restartableAPI{build: build}
}

// Restart closes the serving handler, if any, and builds a new one. Requests
// answer 503 in between.
func (a *restartableAPI) Restart() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.close()
	// The product's workers and progress streams live as long as this context,
	// so it has no deadline; stopping the instance cancels it.
	ctx, cancel := context.WithCancel(context.Background())
	handler, closeHandler, err := a.build(ctx)
	if err != nil {
		cancel()
		return err
	}
	a.current.Store(&apiInstance{handler: handler, stop: func() {
		cancel()
		closeHandler()
	}})
	return nil
}

// Stop closes the serving handler.
func (a *restartableAPI) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.close()
}

func (a *restartableAPI) close() {
	if instance := a.current.Swap(nil); instance != nil {
		instance.stop()
	}
}

func (a *restartableAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	instance := a.current.Load()
	if instance == nil {
		http.Error(w, "the API is restarting", http.StatusServiceUnavailable)
		return
	}
	instance.handler.ServeHTTP(w, r)
}
