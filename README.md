# goskia

A Go binding to [Skia](https://skia.org)'s 2D graphics API, via a C ABI shim.

## Why this exists

A standalone, separately-versioned, separately-CI'd binding so that a browser
engine (or any Go project) can opt into Skia via a `-tags skia` build without
the engine's default build ever touching cgo/Skia. Mirrors the layout and
distribution model of `github.com/MrSametBurgazoglu/v8go`.

## Dependency direction (load-bearing)

goskia depends on **nothing** downstream. It exposes a Skia-shaped Go API
(`NewSurface`, `Canvas.DrawRRect`, …). A consumer implements its own Canvas
interface against this API behind a `//go:build skia` adapter. goskia never
imports the consumer.

## Status

Skeleton — the module is resolvable but exports no drawing API yet. The C ABI
shim and the `libskia.a` fetch/build pipeline are being set up.

## libskia.a distribution (planned)

`libskia.a` is **not** committed (it is ~150 MB and would permanently bloat
clones). `make deps` will fetch a prebuilt, checksum-verified static library
from a GitHub release, the same model v8go uses for `libv8.a`.
