// Package mcptest is test support for an app's connector tools, for _test.go
// files only: Heaviest builds each tool's heaviest request bodies, and
// RequestHeap measures them, which an app does before it deploys.
//
// Do not use t.Parallel in a package that measures with RequestHeap: while it
// runs, every connector in the process serves its stand-in result.
package mcptest
