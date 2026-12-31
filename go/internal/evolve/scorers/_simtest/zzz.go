//go:build wire

package simtest

// its overlay name sorts last, so this init is the last one
func init() { evolveStart() }
