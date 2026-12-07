//go:build !windows

package buildgate

import "runtime/metrics"

// res02ProcessCPU is the process CPU time (user + kernel) in seconds.
func res02ProcessCPU() float64 {
	sample := []metrics.Sample{{Name: "/cpu/classes/total:cpu-seconds"}}
	metrics.Read(sample)
	if sample[0].Value.Kind() != metrics.KindFloat64 {
		return -1
	}
	return sample[0].Value.Float64()
}
