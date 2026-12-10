package probe

import (
	"context"
	"io"
	"time"
)

type observerKey struct{}

// Observer reports measurements as they happen. Callbacks run on the probe worker.
type Observer struct {
	Latency  func(ms float64)
	Download func(at time.Time, bytes int64, firstByteMS float64)
}

func WithObserver(ctx context.Context, observer Observer) context.Context {
	return context.WithValue(ctx, observerKey{}, observer)
}

func observation(ctx context.Context) Observer {
	observer, _ := ctx.Value(observerKey{}).(Observer)
	return observer
}

func observeBody(ctx context.Context, body io.Reader, firstByteMS float64) io.Reader {
	report := observation(ctx).Download
	if report == nil {
		return body
	}
	now := time.Now()
	report(now, 0, firstByteMS)
	return &observedBody{body: body, report: report, last: now, firstByteMS: firstByteMS}
}

type observedBody struct {
	body        io.Reader
	report      func(time.Time, int64, float64)
	last        time.Time
	bytes       int64
	firstByteMS float64
}

func (b *observedBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	b.bytes += int64(n)
	if now := time.Now(); now.Sub(b.last) >= 200*time.Millisecond && n > 0 {
		b.report(now, b.bytes, b.firstByteMS)
		b.last = now
	}
	return n, err
}
