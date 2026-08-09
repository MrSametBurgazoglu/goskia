// Package goskia is a Go binding to Skia's 2D graphics API via a C ABI shim.
//
// Skia's C++ API cannot be called directly from cgo (name mangling), so this
// package links against libskia.a and exposes SkCanvas/SkSurface/SkPaint/SkPath
// through extern "C" trampolines. The dependency direction is deliberately
// one-way: goskia has NO dependency on any browser engine. An engine consumes
// it by implementing its own Canvas interface against this API.
//
// STATUS: skeleton. This placeholder exists so the module is resolvable
// (`go mod download`) from day one — the lesson from the v8go fork, whose repo
// was created late and broke CI resolution. The C ABI shim and libskia.a
// distribution are being wired up; no drawing API is exported yet.
package goskia

// Version is the binding version. Pre-release until the first drawing subset
// (Surface/Canvas/DrawRect/Flush) lands and is golden-tested.
const Version = "0.0.0-pre"
