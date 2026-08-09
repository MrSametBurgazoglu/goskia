# goskia

A Go binding to [Skia](https://skia.org)'s 2D graphics API, via a C ABI shim.
(cgo cannot call C++ name-mangled symbols, so `extern "C"` trampolines wrap the
C++ API.)

## Why this exists

A standalone, separately-versioned, separately-CI'd binding so a browser engine
(or any Go project) can opt into Skia via a `-tags skia` build without the
engine's default build ever touching cgo/Skia. Mirrors the layout and
distribution model of `github.com/MrSametBurgazoglu/v8go`.

## Dependency direction (load-bearing)

goskia depends on **nothing** downstream. It exposes a Skia-shaped Go API. A
consumer implements its own Canvas interface against this API behind a
`//go:build skia` adapter. goskia never imports the consumer.

## Status

Drawing pipeline **working** — cgo -> libskia.a -> render -> readback, proven by
tests. Backed by the rust-skia 0.99.0 prebuilt `libskia.a` (Skia milestone m150).

Go API so far:
- `NewRasterSurface(w, h)` — CPU-backed N32-premul surface.
- `Surface.Canvas()`, `Canvas.DrawRect(l, t, r, b, *Paint)`.
- `Paint.NewPaint / SetColor(rgba) / SetAntiAlias(bool) / Delete`.
- `Surface.ReadPixels() []byte` — read back rendered pixels (BGRA-8888 on linux-le).

GPU (GL) and text (SkShaper / SkParagraph) are later phases.

## Quick start (linux x86_64)

```sh
git clone https://github.com/MrSametBurgazoglu/goskia.git
cd goskia
go run scripts/fetch-libskia.go   # sha256-verified; downloads ~4 MB
CC=clang CXX=clang++ go test .    # needs system freetype + fontconfig
```

## libskia.a distribution

`libskia.a` is **not** committed (~15 MB binary; committing it would bloat every
clone permanently). `scripts/fetch-libskia.go` downloads the pinned rust-skia
prebuilt, verifies its SHA-256, and extracts `libskia.a` + `LICENSE_SKIA` into
`deps/linux_amd64/`. The Rust-specific `libskia-bindings.a` / `bindings.rs` in
the archive are dropped — goskia writes its own `extern "C"` trampolines over
raw Skia C++.

## License

- goskia binding code: see [LICENSE](LICENSE).
- Skia (`libskia.a` + `deps/include/`): BSD-3-Clause — see
  `deps/linux_amd64/LICENSE_SKIA`.
