// Command splint-generator-go validates demonstration splint parameter sets,
// computes the expected shell envelope, writes the OpenSCAD preset file, and
// estimates STL mass. It is a Go port of the Python project splint-generator.
//
// DEMONSTRATION ONLY. Not a medical device. Not for patient use.
package main

import "os"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
