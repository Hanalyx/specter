// Command release-gate is Specter's project release gate (spec-release-gate).
//
// This is a nonfunctional skeleton: it parses no flags and implements no gate
// behavior. It exists so the frozen tests build and fail on their runtime
// assertions rather than at compile time. The implementation replaces it.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "release-gate: not implemented")
	os.Exit(1)
}
