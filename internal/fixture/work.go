// Package fixture contains the deterministic request work used by the
// connection-aware benchmark fixture.
package fixture

// Work performs a fixed integer workload and returns its accumulator. It has
// no I/O or allocation, so a fixture request spends its variable work in CPU.
func Work(iterations int) uint64 {
	var value uint64
	for i := 0; i < iterations; i++ {
		value = value*1664525 + uint64(i) + 1013904223
	}
	return value
}
