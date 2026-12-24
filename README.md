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
tests. Backed by the rust-skia 0.99.0 prebuilt `libskia.a` (Skia milestone
m150), which is **committed to the repo** (14 MB) so the module builds straight
out of the read-only Go module cache with zero setup.

Go API:
- `NewRasterSurface(w, h)` — CPU-backed N32-premul surface;
  `ReadPixels() []byte` (BGRA-8888 on linux-le), `SavePNG`.
- Canvas state: `Save / Restore / RestoreToCount / SaveLayerAlpha`,
  `Translate`, `ClipRect`, `ClipRRect` (per-corner), `Clear`.
- Geometry: `DrawRect`, `DrawRRect`, `DrawRRectCorners` (per-corner),
  `DrawDRRect` (border rings), `DrawPath` (move/line/quad/close).
- `Paint`: color (0xAARRGGBB), anti-alias, fill/stroke style, stroke width.
- Images: `NewImageRGBA` (unpremul, copied), `NewImageA8` (mask; draws in the
  paint's colour), `Canvas.DrawImage / DrawImageRect` (nearest sampling —
  consumers scale on the CPU with the filter they want before upload).

GPU surfaces over EGL (`NewGLContext`, `NewGLSurface`, DMA-BUF export) are part
of every build: the engine this exists for draws only on the GPU, so the build
needs EGL and GL development libraries (`pkg-config egl gl`). Text arrives as
positioned glyphs (`Canvas.DrawGlyphs`); shaping stays with the engine.

## Quick start (linux x86_64)

```sh
git clone https://github.com/MrSametBurgazoglu/goskia.git
cd goskia
CC=clang CXX=clang++ go test .    # needs system freetype + fontconfig
```

## libskia.a distribution

`libskia.a` is **not** committed (~15 MB binary; committing it would bloat every
clone permanently). `scripts/fetch-libskia.go` downloads the pinned rust-skia
prebuilt, verifies its SHA-256, and extracts `libskia.a` + `LICENSE_SKIA` into
`deps/linux_amd64/`. The Rust-specific `libskia-bindings.a` / `bindings.rs` in
the archive are dropped — goskia writes its own `extern "C"` trampolines over
raw Skia C++.

The script also changes one thing in the archive: the empty `.linker-options`
sections Clang leaves in the objects become ordinary empty sections. Newer Go
toolchains (seen with 1.27.4) refuse a library that has sections of that type,
with "disallowed ELF embedded linker options section". If you see that error,
your `libskia.a` predates this step: run `make deps` again.

## Vendored headers

`deps/include/` is Skia's own `include/` tree at the pinned commit
(`deps/skia_commit`). Include directives resolve against `deps/`, which is why
the tree sits one level down.

`deps/modules/skcms/` is the exception, and sits beside `include/` rather than
inside it because that is where `SkColorSpace.h`'s
`#include "modules/skcms/skcms.h"` looks. Only two headers are vendored —
`skcms.h` and the `src/skcms_public.h` it includes — taken from the same Skia
commit through the googlesource GitHub mirror. Nothing links against skcms
here; the headers exist so `SkColorSpace.h` compiles, which `SkShader.h` and
`SkGradient.h` both need and no earlier binding did.
`scripts/fetch-libskia.go` does not manage them: they belong to the header
tree, which it does not fetch either.

## License

- goskia binding code: see [LICENSE](LICENSE).
- Skia (`libskia.a` + `deps/include/` + `deps/modules/`): BSD-3-Clause — see
  `deps/linux_amd64/LICENSE_SKIA`.
