#ifndef GOSKIA_H
#define GOSKIA_H
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct goskia_surface goskia_surface;

// GPU, behind the `gl` build tag. The declarations are unconditional — a
// header cannot be half-included — and the definitions live in goskia_gl.cc,
// which carries the constraint. A CPU build references none of these.
typedef struct goskia_gl_context goskia_gl_context;
goskia_gl_context* goskia_gl_context_new(void);
int goskia_gl_context_make_current(goskia_gl_context* c);
void goskia_gl_context_release_current(goskia_gl_context* c);
void goskia_gl_context_delete(goskia_gl_context* c);
goskia_surface* goskia_surface_new_gl(goskia_gl_context* c, int width, int height);
const char* goskia_gl_renderer(goskia_gl_context* c);
// goskia_surface_new_gl_tagged is goskia_surface_new_gl with a GOSKIA_CS_* colour space.
goskia_surface* goskia_surface_new_gl_tagged(goskia_gl_context* c, int width, int height, int color_space);
void goskia_gl_flush(goskia_gl_context* c);
const char* goskia_gl_last_error(void);

// A DMA-BUF handle to a GL surface's texture: what a compositor imports
// without a copy. The descriptor is the caller's to close; the buffer lives as
// long as any descriptor to it does. Single-plane, the format as the driver
// reports it (a DRM fourcc) with its modifier.
typedef struct goskia_dmabuf {
  int fd;
  int stride;
  int offset;
  unsigned int fourcc;
  unsigned long long modifier;
  int width;
  int height;
} goskia_dmabuf;
int goskia_surface_export_dmabuf(goskia_gl_context* c, goskia_surface* s, goskia_dmabuf* out);
typedef struct goskia_canvas  goskia_canvas;
typedef struct goskia_paint   goskia_paint;
typedef struct goskia_path    goskia_path;

goskia_surface* goskia_surface_new_raster(int width, int height);
// Colour spaces a surface can be tagged with. Untagged (0) is what every
// surface was before: bytes are bytes and nothing converts. A tagged surface
// converts what is drawn into it from the colour space the draw declares —
// every paint colour and every image this binding makes declares sRGB — and
// a tagged readback converts back out.
enum goskia_color_space { GOSKIA_CS_UNTAGGED = 0, GOSKIA_CS_SRGB = 1, GOSKIA_CS_DISPLAY_P3 = 2 };
goskia_surface* goskia_surface_new_raster_tagged(int width, int height, int color_space);
int goskia_surface_color_space(goskia_surface* s);
// Read back RGBA premultiplied bytes converted INTO color_space (0 = the
// surface's own bytes, unconverted).
int goskia_surface_read_pixels_rgba_premul_in(goskia_surface* s, void* dst, int dstRowBytes, int color_space);
// Convert npixels straight-alpha RGBA_8888 pixels from the ICC profile's
// colour space into sRGB (src -> dst, same length). Returns 1 converted, 0 the
// profile is sRGB already (dst untouched), -1 unparseable.
int goskia_icc_to_srgb(const void* icc, int iccLen, const void* src, void* dst, int npixels);
// goskia_icc_to_srgb with Display P3 (sRGB tone curve, P3 primaries) as the
// destination, so colours outside sRGB are kept. A profile's data is always
// transformed, a P3 one included. Returns 1 converted, -1 unparseable or not
// transformable. A CMYK profile reads each pixel as inverted (Adobe) CMYK.
int goskia_icc_to_display_p3(const void* icc, int iccLen, const void* src, void* dst, int npixels);
void goskia_surface_delete(goskia_surface* s);

// Canvas is non-owning: the underlying SkCanvas lives as long as the surface.
// Call exactly one of these per surface (the Go side caches the handle).
goskia_canvas* goskia_surface_get_canvas(goskia_surface* s);
void goskia_canvas_draw_rect(goskia_canvas* c, float l, float t, float r, float b,
                             goskia_paint* p);
void goskia_canvas_draw_rrect(goskia_canvas* c, float l, float t, float r, float b,
                              float rx, float ry, goskia_paint* p);
void goskia_canvas_draw_path(goskia_canvas* c, goskia_path* path, goskia_paint* p);

// Paint is a value type heap-allocated for a stable handle; delete when done.
goskia_paint* goskia_paint_new(void);
void goskia_paint_delete(goskia_paint* p);
void goskia_paint_set_color(goskia_paint* p, uint32_t argb);
// A colour as four floats declared in color_space (a goskia_color_space
// value; untagged means sRGB, the same declaration set_color makes). A
// tagged destination converts it; that is how a Display-P3 red stays
// P3 red on a P3 surface instead of being clamped to sRGB's.
void goskia_paint_set_color4f_in(goskia_paint* p, float r, float g, float b, float a, int color_space);
void goskia_paint_set_anti_alias(goskia_paint* p, int on);
// style: 0 = fill (SkPaint::kFill_Style), 1 = stroke (SkPaint::kStroke_Style).
void goskia_paint_set_style(goskia_paint* p, int style);
void goskia_paint_set_stroke_width(goskia_paint* p, float width);

// Path wraps an SkPathBuilder: m150 removed the SkPath mutator verbs
// (moveTo/lineTo/quadTo/close) from SkPath itself; they now live on
// SkPathBuilder, which produces an immutable SkPath via snapshot()/detach().
// goskia_path holds the builder; goskia_canvas_draw_path snapshots the current
// state into an SkPath value and draws it.
goskia_path* goskia_path_new(void);
void goskia_path_delete(goskia_path* p);
void goskia_path_move_to(goskia_path* p, float x, float y);
void goskia_path_line_to(goskia_path* p, float x, float y);
// goskia_path_add_polygon appends one contour through `count` x,y points,
// closed when close != 0: MoveTo the first, LineTo the rest, in one call.
void goskia_path_add_polygon(goskia_path* p, const float* xy, int count, int close);
void goskia_path_quad_to(goskia_path* p, float x1, float y1, float x2, float y2);
// Cubic segments. CSS needs them for clip-path's path() and for any curve an
// SVG `d` attribute carries, neither of which a quadratic can express exactly.
void goskia_path_cubic_to(goskia_path* p, float x1, float y1,
                          float x2, float y2, float x3, float y3);
void goskia_path_close(goskia_path* p);
void goskia_path_set_even_odd(goskia_path* p, int evenOdd);
goskia_path* goskia_path_stroked(goskia_path* src, float width, int cap, int join, float miter,
                                 const float* dash, int dashCount, float phase, const float* ctm);
void goskia_path_transform(goskia_path* p, const float* m);

// Reads the whole surface into dst. dst must hold width*height*4 bytes;
// dstRowBytes must be width*4. Returns 1 on success, 0 on failure.
//
// The surface is N32 premultiplied, which on a little-endian machine reads back
// as BGRA. A caller wanting straight RGBA should use the _rgba variant rather
// than converting afterwards.
int goskia_surface_read_pixels(goskia_surface* s, void* dst, int dstRowBytes);
int goskia_surface_read_pixels_rect(goskia_surface* s, void* dst, int dstRowBytes,
                                    int srcX, int srcY, int width, int height);

// As above, but converts to straight (non-premultiplied) RGBA on the way out,
// inside Skia. Same buffer requirements.
int goskia_surface_read_pixels_rgba(goskia_surface* s, void* dst, int dstRowBytes);
int goskia_surface_read_pixels_rgba_premul(goskia_surface* s, void* dst, int dstRowBytes);
int goskia_surface_write_rgba_premul(goskia_surface* s, const void* src, int srcRowBytes);
void goskia_paint_set_blend_mode_clear(goskia_paint* p);

// --- Canvas state ---------------------------------------------------------
// save/restore mirror SkCanvas exactly: save returns the depth *before* the
// save, restore_to_count rewinds to a depth save returned.
int  goskia_canvas_save(goskia_canvas* c);
void goskia_canvas_restore(goskia_canvas* c);
void goskia_canvas_restore_to_count(goskia_canvas* c, int count);
// Begins an offscreen layer over bounds, composited at alpha (0..255) by the
// matching restore.
int  goskia_canvas_save_layer_alpha(goskia_canvas* c, float l, float t,
                                    float r, float b, uint8_t alpha);
// As above, but the layer is composited through a paint: its image filter, its
// blend mode and its alpha all apply to the layer as a whole rather than to
// each thing drawn into it. That distinction is the whole of why `filter` and
// `mix-blend-mode` need a layer at all — a blur applied per-drawing-call blurs
// each box separately and never blurs one box's contents together.
//
// A null paint is the same as save_layer_alpha at full opacity.
int  goskia_canvas_save_layer_paint(goskia_canvas* c, float l, float t,
                                    float r, float b, goskia_paint* p);
void goskia_canvas_translate(goskia_canvas* c, float dx, float dy);

// Concatenate an affine matrix onto the canvas. m is six floats in SkMatrix's
// affine row order — scaleX, skewX, transX, skewY, scaleY, transY — which is
// the same convention the shader local matrices below document, so a caller
// building one for either has a single layout to learn.
//
// This is what a CSS transform beyond translation needs: rotate, scale, skew
// and matrix() all reduce to one of these, and doing them by moving the box
// (which is how translation is handled) cannot express any of them.
void goskia_canvas_concat(goskia_canvas* c, const float* m);
void goskia_canvas_concat9(goskia_canvas* c, const float* m);
// Clips intersect the current clip (SkClipOp::kIntersect), anti-aliased.
void goskia_canvas_clip_rect(goskia_canvas* c, float l, float t, float r, float b);
// radii: 8 floats, SkRRect corner order — UL.x, UL.y, UR.x, UR.y, LR.x, LR.y,
// LL.x, LL.y. The same layout everywhere a radii pointer appears below.
void goskia_canvas_clip_rrect(goskia_canvas* c, float l, float t, float r,
                              float b, const float* radii);
// Clip to an arbitrary path — `clip-path: polygon(...)`, `circle(...)`,
// `path(...)`. The path is snapshotted, so the builder may be reused after.
void goskia_canvas_clip_path(goskia_canvas* c, goskia_path* path);
void goskia_canvas_clear(goskia_canvas* c, uint32_t argb);

// --- Rounded rectangles with per-corner radii ------------------------------
void goskia_canvas_draw_rrect_corners(goskia_canvas* c, float l, float t,
                                      float r, float b, const float* radii,
                                      goskia_paint* p);
// Fills the region between two rounded rects — a border ring in one call.
void goskia_canvas_draw_drrect(goskia_canvas* c,
                               float ol, float ot, float orr, float ob,
                               const float* outerRadii,
                               float il, float it, float ir, float ib,
                               const float* innerRadii,
                               goskia_paint* p);

// --- Images -----------------------------------------------------------------
// Every constructor copies the pixels, so the Go slice may be reused or
// collected immediately after the call. Delete when done.
typedef struct goskia_image goskia_image;
// pix: RGBA8888, NOT premultiplied (Skia converts on draw).
goskia_image* goskia_image_new_rgba_unpremul(const void* pix, int width,
                                             int height, int rowBytes);
// pix: RGBA8888, ALREADY premultiplied — the form a caller that composited
// into the buffer itself is holding. Uploading such pixels through the
// unpremul constructor above makes Skia multiply by alpha a second time, which
// darkens every translucent pixel; that is what this exists to avoid.
goskia_image* goskia_image_new_rgba_premul(const void* pix, int width,
                                           int height, int rowBytes);
// alpha: 8-bit coverage. An A8 image draws in the paint's colour, which is
// the glyph-mask and shadow-mask path.
goskia_image* goskia_image_new_a8(const void* alpha, int width, int height,
                                  int rowBytes);
void goskia_image_delete(goskia_image* img);
// An image that samples a GL texture the caller owns (RGBA8, 2D, bottom-left
// origin as GL renders it): what lets a WebGL drawing buffer be composited
// without a readback. The texture must outlive the image; the image is the
// caller's to delete like any other.
goskia_image* goskia_image_from_gl_texture(goskia_gl_context* c, unsigned int texture, int width, int height);
// An image on the GPU built from a decoded video frame's planes as the decoder
// laid them out — Y and interleaved UV (nv12 != 0) or Y, U and V (nv12 == 0),
// chroma at half resolution in both directions — converted to RGB in the
// sampler rather than on the CPU. The planes are copied: they are the
// caller's again when this returns. color_space is a SkYUVColorSpace value
// (goskia.YUV601Full and the others mirror it). The context must be current.
goskia_image* goskia_image_from_yuv_planes(goskia_gl_context* c, int width, int height,
                                           int nv12, int color_space,
                                           const void* y, int y_stride,
                                           const void* u, int u_stride,
                                           const void* v, int v_stride);

// goskia_image_scale_pixels resizes RGBA8888 pixels with Skia's own sampler —
// bilinear with nearest-mip, the kernel Chromium paints CSS images with at
// its default (medium) filter quality. src and dst are premultiplied when
// `premul` is nonzero, straight otherwise; both are tightly described by
// their row strides. Returns 1 on success, 0 when either pixmap is
// malformed. The work is synchronous and neither buffer is retained.
int goskia_image_scale_pixels(const void* src, int sw, int sh, int srcRowBytes,
                              void* dst, int dw, int dh, int dstRowBytes,
                              int premul);

// goskia_image_draw_rect_rgba maps srcRect of an RGBA8888 image onto dstRect
// of an RGBA8888 destination, sampling bilinearly, clipped to the
// destination — the raster op Chromium paints an <img> with, fractional
// rects and all. Both buffers are premultiplied when `premul` is nonzero.
// The destination is composited over, not cleared. Returns 1 on success.
// goskia_typeface wraps an SkTypeface built from raw font bytes; wght > 0
// pins that axis on a variable font. Fonts drawn with it use Skia's own
// glyph rasterisation — the coverage Chromium composites.
typedef struct goskia_typeface goskia_typeface;
goskia_typeface* goskia_typeface_new_from_data(const void* data, size_t len, float wght);
// The same over bytes the caller keeps mapped and unchanged for the life of
// the process: nothing is copied.
goskia_typeface* goskia_typeface_new_from_borrowed_data(const void* data, size_t len, float wght);
void goskia_typeface_delete(goskia_typeface* t);

// goskia_surface_snapshot is the surface's current pixels as an image, without
// a copy until the surface is next drawn into (Skia's copy-on-write). On a GPU
// surface the image is a texture in the same context. NULL on failure.
goskia_image* goskia_surface_snapshot(goskia_surface* s);

// goskia_canvas_draw_glyphs draws `count` positioned glyphs of a typeface on
// a canvas with the given paint (colour, shader, blend, alpha), under the
// canvas's current matrix and clip. Same font flags as goskia_draw_glyphs_rgba:
// antialiased, unhinted, subpixel-positioned. xy holds baseline origins.
void goskia_canvas_draw_glyphs(goskia_canvas* c, goskia_typeface* tf, float size,
                               int embolden, const uint16_t* glyphs,
                               const float* xy, int count, goskia_paint* p);

// goskia_typeface_glyph_bounds writes the union of positioned glyphs' outline
// bounds (left, top, right, bottom) to out; 0 when none has ink.
int goskia_typeface_glyph_bounds(goskia_typeface* tf, float size, int embolden,
                                 const uint16_t* glyphs, const float* xy, int count, float* out);

// goskia_set_text_hinting sets the SkFontHinting (0 none, 1 slight, 2 normal,
// 3 full) every later glyph run is drawn with, process-wide. The default is
// none; an out-of-range value is ignored.
void goskia_set_text_hinting(int hinting);

// goskia_set_text_aliased makes every glyph run drawn after it bilevel when
// non-zero: Blink's NoFontAntialiasing runtime feature.
void goskia_set_text_aliased(int aliased);

// goskia_draw_glyphs_rgba draws `count` glyphs of a typeface at the given
// positions (x,y pairs, baseline origin, in pixels) into a premultiplied
// RGBA8888 buffer, antialiased, unhinted, subpixel-positioned — the way
// Chromium headless draws text with --font-render-hinting=none and
// --disable-lcd-text. `argb` is the text color. Returns 1 on success.
int goskia_draw_glyphs_rgba(void* dst, int dw, int dh, int dstRowBytes,
                            goskia_typeface* tf, float size, uint32_t argb,
                            int embolden, const uint16_t* glyphs,
                            const float* xy, int count);

int goskia_image_draw_rect_rgba(const void* src, int sw, int sh, int srcRowBytes,
                                void* dst, int dw, int dh, int dstRowBytes,
                                float sx0, float sy0, float sx1, float sy1,
                                float dx0, float dy0, float dx1, float dy1,
                                int premul);
// p may be NULL for a plain source-over blit. Sampling is nearest: the engine
// scales on the CPU with the filter it wants, and a resampling blit would
// soften what it already sharpened.
void goskia_canvas_draw_image(goskia_canvas* c, goskia_image* img,
                              float x, float y, goskia_paint* p);
void goskia_canvas_draw_image_rect_nearest(goskia_canvas* c, goskia_image* img,
                                           float sl, float st, float sr, float sb,
                                           float dl, float dt, float dr, float db,
                                           goskia_paint* p);
void goskia_canvas_draw_image_rect(goskia_canvas* c, goskia_image* img,
                                   float sl, float st, float sr, float sb,
                                   float dl, float dt, float dr, float db,
                                   goskia_paint* p);

// --- Blur -------------------------------------------------------------------
// Attaches a blur mask filter to the paint, so any geometry it draws comes out
// blurred rather than the caller building and blitting a coverage mask itself.
// sigma is a standard deviation — CSS's blur radius is twice one. style is
// SkBlurStyle: 0 normal, 1 solid, 2 outer, 3 inner. sigma <= 0 clears the
// filter, which is how a paint reused across primitives gets back to unblurred.
void goskia_paint_set_blur(goskia_paint* p, float sigma, int style);

// --- Blend modes ------------------------------------------------------------
// The integer is SkBlendMode's own enum value; goskia.go names the ones CSS
// exposes so no caller has to hard-code a number.
void goskia_paint_set_blend_mode(goskia_paint* p, int mode);

// --- Image filters ----------------------------------------------------------
// A filter is a chain: each constructor takes the filter it reads from, or null
// to read the layer itself. That is the order `filter: blur(4px) grayscale(1)`
// composes in — the leftmost function is applied first, so it is the innermost
// input.
//
// A colour matrix covers eight of the ten CSS filter functions: brightness,
// contrast, grayscale, saturate, sepia, invert, opacity and hue-rotate are all
// defined by Filter Effects §8 as specific 4x5 matrices. Only blur and
// drop-shadow need their own primitive.
typedef struct goskia_image_filter goskia_image_filter;
goskia_image_filter* goskia_image_filter_blur(float sigmaX, float sigmaY,
                                              goskia_image_filter* input);
// m is 20 floats, row-major: four rows of [r g b a offset], the offset in the
// 0..1 range rather than 0..255.
goskia_image_filter* goskia_image_filter_color_matrix(const float* m,
                                                      goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_drop_shadow(float dx, float dy,
                                                     float sigmaX, float sigmaY,
                                                     uint32_t argb,
                                                     goskia_image_filter* input);
// The shadow alone, without the source drawn over it. `text-shadow` takes a
// *list*, all of them behind the glyphs, so each one is drawn with this and the
// glyphs go on top once — drawing each with the full drop-shadow above would
// stack a copy of the text under every shadow.
goskia_image_filter* goskia_image_filter_drop_shadow_only(float dx, float dy,
                                                          float sigmaX, float sigmaY,
                                                          uint32_t argb,
                                                          goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_luma(goskia_image_filter* input);
// Filter graph nodes for SVG's filter primitives (filter_graph.cc). A nil
// input reads the layer itself, as with the CSS filters above.
goskia_image_filter* goskia_image_filter_offset(float dx, float dy, goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_crop(float l, float t, float r, float b,
                                              goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_crop_tiled(float l, float t, float r, float b, int tile,
                                                    goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_blend(int mode, goskia_image_filter* background,
                                               goskia_image_filter* foreground);
goskia_image_filter* goskia_image_filter_arithmetic(float k1, float k2, float k3, float k4,
                                                    goskia_image_filter* background,
                                                    goskia_image_filter* foreground);
goskia_image_filter* goskia_image_filter_merge(goskia_image_filter** inputs, int count);
goskia_image_filter* goskia_image_filter_flood(uint32_t argb);
goskia_image_filter* goskia_image_filter_noise(int turbulence, float baseX, float baseY,
                                               int octaves, float seed, const float* m6);
goskia_image_filter* goskia_image_filter_displacement(int xChannel, int yChannel, float scale,
                                                      goskia_image_filter* displacement,
                                                      goskia_image_filter* color);
goskia_image_filter* goskia_image_filter_morphology(int dilate, float rx, float ry,
                                                    goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_tile(const float* src, const float* dst,
                                              goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_image(goskia_image* image, const float* dst);
goskia_image_filter* goskia_image_filter_table(const uint8_t* a, const uint8_t* r,
                                               const uint8_t* g, const uint8_t* b,
                                               goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_gamma(int toLinear, goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_lighting(int specular, int kind, const float* p,
                                                  uint32_t color, float surfaceScale, float k,
                                                  float shininess, goskia_image_filter* input);
goskia_image_filter* goskia_image_filter_empty(void);
void goskia_image_filter_delete(goskia_image_filter* f);
void goskia_paint_set_image_filter(goskia_paint* p, goskia_image_filter* f);

// Display lists: SkPictureRecorder records every canvas call into an
// SkPicture, and a picture replays them into any canvas later, under that
// canvas's matrix and clip. The recorder's canvas is valid until finish;
// finish hands back the picture and frees the recorder. A picture keeps its
// own references to the images it draws.
typedef struct goskia_recorder goskia_recorder;
typedef struct goskia_picture goskia_picture;
goskia_recorder* goskia_recorder_new(float width, float height);
goskia_canvas*   goskia_recorder_canvas(goskia_recorder* r);
goskia_picture*  goskia_recorder_finish(goskia_recorder* r);
void             goskia_recorder_delete(goskia_recorder* r);
void             goskia_picture_delete(goskia_picture* p);
size_t           goskia_picture_bytes(goskia_picture* p);
goskia_image* goskia_image_from_picture(goskia_picture* p, int width, int height);
void             goskia_canvas_draw_picture(goskia_canvas* c, goskia_picture* p, float dx, float dy);
// SaveLayerRec with fBackdrop: the new layer starts as a copy of what is
// already under bounds, run through `backdrop` — the pixels a
// backdrop-filter reads — and the matching restore composites the layer back
// through p (null = plain source-over). The clip in force at the call bounds
// both the copy and the composite, so a rounded clip pushed first gives a
// rounded frosted panel.
int  goskia_canvas_save_layer_backdrop(goskia_canvas* c, float l, float t,
                                       float r, float b, goskia_paint* p,
                                       goskia_image_filter* backdrop);

// --- Shaders ----------------------------------------------------------------
// A shader computes a colour per pixel; set on a paint it replaces the paint's
// flat colour for every primitive drawn with it. These build the gradients.
//
// Colours are 0xAARRGGBB, NOT premultiplied. `pos` is one 0..1 stop position
// per colour, or NULL for evenly spaced; `count` must be at least 2. `tileMode`
// is SkTileMode — 0 clamp, 1 repeat, 2 mirror, 3 decal — and decides what
// happens outside the stop range, which is the difference between a gradient
// and a repeating one. `inPremul` interpolates in premultiplied space, which is
// what CSS asks for. `lm` is an optional local matrix as 6 floats in SkMatrix's
// affine row order (scaleX, skewX, transX, skewY, scaleY, transY) — the way an
// elliptical radial gradient is expressed, the radial factory being circular.
// Returns NULL on invalid input; delete when done.
typedef struct goskia_shader goskia_shader;
// An image as a shader, tiled per axis; see Image.Shader.
goskia_shader* goskia_image_shader(goskia_image* img, int tileX, int tileY,
                                   int nearest, const float* lm);
// Live drawables. A recording finished as a picture is fixed: every call it
// holds is replayed as it was made. Finished as a drawable it may hold
// callback drawables, and each replay calls back for those where they were
// recorded, under the matrix, the clip and the layers in force there -- the
// part of a recording that is drawn afresh each time, with everything round
// it replayed. goskiaDrawableDraw is the Go function a callback drawable
// calls (drawable.go); the canvas it is handed is valid for the call only.
typedef struct goskia_drawable goskia_drawable;
goskia_drawable* goskia_drawable_new_callback(uintptr_t id, float l, float t, float r, float b);
goskia_drawable* goskia_recorder_finish_drawable(goskia_recorder* r);
void             goskia_drawable_delete(goskia_drawable* d);
void             goskia_canvas_draw_drawable(goskia_canvas* c, goskia_drawable* d);
// Draws d now: into a recording, call by call, where drawDrawable would keep d.
void             goskia_canvas_play_drawable(goskia_canvas* c, goskia_drawable* d);

// A repeating shader over a picture's tile rectangle; see Picture.Shader.
goskia_shader* goskia_shader_new_picture(goskia_picture* p,
                                         float tl, float tt, float tr, float tb,
                                         const float* lm);
// pts: 4 floats, the two endpoints of the gradient line (x0, y0, x1, y1).
goskia_shader* goskia_shader_new_linear(const float* pts, const uint32_t* argb,
                                        const float* pos, int count,
                                        int tileMode, int inPremul,
                                        const float* lm);
goskia_shader* goskia_shader_new_radial(float cx, float cy, float radius,
                                        const uint32_t* argb, const float* pos,
                                        int count, int tileMode, int inPremul,
                                        const float* lm);
// The general radial form: the ramp runs between two circles rather than out
// from one, so it can start at a non-zero radius. That is what a CSS radial
// gradient whose first stop is not at zero needs, and what makes a repeating
// one expressible at all.
goskia_shader* goskia_shader_new_two_point_conical(
    float cx0, float cy0, float r0, float cx1, float cy1, float r1,
    const uint32_t* argb, const float* pos, int count, int tileMode,
    int inPremul, const float* lm);
// Sweeps from startAngle to endAngle in degrees, measured from the positive x
// axis. A CSS conic gradient measures from straight up, which is a rotation in
// the local matrix.
goskia_shader* goskia_shader_new_sweep(float cx, float cy, float startAngle,
                                       float endAngle, const uint32_t* argb,
                                       const float* pos, int count,
                                       int tileMode, int inPremul,
                                       const float* lm);
void goskia_shader_delete(goskia_shader* s);
// NULL clears the shader, restoring the paint's flat colour.
void goskia_paint_set_shader(goskia_paint* p, goskia_shader* s);
#ifdef __cplusplus
}
#endif
#endif
