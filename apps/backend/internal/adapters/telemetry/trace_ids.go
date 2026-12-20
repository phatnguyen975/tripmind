package telemetry

import (
	"context"
	crand "crypto/rand"
	"encoding/binary"
	"math/rand/v2"
	"sync"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type traceIDKey struct{}

// ContextWithTraceID makes root spans started from ctx use traceID, so the
// spans of one run join one trace in every process that handles it.
func ContextWithTraceID(ctx context.Context, traceID trace.TraceID) context.Context {
	return context.WithValue(ctx, traceIDKey{}, traceID)
}

// runTraceIDs uses a trace ID carried by the context for root spans and
// random IDs otherwise.
type runTraceIDs struct {
	mu     sync.Mutex
	random *rand.ChaCha8
}

var _ sdktrace.IDGenerator = (*runTraceIDs)(nil)

func newRunTraceIDs() *runTraceIDs {
	var seed [32]byte
	_, _ = crand.Read(seed[:])
	return &runTraceIDs{random: rand.NewChaCha8(seed)}
}

func (g *runTraceIDs) NewIDs(ctx context.Context) (trace.TraceID, trace.SpanID) {
	g.mu.Lock()
	defer g.mu.Unlock()
	traceID, ok := ctx.Value(traceIDKey{}).(trace.TraceID)
	for !ok || !traceID.IsValid() {
		binary.NativeEndian.PutUint64(traceID[:8], g.random.Uint64())
		binary.NativeEndian.PutUint64(traceID[8:], g.random.Uint64())
		ok = true
	}
	return traceID, g.spanID()
}

func (g *runTraceIDs) NewSpanID(context.Context, trace.TraceID) trace.SpanID {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.spanID()
}

func (g *runTraceIDs) spanID() trace.SpanID {
	var id trace.SpanID
	for !id.IsValid() {
		binary.NativeEndian.PutUint64(id[:], g.random.Uint64())
	}
	return id
}
