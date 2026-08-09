#ifndef GOSKIA_H
#define GOSKIA_H
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct goskia_surface goskia_surface;
typedef struct goskia_canvas  goskia_canvas;
typedef struct goskia_paint   goskia_paint;
typedef struct goskia_path    goskia_path;

goskia_surface* goskia_surface_new_raster(int width, int height);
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
void goskia_path_quad_to(goskia_path* p, float x1, float y1, float x2, float y2);
void goskia_path_close(goskia_path* p);

// Reads the whole surface into dst. dst must hold width*height*4 bytes;
// dstRowBytes must be width*4. Returns 1 on success, 0 on failure.
int goskia_surface_read_pixels(goskia_surface* s, void* dst, int dstRowBytes);
#ifdef __cplusplus
}
#endif
#endif
