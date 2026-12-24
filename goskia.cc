#include "include/core/SkSurface.h"
#include "include/core/SkSurfaceProps.h"
#include "include/core/SkColorSpace.h"
#include "modules/skcms/skcms.h"
#include <atomic>
#include <cmath>
#include <vector>
#include "include/core/SkDrawable.h"
#include "include/utils/SkNWayCanvas.h"
#include "include/core/SkPicture.h"
#include "include/core/SkPictureRecorder.h"
#include "include/core/SkImageInfo.h"
#include "include/core/SkCanvas.h"
#include "include/core/SkPaint.h"
#include "include/core/SkColor.h"
#include "include/core/SkRect.h"
#include "include/core/SkRRect.h"
#include "include/core/SkPath.h"
#include "include/core/SkPathBuilder.h"
#include "include/core/SkImage.h"
#include "include/core/SkBitmap.h"
#include "include/core/SkPixmap.h"
#include "include/core/SkSamplingOptions.h"
#include "include/core/SkClipOp.h"
#include "include/core/SkMaskFilter.h"
#include "include/core/SkBlurTypes.h"
#include "include/core/SkShader.h"
#include "include/core/SkMatrix.h"
#include "include/core/SkTileMode.h"
#include "include/core/SkSpan.h"
#include "include/core/SkFont.h"
#include "include/core/SkFontMgr.h"
#include "include/core/SkFontArguments.h"
#include "include/core/SkTextBlob.h"
#include "include/core/SkData.h"
#include "include/ports/SkFontMgr_fontconfig.h"
#include "include/ports/SkFontScanner_FreeType.h"
#include <cstring>
#include "include/effects/SkGradient.h"
#include "include/effects/SkImageFilters.h"
#include "include/effects/SkLumaColorFilter.h"
#include "include/effects/SkDashPathEffect.h"
#include "include/core/SkPathUtils.h"
#include "include/core/SkPathEffect.h"
#include "include/core/SkColorFilter.h"
#include "include/core/SkImageFilter.h"
#include "include/core/SkBlendMode.h"

#include <vector>

struct goskia_surface { SkSurface* surface; };
struct goskia_canvas  { SkCanvas*  canvas;  };  // non-owning; tied to surface lifetime
struct goskia_paint   { SkPaint    paint;   };  // value type; heap-alloc for a stable handle
struct goskia_path    { SkPathBuilder builder; };  // m150: builders produce immutable SkPaths
struct goskia_image_filter { sk_sp<SkImageFilter> filter; };

// The text contrast and gamma every surface is made with: Chromium's on Linux,
// where its Skia is built with SK_GAMMA_EXPONENT=1.2 and SK_GAMMA_CONTRAST=0.2.
// Skia's own defaults are a contrast of 0.5 and the sRGB curve, under which
// light text on a dark ground came out about a quarter heavier than
// Chromium's and dark text on a light one a fifth lighter: measured over
// Roboto at 11-24px, the glyph ink was 1.15-1.28x and 0.80-0.89x Chromium's,
// and within 3% at these values for every colour pair. A layer or an
// offscreen surface made from a canvas inherits its surface's props, so the
// surfaces made here are the whole of it.
static constexpr float kGoskiaTextContrast = 0.2f;
static constexpr float kGoskiaTextGamma = 1.2f;

SkSurfaceProps goskia_surface_props(uint32_t flags) {
  return SkSurfaceProps(flags, kUnknown_SkPixelGeometry, kGoskiaTextContrast, kGoskiaTextGamma);
}

static const SkSurfaceProps* goskia_raster_props() {
  static const SkSurfaceProps props = goskia_surface_props(0);
  return &props;
}

extern "C" goskia_surface* goskia_surface_new_raster(int width, int height) {
  auto info = SkImageInfo::MakeN32Premul(width, height);
  auto surf = SkSurfaces::Raster(info, 0, goskia_raster_props());
  if (!surf) return nullptr;
  return new goskia_surface{surf.release()};
}

// The values of goskia.h's goskia_color_space, which this file does not
// include (it declares its own extern "C" surface); kept equal by hand.
enum { GOSKIA_CS_UNTAGGED = 0, GOSKIA_CS_SRGB = 1, GOSKIA_CS_DISPLAY_P3 = 2 };

sk_sp<SkColorSpace> goskia_color_space_for(int cs) {
  switch (cs) {
    case GOSKIA_CS_SRGB: return SkColorSpace::MakeSRGB();
    case GOSKIA_CS_DISPLAY_P3: return SkColorSpace::MakeRGB(SkNamedTransferFn::kSRGB, SkNamedGamut::kDisplayP3);
    default: return nullptr;
  }
}

static int color_space_of(const sk_sp<SkColorSpace>& cs) {
  if (!cs) return GOSKIA_CS_UNTAGGED;
  if (cs->isSRGB()) return GOSKIA_CS_SRGB;
  skcms_Matrix3x3 gamut;
  if (cs->toXYZD50(&gamut)) {
    skcms_Matrix3x3 p3 = SkNamedGamut::kDisplayP3;
    bool same = true;
    for (int r = 0; r < 3 && same; r++)
      for (int c = 0; c < 3 && same; c++)
        if (std::abs(gamut.vals[r][c] - p3.vals[r][c]) > 1e-4) same = false;
    if (same) return GOSKIA_CS_DISPLAY_P3;
  }
  return GOSKIA_CS_UNTAGGED;
}

extern "C" goskia_surface* goskia_surface_new_raster_tagged(int width, int height, int color_space) {
  auto info = SkImageInfo::MakeN32Premul(width, height, goskia_color_space_for(color_space));
  auto surf = SkSurfaces::Raster(info, 0, goskia_raster_props());
  if (!surf) return nullptr;
  return new goskia_surface{surf.release()};
}

extern "C" int goskia_surface_color_space(goskia_surface* s) {
  if (!s || !s->surface) return GOSKIA_CS_UNTAGGED;
  return color_space_of(s->surface->imageInfo().refColorSpace());
}

extern "C" int goskia_surface_read_pixels_rgba_premul_in(goskia_surface* s, void* dst, int dstRowBytes, int color_space) {
  if (!s || !s->surface || !dst) return 0;
  auto info = SkImageInfo::Make(s->surface->width(), s->surface->height(),
                                kRGBA_8888_SkColorType, kPremul_SkAlphaType, goskia_color_space_for(color_space));
  return s->surface->readPixels(info, dst, (size_t)dstRowBytes, 0, 0) ? 1 : 0;
}

extern "C" int goskia_icc_to_srgb(const void* icc, int iccLen, const void* src, void* dst, int npixels) {
  if (!icc || iccLen <= 0 || !src || !dst || npixels <= 0) return -1;
  skcms_ICCProfile profile;
  if (!skcms_Parse(icc, (size_t)iccLen, &profile)) return -1;
  if (skcms_ApproximatelyEqualProfiles(&profile, skcms_sRGB_profile())) return 0;
  return skcms_Transform(src, skcms_PixelFormat_RGBA_8888, skcms_AlphaFormat_Unpremul, &profile,
                         dst, skcms_PixelFormat_RGBA_8888, skcms_AlphaFormat_Unpremul, skcms_sRGB_profile(),
                         (size_t)npixels) ? 1 : -1;
}

// Display P3 as skcms writes it for Skia: sRGB's tone curve over the P3
// primaries (SkNamedGamut::kDisplayP3, D50-adapted), as SkColorSpace's
// toProfile gives for MakeRGB(kSRGB, kDisplayP3).
static const skcms_ICCProfile* goskia_display_p3_profile() {
  static const skcms_ICCProfile profile = [] {
    skcms_ICCProfile p = *skcms_sRGB_profile();
    p.toXYZD50 = SkNamedGamut::kDisplayP3;
    return p;
  }();
  return &profile;
}

extern "C" int goskia_icc_to_display_p3(const void* icc, int iccLen, const void* src, void* dst, int npixels) {
  if (!icc || iccLen <= 0 || !src || !dst || npixels <= 0) return -1;
  skcms_ICCProfile profile;
  if (!skcms_Parse(icc, (size_t)iccLen, &profile)) return -1;
  return skcms_Transform(src, skcms_PixelFormat_RGBA_8888, skcms_AlphaFormat_Unpremul, &profile,
                         dst, skcms_PixelFormat_RGBA_8888, skcms_AlphaFormat_Unpremul, goskia_display_p3_profile(),
                         (size_t)npixels) ? 1 : -1;
}

extern "C" void goskia_surface_delete(goskia_surface* s) {
  if (!s) return;
  if (s->surface) s->surface->unref();
  delete s;
}

extern "C" goskia_canvas* goskia_surface_get_canvas(goskia_surface* s) {
  if (!s || !s->surface) return nullptr;
  return new goskia_canvas{s->surface->getCanvas()};
}

extern "C" void goskia_canvas_draw_rect(goskia_canvas* c, float l, float t,
                                        float r, float b, goskia_paint* p) {
  if (!c || !c->canvas || !p) return;
  c->canvas->drawRect(SkRect::MakeLTRB(l, t, r, b), p->paint);
}

extern "C" void goskia_canvas_draw_rrect(goskia_canvas* c, float l, float t,
                                         float r, float b, float rx, float ry,
                                         goskia_paint* p) {
  if (!c || !c->canvas || !p) return;
  SkRRect rr = SkRRect::MakeRectXY(SkRect::MakeLTRB(l, t, r, b), rx, ry);
  c->canvas->drawRRect(rr, p->paint);
}

extern "C" void goskia_canvas_draw_path(goskia_canvas* c, goskia_path* path,
                                        goskia_paint* p) {
  if (!c || !c->canvas || !path || !p) return;
  SkPath snapshot = path->builder.snapshot();
  // A rectangle on a raster canvas is drawn as one, as Blink draws an SVG <rect>:
  // the path scan rounds a nearly whole edge's coverage a count lower than the
  // rectangle scan does (css-transforms/scale/svg-scale-007).
  SkRect rect;
  if (!c->canvas->recordingContext() && snapshot.isRect(&rect)) {
    c->canvas->drawRect(rect, p->paint);
    return;
  }
  c->canvas->drawPath(snapshot, p->paint);
}

extern "C" goskia_paint* goskia_paint_new(void) {
  return new goskia_paint{};
}

extern "C" void goskia_paint_delete(goskia_paint* p) {
  delete p;
}

extern "C" void goskia_paint_set_color(goskia_paint* p, uint32_t argb) {
  if (!p) return;
  // Declared sRGB, so a tagged destination converts it. An untagged
  // destination takes the bytes as they are, which is what setColor did.
  static const sk_sp<SkColorSpace> srgb = SkColorSpace::MakeSRGB();
  p->paint.setColor4f(SkColor4f::FromColor(SkColor(argb)), srgb.get());
}

extern "C" void goskia_paint_set_color4f_in(goskia_paint* p, float r, float g, float b, float a, int color_space) {
  if (!p) return;
  sk_sp<SkColorSpace> space = goskia_color_space_for(color_space);
  if (!space) space = SkColorSpace::MakeSRGB();
  p->paint.setColor4f(SkColor4f{r, g, b, a}, space.get());
}

extern "C" void goskia_paint_set_anti_alias(goskia_paint* p, int on) {
  if (!p) return;
  p->paint.setAntiAlias(on != 0);
}

extern "C" void goskia_paint_set_style(goskia_paint* p, int style) {
  if (!p) return;
  // Mirrors SkPaint::Style ordering: kFill_Style=0, kStroke_Style=1.
  p->paint.setStyle(static_cast<SkPaint::Style>(style));
}

extern "C" void goskia_paint_set_stroke_width(goskia_paint* p, float width) {
  if (!p) return;
  p->paint.setStrokeWidth(width);
}

extern "C" goskia_path* goskia_path_new(void) {
  return new goskia_path{};
}

extern "C" void goskia_path_delete(goskia_path* p) {
  delete p;
}

extern "C" void goskia_path_move_to(goskia_path* p, float x, float y) {
  if (!p) return;
  p->builder.moveTo(x, y);
}

extern "C" void goskia_path_add_polygon(goskia_path* p, const float* xy, int count, int close) {
  if (!p || !xy || count < 1) return;
  p->builder.moveTo(xy[0], xy[1]);
  for (int i = 1; i < count; i++) p->builder.lineTo(xy[2 * i], xy[2 * i + 1]);
  if (close) p->builder.close();
}

extern "C" void goskia_path_line_to(goskia_path* p, float x, float y) {
  if (!p) return;
  p->builder.lineTo(x, y);
}

extern "C" void goskia_path_quad_to(goskia_path* p, float x1, float y1,
                                    float x2, float y2) {
  if (!p) return;
  p->builder.quadTo(x1, y1, x2, y2);
}

extern "C" void goskia_path_cubic_to(goskia_path* p, float x1, float y1,
                                     float x2, float y2, float x3, float y3) {
  if (!p) return;
  p->builder.cubicTo(x1, y1, x2, y2, x3, y3);
}

extern "C" void goskia_path_close(goskia_path* p) {
  if (!p) return;
  p->builder.close();
}

// goskia_path_stroked is the area a stroke of src covers, as a new path to
// fill: Skia's stroker, with its caps, joins, miter limit and, when dash holds
// an even number of intervals, dashes. ctm, when given, is the matrix the
// result will be drawn under, which the stroker uses for its precision. nullptr
// for a width that strokes nothing.
extern "C" goskia_path* goskia_path_stroked(goskia_path* src, float width, int cap, int join,
                                            float miter, const float* dash, int dashCount,
                                            float phase, const float* ctm) {
  if (!src || !(width > 0)) return nullptr;
  SkPaint paint;
  paint.setStyle(SkPaint::kStroke_Style);
  paint.setStrokeWidth(width);
  if (cap < 0 || cap > (int)SkPaint::kLast_Cap) cap = (int)SkPaint::kButt_Cap;
  if (join < 0 || join > (int)SkPaint::kLast_Join) join = (int)SkPaint::kMiter_Join;
  paint.setStrokeCap((SkPaint::Cap)cap);
  paint.setStrokeJoin((SkPaint::Join)join);
  paint.setStrokeMiter(miter);
  if (dash && dashCount >= 2 && dashCount % 2 == 0) {
    paint.setPathEffect(SkDashPathEffect::Make(SkSpan<const SkScalar>(dash, (size_t)dashCount), phase));
  }
  SkMatrix matrix = SkMatrix::I();
  if (ctm) matrix.setAll(ctm[0], ctm[1], ctm[2], ctm[3], ctm[4], ctm[5], 0, 0, 1);
  auto out = new goskia_path;
  skpathutils::FillPathWithPaint(src->builder.snapshot(), paint, &out->builder, nullptr, matrix);
  return out;
}

// goskia_path_transform maps the path through an affine matrix in SkMatrix's
// row order, in place.
extern "C" void goskia_path_transform(goskia_path* p, const float* m) {
  if (!p || !m) return;
  SkMatrix matrix;
  matrix.setAll(m[0], m[1], m[2], m[3], m[4], m[5], 0, 0, 1);
  p->builder = SkPathBuilder(p->builder.snapshot().makeTransform(matrix));
}

// goskia_path_set_even_odd picks the fill rule the path is drawn and clipped
// with: even-odd when evenOdd is non-zero, nonzero winding (Skia's default)
// otherwise.
extern "C" void goskia_path_set_even_odd(goskia_path* p, int evenOdd) {
  if (!p) return;
  p->builder.setFillType(evenOdd ? SkPathFillType::kEvenOdd : SkPathFillType::kWinding);
}

extern "C" int goskia_surface_read_pixels(goskia_surface* s, void* dst, int dstRowBytes) {
  if (!s || !s->surface || !dst) return 0;
  auto info = SkImageInfo::MakeN32Premul(s->surface->width(), s->surface->height());
  bool ok = s->surface->readPixels(info, dst, (size_t)dstRowBytes, 0, 0);
  return ok ? 1 : 0;
}

// Read back one rectangle of the surface (N32 premul), rather than all of it.
//
// The whole-surface read above is what a caller pays even when it knows only a
// strip of the window changed: readPixels sizes its copy from the surface, so a
// one-pixel change still costs a copy of the framebuffer out of Skia. This takes
// the destination's extent from the caller instead, and srcX/srcY say where in
// the surface it starts — the same arguments SkSurface::readPixels has always
// had and this binding did not pass on.
extern "C" int goskia_surface_read_pixels_rect(goskia_surface* s, void* dst, int dstRowBytes,
                                               int srcX, int srcY, int width, int height) {
  if (!s || !s->surface || !dst) return 0;
  if (width <= 0 || height <= 0) return 0;
  if (srcX < 0 || srcY < 0) return 0;
  if (srcX + width > s->surface->width() || srcY + height > s->surface->height()) return 0;
  auto info = SkImageInfo::MakeN32Premul(width, height);
  bool ok = s->surface->readPixels(info, dst, (size_t)dstRowBytes, srcX, srcY);
  return ok ? 1 : 0;
}

// Read back as straight (non-premultiplied) RGBA, whatever the surface's own
// layout is.
//
// readPixels converts to the destination's SkImageInfo, so naming RGBA_8888 and
// unpremul here asks Skia to do the channel swizzle and the unpremultiply in
// its own optimised loops, straight into the caller's buffer. A caller that
// wants that format was otherwise reading N32 premul and converting it in a
// second pass over its own copy — two passes over the window and an extra
// buffer, per frame.
// Read back as premultiplied RGBA, which is the layout Go's image.RGBA uses:
// RGBA byte order *and* premultiplied alpha. The unpremultiplied read below it
// is for a caller that wants straight colours; a caller filling an image.RGBA
// wants this one, and reading the other into one is a silent halving of every
// translucent pixel's colour.
extern "C" int goskia_surface_read_pixels_rgba_premul(goskia_surface* s, void* dst,
                                                      int dstRowBytes) {
  if (!s || !s->surface || !dst) return 0;
  auto info = SkImageInfo::Make(s->surface->width(), s->surface->height(),
                                kRGBA_8888_SkColorType, kPremul_SkAlphaType);
  bool ok = s->surface->readPixels(info, dst, (size_t)dstRowBytes, 0, 0);
  return ok ? 1 : 0;
}

extern "C" int goskia_surface_read_pixels_rgba(goskia_surface* s, void* dst, int dstRowBytes) {
  if (!s || !s->surface || !dst) return 0;
  auto info = SkImageInfo::Make(s->surface->width(), s->surface->height(),
                                kRGBA_8888_SkColorType, kUnpremul_SkAlphaType);
  bool ok = s->surface->readPixels(info, dst, (size_t)dstRowBytes, 0, 0);
  return ok ? 1 : 0;
}

// goskia_surface_write_rgba_premul uploads premultiplied RGBA into the surface.
//
// The other direction of read_pixels_rgba_premul, and it exists for the same
// reason: a Go image.RGBA holds premultiplied bytes, so a caller handing one
// over has to say so or every translucent pixel is uploaded too bright.
//
// It is what lets the CPU and GPU canvas paths be interchangeable *per
// operation* rather than only per canvas: the image is the source of truth
// between draws, so the GPU path uploads it, draws, and reads it back.
extern "C" int goskia_surface_write_rgba_premul(goskia_surface* s, const void* src,
                                                int srcRowBytes) {
  if (!s || !s->surface || !src) return 0;
  auto info = SkImageInfo::Make(s->surface->width(), s->surface->height(),
                                kRGBA_8888_SkColorType, kPremul_SkAlphaType);
  SkPixmap pixmap(info, src, (size_t)srcRowBytes);
  s->surface->writePixels(pixmap, 0, 0);
  return 1;
}

// goskia_paint_set_blend_mode_clear makes a paint erase rather than paint.
//
// canvas's clearRect() is not a fill with transparent black — under source-over
// that would do nothing at all. It replaces the destination, which is a blend
// mode.
extern "C" void goskia_paint_set_blend_mode_clear(goskia_paint* p) {
  if (!p) return;
  p->paint.setBlendMode(SkBlendMode::kClear);
}

// --- Canvas state ------------------------------------------------------------

extern "C" int goskia_canvas_save(goskia_canvas* c) {
  if (!c || !c->canvas) return 0;
  return c->canvas->save();
}

extern "C" void goskia_canvas_restore(goskia_canvas* c) {
  if (!c || !c->canvas) return;
  c->canvas->restore();
}

extern "C" void goskia_canvas_restore_to_count(goskia_canvas* c, int count) {
  if (!c || !c->canvas) return;
  c->canvas->restoreToCount(count);
}

extern "C" int goskia_canvas_save_layer_alpha(goskia_canvas* c, float l, float t,
                                              float r, float b, uint8_t alpha) {
  if (!c || !c->canvas) return 0;
  SkRect bounds = SkRect::MakeLTRB(l, t, r, b);
  // On a raster canvas a layer restored at a paint alpha goes through the
  // legacy 8-bit sprite blend, which is a count off the exact result. A colour
  // filter takes the raster pipeline.
  if (alpha != 255 && !c->canvas->recordingContext()) {
    float m[20] = {1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, alpha / 255.0f, 0};
    SkPaint paint;
    paint.setColorFilter(SkColorFilters::Matrix(m));
    return c->canvas->saveLayer(&bounds, &paint);
  }
  return c->canvas->saveLayerAlpha(&bounds, alpha);
}

extern "C" int goskia_canvas_save_layer_paint(goskia_canvas* c, float l, float t,
                                             float r, float b, goskia_paint* p) {
  if (!c || !c->canvas) return 0;
  SkRect bounds = SkRect::MakeLTRB(l, t, r, b);
  return c->canvas->saveLayer(&bounds, p ? &p->paint : nullptr);
}

extern "C" int goskia_canvas_save_layer_backdrop(goskia_canvas* c, float l, float t,
                                                float r, float b, goskia_paint* p,
                                                goskia_image_filter* backdrop) {
  if (!c || !c->canvas) return 0;
  SkRect bounds = SkRect::MakeLTRB(l, t, r, b);
  SkCanvas::SaveLayerRec rec(&bounds, p ? &p->paint : nullptr,
                             backdrop ? backdrop->filter.get() : nullptr, 0);
  return c->canvas->saveLayer(rec);
}

extern "C" void goskia_canvas_translate(goskia_canvas* c, float dx, float dy) {
  if (!c || !c->canvas) return;
  c->canvas->translate(dx, dy);
}

// snapRasterLinear rounds the linear part of a matrix on a raster canvas to
// 1/65536ths, and snapRasterShift its translation to 1/1024ths: two transforms that come to the same one by
// different arithmetic -- rotate: against a matrix -- then scan the same, and a
// rotation far below a pixel's reach stays axis-aligned, which a raster scan
// cannot tell apart from one a compositor would have drawn straight
// (css-transforms/animation/rotate-transform-equivalent,
// css-masking/mask-svg-content/mask-with-rotation).
static float snapRasterLinear(float v) { return std::round(v * 65536.0f) / 65536.0f; }
static float snapRasterShift(float v) { return std::round(v * 1024.0f) / 1024.0f; }

extern "C" void goskia_canvas_concat(goskia_canvas* c, const float* m) {
  if (!c || !c->canvas || !m) return;
  // SkMatrix::MakeAll takes the nine members of a 3x3; an affine transform
  // fixes the last row at [0 0 1], so the caller passes six and this fills in
  // the perspective row. CSS 2D transforms are always affine.
  if (!c->canvas->recordingContext()) {
    c->canvas->concat(SkMatrix::MakeAll(snapRasterLinear(m[0]), snapRasterLinear(m[1]), snapRasterShift(m[2]),
                                        snapRasterLinear(m[3]), snapRasterLinear(m[4]), snapRasterShift(m[5]),
                                        0.0f, 0.0f, 1.0f));
    return;
  }
  c->canvas->concat(SkMatrix::MakeAll(m[0], m[1], m[2],
                                      m[3], m[4], m[5],
                                      0.0f, 0.0f, 1.0f));
}

extern "C" void goskia_canvas_concat9(goskia_canvas* c, const float* m) {
  if (!c || !c->canvas || !m) return;
  // The full nine members of a 3x3, perspective row included — what a CSS 3D
  // transform flattens to. Row-major, as SkMatrix::MakeAll takes them.
  if (!c->canvas->recordingContext() && m[6] == 0 && m[7] == 0 && m[8] == 1) {
    c->canvas->concat(SkMatrix::MakeAll(snapRasterLinear(m[0]), snapRasterLinear(m[1]), snapRasterShift(m[2]),
                                        snapRasterLinear(m[3]), snapRasterLinear(m[4]), snapRasterShift(m[5]),
                                        0.0f, 0.0f, 1.0f));
    return;
  }
  c->canvas->concat(SkMatrix::MakeAll(m[0], m[1], m[2],
                                      m[3], m[4], m[5],
                                      m[6], m[7], m[8]));
}

extern "C" void goskia_canvas_clip_rect(goskia_canvas* c, float l, float t,
                                        float r, float b) {
  if (!c || !c->canvas) return;
  c->canvas->clipRect(SkRect::MakeLTRB(l, t, r, b), SkClipOp::kIntersect, true);
}

// rrect_from builds an SkRRect from the 8-float corner layout the header
// documents. Kept as a helper so every radii consumer agrees on the order.
static SkRRect rrect_from(float l, float t, float r, float b, const float* radii) {
  SkRRect rr;
  SkVector corners[4] = {
      {radii[0], radii[1]}, {radii[2], radii[3]},
      {radii[4], radii[5]}, {radii[6], radii[7]},
  };
  rr.setRectRadii(SkRect::MakeLTRB(l, t, r, b), corners);
  return rr;
}

extern "C" void goskia_canvas_clip_rrect(goskia_canvas* c, float l, float t,
                                         float r, float b, const float* radii) {
  if (!c || !c->canvas || !radii) return;
  c->canvas->clipRRect(rrect_from(l, t, r, b, radii), SkClipOp::kIntersect, true);
}

extern "C" void goskia_canvas_clip_path(goskia_canvas* c, goskia_path* path) {
  if (!c || !c->canvas || !path) return;
  // snapshot(), not detach(): the builder keeps its contents so the same path
  // can be clipped with and then drawn, which is how a clip-path that also
  // paints a border is built.
  c->canvas->clipPath(path->builder.snapshot(), SkClipOp::kIntersect, true);
}

extern "C" void goskia_canvas_clear(goskia_canvas* c, uint32_t argb) {
  if (!c || !c->canvas) return;
  c->canvas->clear(SkColor(argb));
}

// --- Rounded rectangles with per-corner radii ---------------------------------

extern "C" void goskia_canvas_draw_rrect_corners(goskia_canvas* c, float l,
                                                 float t, float r, float b,
                                                 const float* radii,
                                                 goskia_paint* p) {
  if (!c || !c->canvas || !radii || !p) return;
  c->canvas->drawRRect(rrect_from(l, t, r, b, radii), p->paint);
}

extern "C" void goskia_canvas_draw_drrect(goskia_canvas* c,
                                          float ol, float ot, float orr, float ob,
                                          const float* outerRadii,
                                          float il, float it, float ir, float ib,
                                          const float* innerRadii,
                                          goskia_paint* p) {
  if (!c || !c->canvas || !outerRadii || !innerRadii || !p) return;
  c->canvas->drawDRRect(rrect_from(ol, ot, orr, ob, outerRadii),
                        rrect_from(il, it, ir, ib, innerRadii), p->paint);
}

// --- Images --------------------------------------------------------------------

struct goskia_image { sk_sp<SkImage> image; };

// image_from_copy allocates a bitmap of `info`, copies the caller's rows in,
// and snapshots it as an immutable SkImage. The copy is the contract: the Go
// slice behind `pixels` is free the moment the constructor returns.
static goskia_image* image_from_copy(const SkImageInfo& raw, const void* pixels,
                                     int rowBytes) {
  // Decoded pixels are sRGB; saying so is what lets a tagged surface convert
  // them. An untagged surface ignores the tag.
  SkImageInfo info = raw.colorSpace() ? raw : raw.makeColorSpace(SkColorSpace::MakeSRGB());
  SkBitmap bitmap;
  if (!bitmap.tryAllocPixels(info)) return nullptr;
  SkPixmap src(info, pixels, (size_t)rowBytes);
  if (!bitmap.writePixels(src, 0, 0)) return nullptr;
  bitmap.setImmutable();
  auto image = SkImages::RasterFromBitmap(bitmap);
  if (!image) return nullptr;
  return new goskia_image{std::move(image)};
}

extern "C" goskia_image* goskia_image_new_rgba_unpremul(const void* pix, int width,
                                                        int height, int rowBytes) {
  if (!pix || width <= 0 || height <= 0) return nullptr;
  auto info = SkImageInfo::Make(width, height, kRGBA_8888_SkColorType,
                                kUnpremul_SkAlphaType);
  return image_from_copy(info, pix, rowBytes);
}

extern "C" goskia_image* goskia_image_new_rgba_premul(const void* pix, int width,
                                                      int height, int rowBytes) {
  if (!pix || width <= 0 || height <= 0) return nullptr;
  auto info = SkImageInfo::Make(width, height, kRGBA_8888_SkColorType,
                                kPremul_SkAlphaType);
  return image_from_copy(info, pix, rowBytes);
}

extern "C" goskia_image* goskia_image_new_a8(const void* alpha, int width,
                                             int height, int rowBytes) {
  if (!alpha || width <= 0 || height <= 0) return nullptr;
  return image_from_copy(SkImageInfo::MakeA8(width, height), alpha, rowBytes);
}

extern "C" void goskia_image_delete(goskia_image* img) {
  delete img;
}

// ---- display lists ----------------------------------------------------------

struct goskia_recorder {
  SkPictureRecorder recorder;
  goskia_canvas canvas;  // non-owning view of the recording canvas
};
struct goskia_picture { sk_sp<SkPicture> picture; };

extern "C" goskia_recorder* goskia_recorder_new(float width, float height) {
  if (width <= 0 || height <= 0) return nullptr;
  auto* r = new goskia_recorder();
  r->canvas.canvas = r->recorder.beginRecording(SkRect::MakeWH(width, height));
  if (!r->canvas.canvas) { delete r; return nullptr; }
  return r;
}

extern "C" goskia_canvas* goskia_recorder_canvas(goskia_recorder* r) {
  return r ? &r->canvas : nullptr;
}

extern "C" goskia_picture* goskia_recorder_finish(goskia_recorder* r) {
  if (!r) return nullptr;
  sk_sp<SkPicture> picture = r->recorder.finishRecordingAsPicture();
  delete r;
  if (!picture) return nullptr;
  auto* p = new goskia_picture();
  p->picture = std::move(picture);
  return p;
}

// Live drawables; see goskia.h.
struct goskia_drawable { sk_sp<SkDrawable> drawable; };

extern "C" void goskiaDrawableDraw(uintptr_t id, goskia_canvas* canvas);

namespace {
class CallbackDrawable final : public SkDrawable {
 public:
  CallbackDrawable(uintptr_t id, const SkRect& bounds) : id_(id), bounds_(bounds) {}

 protected:
  SkRect onGetBounds() override { return bounds_; }
  void onDraw(SkCanvas* canvas) override {
    goskia_canvas view;
    view.canvas = canvas;
    goskiaDrawableDraw(id_, &view);
  }

 private:
  uintptr_t id_;
  SkRect bounds_;
};
}  // namespace

extern "C" goskia_drawable* goskia_drawable_new_callback(uintptr_t id, float l, float t, float r, float b) {
  auto* d = new goskia_drawable();
  d->drawable = sk_make_sp<CallbackDrawable>(id, SkRect::MakeLTRB(l, t, r, b));
  return d;
}

extern "C" goskia_drawable* goskia_recorder_finish_drawable(goskia_recorder* r) {
  if (!r) return nullptr;
  sk_sp<SkDrawable> drawable = r->recorder.finishRecordingAsDrawable();
  delete r;
  if (!drawable) return nullptr;
  auto* d = new goskia_drawable();
  d->drawable = std::move(drawable);
  return d;
}

extern "C" void goskia_drawable_delete(goskia_drawable* d) { delete d; }

extern "C" void goskia_canvas_draw_drawable(goskia_canvas* c, goskia_drawable* d) {
  if (!c || !c->canvas || !d || !d->drawable) return;
  c->canvas->drawDrawable(d->drawable.get());
}

namespace {
// PlayCanvas hands every call on to target, and draws a drawable instead of
// handing it on: a recording would keep it.
class PlayCanvas final : public SkNWayCanvas {
 public:
  explicit PlayCanvas(SkCanvas* target)
      : SkNWayCanvas(target->imageInfo().width(), target->imageInfo().height()) {
    // The state target is in, before it is added and would be given it twice.
    this->clipRect(SkRect::Make(target->getDeviceClipBounds()));
    this->setMatrix(target->getLocalToDevice());
    this->addCanvas(target);
  }

 protected:
  void onDrawDrawable(SkDrawable* drawable, const SkMatrix* matrix) override {
    drawable->draw(this, matrix);
  }
};
}  // namespace

extern "C" void goskia_canvas_play_drawable(goskia_canvas* c, goskia_drawable* d) {
  if (!c || !c->canvas || !d || !d->drawable) return;
  PlayCanvas play(c->canvas);
  d->drawable->draw(&play);
}

extern "C" void goskia_recorder_delete(goskia_recorder* r) { delete r; }
extern "C" void goskia_picture_delete(goskia_picture* p) { delete p; }

extern "C" size_t goskia_picture_bytes(goskia_picture* p) {
  return (p && p->picture) ? p->picture->approximateBytesUsed() : 0;
}

extern "C" void goskia_canvas_draw_picture(goskia_canvas* c, goskia_picture* p, float dx, float dy) {
  if (!c || !c->canvas || !p || !p->picture) return;
  SkMatrix m = SkMatrix::Translate(dx, dy);
  c->canvas->drawPicture(p->picture, &m, nullptr);
}

extern "C" int goskia_image_scale_pixels(const void* src, int sw, int sh, int srcRowBytes,
                                         void* dst, int dw, int dh, int dstRowBytes,
                                         int premul) {
  if (!src || !dst || sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0) return 0;
  SkAlphaType at = premul ? kPremul_SkAlphaType : kUnpremul_SkAlphaType;
  auto srcInfo = SkImageInfo::Make(sw, sh, kRGBA_8888_SkColorType, at);
  SkPixmap srcPixmap(srcInfo, src, (size_t)srcRowBytes);
  // No copy: scalePixels reads the caller's rows once, synchronously, and the
  // image is dropped before this returns.
  auto image = SkImages::RasterFromPixmap(srcPixmap, nullptr, nullptr);
  if (!image) return 0;
  auto dstInfo = SkImageInfo::Make(dw, dh, kRGBA_8888_SkColorType, at);
  SkPixmap dstPixmap(dstInfo, dst, (size_t)dstRowBytes);
  // Chromium's default image quality: SkFilterMode::kLinear with
  // SkMipmapMode::kNearest. Matching the kernel is the point — a sharper one
  // renders every photograph a few counts off the browser this engine is
  // measured against.
  SkSamplingOptions sampling(SkFilterMode::kLinear, SkMipmapMode::kNearest);
  return image->scalePixels(dstPixmap, sampling, SkImage::kDisallow_CachingHint) ? 1 : 0;
}

struct goskia_typeface { sk_sp<SkTypeface> tf; };

// One font manager for every typeface-from-data: it only exists to run the
// scanner over the bytes, and building a fontconfig universe per font is
// pure waste.
static SkFontMgr* goskia_font_mgr() {
  static sk_sp<SkFontMgr> mgr =
      SkFontMgr_New_FontConfig(nullptr, SkFontScanner_Make_FreeType());
  return mgr.get();
}

static goskia_typeface* goskia_typeface_from_skdata(sk_sp<SkData> skdata, float wght);

extern "C" goskia_typeface* goskia_typeface_new_from_data(const void* data, size_t len, float wght) {
  if (!data || len == 0) return nullptr;
  return goskia_typeface_from_skdata(SkData::MakeWithCopy(data, len), wght);
}

// The bytes are read where they lie, for as long as the typeface or anything
// cloned from it is alive: the caller's to keep mapped and unchanged.
extern "C" goskia_typeface* goskia_typeface_new_from_borrowed_data(const void* data, size_t len, float wght) {
  if (!data || len == 0) return nullptr;
  return goskia_typeface_from_skdata(SkData::MakeWithoutCopy(data, len), wght);
}

static goskia_typeface* goskia_typeface_from_skdata(sk_sp<SkData> skdata, float wght) {
  auto tf = goskia_font_mgr()->makeFromData(skdata, 0);
  if (!tf) return nullptr;
  if (wght > 0) {
    SkFontArguments::VariationPosition::Coordinate coord{
        SkSetFourByteTag('w', 'g', 'h', 't'), wght};
    SkFontArguments::VariationPosition pos{&coord, 1};
    SkFontArguments args;
    args.setVariationDesignPosition(pos);
    if (auto cloned = tf->makeClone(args)) tf = cloned;
  }
  return new goskia_typeface{std::move(tf)};
}

extern "C" void goskia_typeface_delete(goskia_typeface* t) { delete t; }

extern "C" goskia_image* goskia_surface_snapshot(goskia_surface* s) {
  if (!s || !s->surface) return nullptr;
  auto image = s->surface->makeImageSnapshot();
  if (!image) return nullptr;
  return new goskia_image{std::move(image)};
}

// The hinting every glyph run is drawn with (goskia_set_text_hinting):
// none by default, the way Chromium draws with --font-render-hinting=none.
static std::atomic<int> gTextHinting{(int)SkFontHinting::kNone};

extern "C" void goskia_set_text_hinting(int hinting) {
  if (hinting < (int)SkFontHinting::kNone || hinting > (int)SkFontHinting::kFull) return;
  gTextHinting.store(hinting);
}

static SkFontHinting goskia_text_hinting() { return (SkFontHinting)gTextHinting.load(); }

static std::atomic<bool> gTextAliased{false};

extern "C" void goskia_set_text_aliased(int aliased) { gTextAliased.store(aliased != 0); }

static SkFont::Edging goskia_text_edging() {
  return gTextAliased.load() ? SkFont::Edging::kAlias : SkFont::Edging::kAntiAlias;
}

static SkFont goskia_text_font(goskia_typeface* tf, float size, int embolden) {
  SkFont font(tf->tf, size);
  font.setEdging(goskia_text_edging());
  font.setHinting(goskia_text_hinting());
  font.setSubpixel(true);
  font.setEmbolden(embolden != 0);
  return font;
}

extern "C" void goskia_canvas_draw_glyphs(goskia_canvas* c, goskia_typeface* tf, float size,
                                          int embolden, const uint16_t* glyphs,
                                          const float* xy, int count, goskia_paint* p) {
  if (!c || !c->canvas || !tf || !tf->tf || !glyphs || !xy || count <= 0 || size <= 0 || !p) return;
  SkFont font = goskia_text_font(tf, size, embolden);
  SkTextBlobBuilder builder;
  const auto& run = builder.allocRunPos(font, count);
  std::memcpy(run.glyphs, glyphs, (size_t)count * sizeof(uint16_t));
  std::memcpy(run.pos, xy, (size_t)count * 2 * sizeof(float));
  auto blob = builder.make();
  if (!blob) return;
  c->canvas->drawTextBlob(blob, 0, 0, p->paint);
}

// goskia_typeface_glyph_bounds is the union of the glyphs' outline bounds,
// each offset to its position, with the same font flags as the draw: what
// canvas measureText's actualBoundingBox values are, without drawing. Writes
// left, top, right, bottom to out and returns 1, or 0 when no glyph has ink.
extern "C" int goskia_typeface_glyph_bounds(goskia_typeface* tf, float size, int embolden,
                                            const uint16_t* glyphs, const float* xy, int count,
                                            float* out) {
  if (!tf || !tf->tf || !glyphs || !xy || count <= 0 || size <= 0 || !out) return 0;
  SkFont font = goskia_text_font(tf, size, embolden);
  std::vector<SkRect> bounds((size_t)count);
  font.getBounds(SkSpan(glyphs, (size_t)count), SkSpan(bounds), nullptr);
  SkRect all = SkRect::MakeEmpty();
  for (int i = 0; i < count; i++) {
    if (bounds[i].isEmpty()) continue;
    all.join(bounds[i].makeOffset(xy[2 * i], xy[2 * i + 1]));
  }
  if (all.isEmpty()) return 0;
  out[0] = all.fLeft;
  out[1] = all.fTop;
  out[2] = all.fRight;
  out[3] = all.fBottom;
  return 1;
}

extern "C" int goskia_draw_glyphs_rgba(void* dst, int dw, int dh, int dstRowBytes,
                                       goskia_typeface* tf, float size, uint32_t argb,
                                       int embolden, const uint16_t* glyphs,
                                       const float* xy, int count) {
  if (!dst || !tf || !tf->tf || !glyphs || !xy || count <= 0 || size <= 0) return 0;
  auto dstInfo = SkImageInfo::Make(dw, dh, kRGBA_8888_SkColorType, kPremul_SkAlphaType);
  auto surface = SkSurfaces::WrapPixels(dstInfo, dst, (size_t)dstRowBytes, goskia_raster_props());
  if (!surface) return 0;
  SkFont font(tf->tf, size);
  font.setEdging(goskia_text_edging());
  font.setHinting(goskia_text_hinting());
  font.setSubpixel(true);
  font.setEmbolden(embolden != 0);
  SkTextBlobBuilder builder;
  const auto& run = builder.allocRunPos(font, count);
  std::memcpy(run.glyphs, glyphs, (size_t)count * sizeof(uint16_t));
  std::memcpy(run.pos, xy, (size_t)count * 2 * sizeof(float));
  auto blob = builder.make();
  if (!blob) return 0;
  SkPaint paint;
  paint.setColor(argb);
  paint.setAntiAlias(true);
  surface->getCanvas()->drawTextBlob(blob, 0, 0, paint);
  return 1;
}

extern "C" int goskia_image_draw_rect_rgba(const void* src, int sw, int sh, int srcRowBytes,
                                           void* dst, int dw, int dh, int dstRowBytes,
                                           float sx0, float sy0, float sx1, float sy1,
                                           float dx0, float dy0, float dx1, float dy1,
                                           int premul) {
  if (!src || !dst || sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0) return 0;
  SkAlphaType at = premul ? kPremul_SkAlphaType : kUnpremul_SkAlphaType;
  auto srcInfo = SkImageInfo::Make(sw, sh, kRGBA_8888_SkColorType, at);
  SkPixmap srcPixmap(srcInfo, src, (size_t)srcRowBytes);
  auto image = SkImages::RasterFromPixmap(srcPixmap, nullptr, nullptr);
  if (!image) return 0;
  auto dstInfo = SkImageInfo::Make(dw, dh, kRGBA_8888_SkColorType, at);
  auto surface = SkSurfaces::WrapPixels(dstInfo, dst, (size_t)dstRowBytes, goskia_raster_props());
  if (!surface) return 0;
  SkSamplingOptions sampling(SkFilterMode::kLinear, SkMipmapMode::kNearest);
  surface->getCanvas()->drawImageRect(image,
      SkRect::MakeLTRB(sx0, sy0, sx1, sy1), SkRect::MakeLTRB(dx0, dy0, dx1, dy1),
      sampling, nullptr, SkCanvas::kFast_SrcRectConstraint);
  return 1;
}

extern "C" void goskia_canvas_draw_image(goskia_canvas* c, goskia_image* img,
                                         float x, float y, goskia_paint* p) {
  if (!c || !c->canvas || !img || !img->image) return;
  c->canvas->drawImage(img->image, x, y, SkSamplingOptions(),
                       p ? &p->paint : nullptr);
}

// goskia_canvas_draw_image_rect_nearest is draw_image_rect sampled by nearest
// neighbour: canvas 2D's imageSmoothingEnabled = false, and pixel art.
extern "C" void goskia_canvas_draw_image_rect_nearest(goskia_canvas* c, goskia_image* img,
                                                      float sl, float st, float sr, float sb,
                                                      float dl, float dt, float dr, float db,
                                                      goskia_paint* p) {
  if (!c || !c->canvas || !img || !img->image) return;
  c->canvas->drawImageRect(img->image, SkRect::MakeLTRB(sl, st, sr, sb),
                           SkRect::MakeLTRB(dl, dt, dr, db),
                           SkSamplingOptions(SkFilterMode::kNearest),
                           p ? &p->paint : nullptr,
                           SkCanvas::kFast_SrcRectConstraint);
}

extern "C" void goskia_canvas_draw_image_rect(goskia_canvas* c, goskia_image* img,
                                              float sl, float st, float sr, float sb,
                                              float dl, float dt, float dr, float db,
                                              goskia_paint* p) {
  if (!c || !c->canvas || !img || !img->image) return;
  // Linear, not the default nearest: this is the scaling blit, and nearest
  // turned every image drawn at a size other than its own into blocks —
  // browsers filter here (Chromium draws page images with linear sampling),
  // and a 1:1 blit at integer coordinates samples pixel centres either way,
  // so the unscaled case loses nothing.
  c->canvas->drawImageRect(img->image, SkRect::MakeLTRB(sl, st, sr, sb),
                           SkRect::MakeLTRB(dl, dt, dr, db),
                           SkSamplingOptions(SkFilterMode::kLinear),
                           p ? &p->paint : nullptr,
                           SkCanvas::kFast_SrcRectConstraint);
}

// --- Blur ----------------------------------------------------------------------

extern "C" void goskia_paint_set_blur(goskia_paint* p, float sigma, int style) {
  if (!p) return;
  // A non-positive sigma clears the filter rather than asking Skia for a blur
  // of nothing: MakeBlur documents sigma > 0, and a caller reusing one paint
  // across primitives needs a way back to unblurred.
  if (!(sigma > 0)) {
    p->paint.setMaskFilter(nullptr);
    return;
  }
  if (style < 0 || style > kLastEnum_SkBlurStyle) style = kNormal_SkBlurStyle;
  p->paint.setMaskFilter(SkMaskFilter::MakeBlur((SkBlurStyle)style, sigma));
}

// --- Shaders -------------------------------------------------------------------

struct goskia_shader { sk_sp<SkShader> shader; };

namespace {

// gradient_input owns the colour and position arrays for the duration of a
// factory call. SkGradient::Colors holds SkSpans over them and does not copy,
// so they have to outlive the call that builds the shader — which they do,
// being locals of the caller below.
struct gradient_input {
  std::vector<SkColor4f> colors;
  std::vector<float> positions;
};

bool build_gradient_input(const uint32_t* argb, const float* pos, int count,
                          gradient_input* out) {
  if (!argb || count < 2) return false;
  out->colors.reserve(count);
  for (int i = 0; i < count; i++) {
    // The Go side passes 0xAARRGGBB, unpremultiplied — SkColor's own order.
    out->colors.push_back(SkColor4f::FromColor((SkColor)argb[i]));
  }
  if (pos) out->positions.assign(pos, pos + count);
  return true;
}

// The caller's 6 floats are SkMatrix's affine row order: scaleX, skewX, transX,
// skewY, scaleY, transY. Null means no local matrix.
const SkMatrix* build_local_matrix(const float* lm, SkMatrix* storage) {
  if (!lm) return nullptr;
  storage->setAll(lm[0], lm[1], lm[2], lm[3], lm[4], lm[5], 0, 0, 1);
  return storage;
}

SkGradient make_gradient(const gradient_input& in, int tileMode, int inPremul) {
  if (tileMode < 0 || tileMode > (int)SkTileMode::kLastTileMode) {
    tileMode = (int)SkTileMode::kClamp;
  }
  SkGradient::Colors colors(
      SkSpan<const SkColor4f>(in.colors.data(), in.colors.size()),
      SkSpan<const float>(in.positions.data(), in.positions.size()),
      (SkTileMode)tileMode);
  // Premultiplied sRGB is what CSS interpolates gradients in by default, and
  // is the difference between a fade to transparent that keeps its hue and one
  // that darkens towards the transparent stop's nominal RGB.
  SkGradient::Interpolation interpolation{
      inPremul ? SkGradient::Interpolation::InPremul::kYes
               : SkGradient::Interpolation::InPremul::kNo,
      SkGradient::Interpolation::ColorSpace::kSRGB,
      SkGradient::Interpolation::HueMethod::kShorter,
  };
  return SkGradient(colors, interpolation);
}

goskia_shader* wrap_shader(sk_sp<SkShader> shader) {
  if (!shader) return nullptr;
  return new goskia_shader{std::move(shader)};
}

}  // namespace

extern "C" goskia_shader* goskia_shader_new_linear(const float* pts,
                                                   const uint32_t* argb,
                                                   const float* pos, int count,
                                                   int tileMode, int inPremul,
                                                   const float* lm) {
  gradient_input in;
  if (!pts || !build_gradient_input(argb, pos, count, &in)) return nullptr;
  SkPoint points[2] = {{pts[0], pts[1]}, {pts[2], pts[3]}};
  SkMatrix storage;
  return wrap_shader(SkShaders::LinearGradient(
      points, make_gradient(in, tileMode, inPremul),
      build_local_matrix(lm, &storage)));
}

extern "C" goskia_shader* goskia_shader_new_radial(float cx, float cy, float radius,
                                                   const uint32_t* argb,
                                                   const float* pos, int count,
                                                   int tileMode, int inPremul,
                                                   const float* lm) {
  gradient_input in;
  if (!(radius > 0) || !build_gradient_input(argb, pos, count, &in)) return nullptr;
  SkMatrix storage;
  return wrap_shader(SkShaders::RadialGradient(
      SkPoint::Make(cx, cy), radius, make_gradient(in, tileMode, inPremul),
      build_local_matrix(lm, &storage)));
}

extern "C" goskia_shader* goskia_shader_new_two_point_conical(
    float cx0, float cy0, float r0, float cx1, float cy1, float r1,
    const uint32_t* argb, const float* pos, int count, int tileMode,
    int inPremul, const float* lm) {
  gradient_input in;
  if (!(r1 > 0) || r0 < 0 || !build_gradient_input(argb, pos, count, &in)) {
    return nullptr;
  }
  SkMatrix storage;
  return wrap_shader(SkShaders::TwoPointConicalGradient(
      SkPoint::Make(cx0, cy0), r0, SkPoint::Make(cx1, cy1), r1,
      make_gradient(in, tileMode, inPremul), build_local_matrix(lm, &storage)));
}

extern "C" goskia_shader* goskia_shader_new_sweep(float cx, float cy,
                                                  float startAngle, float endAngle,
                                                  const uint32_t* argb,
                                                  const float* pos, int count,
                                                  int tileMode, int inPremul,
                                                  const float* lm) {
  gradient_input in;
  if (!build_gradient_input(argb, pos, count, &in)) return nullptr;
  SkMatrix storage;
  return wrap_shader(SkShaders::SweepGradient(
      SkPoint::Make(cx, cy), startAngle, endAngle,
      make_gradient(in, tileMode, inPremul), build_local_matrix(lm, &storage)));
}

// goskia_shader_new_picture tiles a picture: the tile is (tl, tt)-(tr, tb) in
// the picture's own coordinates, repeated in both directions, mapped to the
// canvas through lm. Skia rasterises the tile at the scale the draw needs, so
// a small tile under a large matrix stays sharp, and the repetitions meet
// without the seams per-tile clipping leaves.
extern "C" goskia_shader* goskia_shader_new_picture(goskia_picture* p,
                                                    float tl, float tt, float tr, float tb,
                                                    const float* lm) {
  if (!p || !p->picture) return nullptr;
  SkMatrix storage;
  SkRect tile = SkRect::MakeLTRB(tl, tt, tr, tb);
  return wrap_shader(p->picture->makeShader(SkTileMode::kRepeat, SkTileMode::kRepeat,
                                            SkFilterMode::kLinear,
                                            build_local_matrix(lm, &storage), &tile));
}

// goskia_image_shader repeats (or clamps, mirrors, decals) an image per axis
// through lm, sampled linearly or, when nearest is set, by nearest neighbour.
extern "C" goskia_shader* goskia_image_shader(goskia_image* img, int tileX, int tileY,
                                              int nearest, const float* lm) {
  if (!img || !img->image) return nullptr;
  if (tileX < 0 || tileX > (int)SkTileMode::kLastTileMode) tileX = (int)SkTileMode::kClamp;
  if (tileY < 0 || tileY > (int)SkTileMode::kLastTileMode) tileY = (int)SkTileMode::kClamp;
  SkMatrix storage;
  SkSamplingOptions sampling = nearest ? SkSamplingOptions(SkFilterMode::kNearest)
                                       : SkSamplingOptions(SkFilterMode::kLinear);
  return wrap_shader(img->image->makeShader((SkTileMode)tileX, (SkTileMode)tileY, sampling,
                                            build_local_matrix(lm, &storage)));
}

extern "C" void goskia_shader_delete(goskia_shader* s) {
  delete s;
}

extern "C" void goskia_paint_set_shader(goskia_paint* p, goskia_shader* s) {
  if (!p) return;
  p->paint.setShader(s ? s->shader : nullptr);
}

// --- Blend modes and image filters -----------------------------------------

extern "C" void goskia_paint_set_blend_mode(goskia_paint* p, int mode) {
  if (!p) return;
  if (mode < 0 || mode > (int)SkBlendMode::kLastMode) return;
  p->paint.setBlendMode((SkBlendMode)mode);
}

extern "C" goskia_image_filter* goskia_image_filter_blur(float sigmaX, float sigmaY,
                                                         goskia_image_filter* input) {
  auto filter = SkImageFilters::Blur(sigmaX, sigmaY,
                                     input ? input->filter : nullptr);
  // A zero blur is its input, which Skia returns as is — null when the input
  // is the layer itself. Null is this API's refusal, so the layer is made an
  // explicit node instead.
  if (!filter && sigmaX >= 0 && sigmaY >= 0) filter = SkImageFilters::Offset(0, 0, nullptr);
  if (!filter) return nullptr;
  return new goskia_image_filter{std::move(filter)};
}

extern "C" goskia_image_filter* goskia_image_filter_color_matrix(const float* m,
                                                                 goskia_image_filter* input) {
  if (!m) return nullptr;
  auto colorFilter = SkColorFilters::Matrix(m);
  if (!colorFilter) return nullptr;
  auto filter = SkImageFilters::ColorFilter(std::move(colorFilter),
                                            input ? input->filter : nullptr);
  if (!filter) return nullptr;
  return new goskia_image_filter{std::move(filter)};
}

// goskia_image_filter_luma turns colour into coverage: the result is
// transparent black with alpha = alpha x luma(r, g, b), the Rec. 709 weights on
// the unlinearised channels -- an SVG luminance mask.
extern "C" goskia_image_filter* goskia_image_filter_luma(goskia_image_filter* input) {
  auto filter = SkImageFilters::ColorFilter(SkLumaColorFilter::Make(),
                                            input ? input->filter : nullptr);
  if (!filter) return nullptr;
  return new goskia_image_filter{std::move(filter)};
}

extern "C" goskia_image_filter* goskia_image_filter_drop_shadow(float dx, float dy,
                                                                float sigmaX, float sigmaY,
                                                                uint32_t argb,
                                                                goskia_image_filter* input) {
  auto filter = SkImageFilters::DropShadow(dx, dy, sigmaX, sigmaY, (SkColor)argb,
                                           input ? input->filter : nullptr);
  if (!filter) return nullptr;
  return new goskia_image_filter{std::move(filter)};
}

extern "C" goskia_image_filter* goskia_image_filter_drop_shadow_only(float dx, float dy,
                                                                     float sigmaX, float sigmaY,
                                                                     uint32_t argb,
                                                                     goskia_image_filter* input) {
  auto filter = SkImageFilters::DropShadowOnly(dx, dy, sigmaX, sigmaY, (SkColor)argb,
                                               input ? input->filter : nullptr);
  if (!filter) return nullptr;
  return new goskia_image_filter{std::move(filter)};
}

extern "C" void goskia_image_filter_delete(goskia_image_filter* f) {
  delete f;
}

extern "C" void goskia_paint_set_image_filter(goskia_paint* p, goskia_image_filter* f) {
  if (!p) return;
  p->paint.setImageFilter(f ? f->filter : nullptr);
}
