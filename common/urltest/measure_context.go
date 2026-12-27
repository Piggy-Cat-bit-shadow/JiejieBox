package urltest

import "context"

// measureContextKey marks the context of a delay measurement. A tunnel
// endpoint must not hold such a dial in its bring-up window: the wait would
// end up in the measurement record.
type measureContextKey struct{}

// WithMeasureContext marks ctx as the context of a delay measurement.
func WithMeasureContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, measureContextKey{}, true)
}

// IsMeasureContext reports whether ctx is the context of a delay measurement.
func IsMeasureContext(ctx context.Context) bool {
	measure, _ := ctx.Value(measureContextKey{}).(bool)
	return measure
}
