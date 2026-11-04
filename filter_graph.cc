// The image filters behind SVG's filter primitives: each fe* element is one
// node of an SkImageFilter graph, so a <filter> runs on the GPU as Skia's own
// filter DAG rather than over pixels read back to the CPU.
#include "include/core/SkBlendMode.h"
#include "include/core/SkImageFilter.h"
#include "include/core/SkSamplingOptions.h"
#include "include/core/SkColorFilter.h"
#include "include/core/SkImage.h"
#include "include/core/SkMatrix.h"
#include "include/core/SkPoint3.h"
#include "include/core/SkShader.h"
#include "include/effects/SkImageFilters.h"
#include "include/effects/SkPerlinNoiseShader.h"
#include "goskia.h"

#include <vector>

struct goskia_image_filter { sk_sp<SkImageFilter> filter; };
struct goskia_image { sk_sp<SkImage> image; };

static sk_sp<SkImageFilter> in(goskia_image_filter* f) { return f ? f->filter : nullptr; }

static goskia_image_filter* wrap(sk_sp<SkImageFilter> f) {
  if (!f) return nullptr;
  return new goskia_image_filter{std::move(f)};
}

extern "C" goskia_image_filter* goskia_image_filter_offset(float dx, float dy,
                                                           goskia_image_filter* input) {
  return wrap(SkImageFilters::Offset(dx, dy, in(input)));
}

extern "C" goskia_image_filter* goskia_image_filter_crop(float l, float t, float r, float b,
                                                         goskia_image_filter* input) {
  return wrap(SkImageFilters::Crop(SkRect::MakeLTRB(l, t, r, b), in(input)));
}

extern "C" goskia_image_filter* goskia_image_filter_crop_tiled(float l, float t, float r, float b, int tile,
                                                               goskia_image_filter* input) {
  if (tile < 0 || tile > (int)SkTileMode::kLastTileMode) {
    tile = (int)SkTileMode::kDecal;
  }
  return wrap(SkImageFilters::Crop(SkRect::MakeLTRB(l, t, r, b), (SkTileMode)tile, in(input)));
}

extern "C" goskia_image_filter* goskia_image_filter_blend(int mode, goskia_image_filter* background,
                                                          goskia_image_filter* foreground) {
  if (mode < 0 || mode > (int)SkBlendMode::kLastMode) return nullptr;
  return wrap(SkImageFilters::Blend((SkBlendMode)mode, in(background), in(foreground)));
}

extern "C" goskia_image_filter* goskia_image_filter_arithmetic(float k1, float k2, float k3, float k4,
                                                               goskia_image_filter* background,
                                                               goskia_image_filter* foreground) {
  auto filter = SkImageFilters::Arithmetic(k1, k2, k3, k4, true, in(background), in(foreground));
  // Skia answers an arithmetic that reduces to one input with that input,
  // which is null when it is the layer itself; null is this API's refusal,
  // so the layer is made an explicit node.
  if (!filter) filter = SkImageFilters::Offset(0, 0, nullptr);
  return wrap(std::move(filter));
}

extern "C" goskia_image_filter* goskia_image_filter_merge(goskia_image_filter** inputs, int count) {
  if (count <= 0) return nullptr;
  std::vector<sk_sp<SkImageFilter>> filters((size_t)count);
  for (int i = 0; i < count; i++) filters[i] = in(inputs[i]);
  return wrap(SkImageFilters::Merge(filters.data(), count));
}

extern "C" goskia_image_filter* goskia_image_filter_flood(uint32_t argb) {
  return wrap(SkImageFilters::Shader(SkShaders::Color(argb)));
}

extern "C" goskia_image_filter* goskia_image_filter_noise(int turbulence, float baseX, float baseY,
                                                          int octaves, float seed, const float* m6) {
  sk_sp<SkShader> noise = turbulence
      ? SkShaders::MakeTurbulence(baseX, baseY, octaves, seed)
      : SkShaders::MakeFractalNoise(baseX, baseY, octaves, seed);
  if (!noise) return nullptr;
  if (m6) {
    SkMatrix local = SkMatrix::MakeAll(m6[0], m6[2], m6[4], m6[1], m6[3], m6[5], 0, 0, 1);
    noise = noise->makeWithLocalMatrix(local);
  }
  return wrap(SkImageFilters::Shader(std::move(noise)));
}

extern "C" goskia_image_filter* goskia_image_filter_displacement(int xChannel, int yChannel, float scale,
                                                                 goskia_image_filter* displacement,
                                                                 goskia_image_filter* color) {
  if (xChannel < 0 || xChannel > 3 || yChannel < 0 || yChannel > 3) return nullptr;
  return wrap(SkImageFilters::DisplacementMap((SkColorChannel)xChannel, (SkColorChannel)yChannel,
                                              scale, in(displacement), in(color)));
}

extern "C" goskia_image_filter* goskia_image_filter_morphology(int dilate, float rx, float ry,
                                                               goskia_image_filter* input) {
  return wrap(dilate ? SkImageFilters::Dilate(rx, ry, in(input))
                     : SkImageFilters::Erode(rx, ry, in(input)));
}

extern "C" goskia_image_filter* goskia_image_filter_tile(const float* src, const float* dst,
                                                         goskia_image_filter* input) {
  if (!src || !dst) return nullptr;
  return wrap(SkImageFilters::Tile(SkRect::MakeLTRB(src[0], src[1], src[2], src[3]),
                                   SkRect::MakeLTRB(dst[0], dst[1], dst[2], dst[3]), in(input)));
}

extern "C" goskia_image_filter* goskia_image_filter_image(goskia_image* image, const float* dst) {
  if (!image || !image->image || !dst) return nullptr;
  SkRect src = SkRect::Make(image->image->bounds());
  return wrap(SkImageFilters::Image(image->image, src,
                                    SkRect::MakeLTRB(dst[0], dst[1], dst[2], dst[3]),
                                    SkSamplingOptions(SkFilterMode::kLinear)));
}

extern "C" goskia_image_filter* goskia_image_filter_table(const uint8_t* a, const uint8_t* r,
                                                          const uint8_t* g, const uint8_t* b,
                                                          goskia_image_filter* input) {
  auto table = SkColorFilters::TableARGB(a, r, g, b);
  if (!table) return nullptr;
  return wrap(SkImageFilters::ColorFilter(std::move(table), in(input)));
}

extern "C" goskia_image_filter* goskia_image_filter_gamma(int toLinear, goskia_image_filter* input) {
  auto gamma = toLinear ? SkColorFilters::SRGBToLinearGamma() : SkColorFilters::LinearToSRGBGamma();
  if (!gamma) return nullptr;
  return wrap(SkImageFilters::ColorFilter(std::move(gamma), in(input)));
}

// p: the light's x, y, z (a distant light's direction), then a spot light's
// target x, y, z, its specular exponent and its cone angle in degrees.
extern "C" goskia_image_filter* goskia_image_filter_lighting(int specular, int kind, const float* p,
                                                             uint32_t color, float surfaceScale,
                                                             float k, float shininess,
                                                             goskia_image_filter* input) {
  if (!p) return nullptr;
  SkPoint3 at = SkPoint3::Make(p[0], p[1], p[2]);
  SkPoint3 target = SkPoint3::Make(p[3], p[4], p[5]);
  switch (kind) {
    case 0:
      return wrap(specular
          ? SkImageFilters::DistantLitSpecular(at, color, surfaceScale, k, shininess, in(input))
          : SkImageFilters::DistantLitDiffuse(at, color, surfaceScale, k, in(input)));
    case 1:
      return wrap(specular
          ? SkImageFilters::PointLitSpecular(at, color, surfaceScale, k, shininess, in(input))
          : SkImageFilters::PointLitDiffuse(at, color, surfaceScale, k, in(input)));
    case 2:
      return wrap(specular
          ? SkImageFilters::SpotLitSpecular(at, target, p[6], p[7], color, surfaceScale, k,
                                            shininess, in(input))
          : SkImageFilters::SpotLitDiffuse(at, target, p[6], p[7], color, surfaceScale, k,
                                           in(input)));
  }
  return nullptr;
}

extern "C" goskia_image_filter* goskia_image_filter_empty(void) {
  return wrap(SkImageFilters::Empty());
}
