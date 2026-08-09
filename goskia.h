#ifndef GOSKIA_H
#define GOSKIA_H
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef struct goskia_surface goskia_surface;
typedef struct goskia_canvas  goskia_canvas;
typedef struct goskia_paint   goskia_paint;

goskia_surface* goskia_surface_new_raster(int width, int height);
void goskia_surface_delete(goskia_surface* s);

// Canvas is non-owning: the underlying SkCanvas lives as long as the surface.
// Call exactly one of these per surface (the Go side caches the handle).
goskia_canvas* goskia_surface_get_canvas(goskia_surface* s);
void goskia_canvas_draw_rect(goskia_canvas* c, float l, float t, float r, float b,
                             goskia_paint* p);

// Paint is a value type heap-allocated for a stable handle; delete when done.
goskia_paint* goskia_paint_new(void);
void goskia_paint_delete(goskia_paint* p);
void goskia_paint_set_color(goskia_paint* p, uint32_t argb);
void goskia_paint_set_anti_alias(goskia_paint* p, int on);

// Reads the whole surface into dst. dst must hold width*height*4 bytes;
// dstRowBytes must be width*4. Returns 1 on success, 0 on failure.
int goskia_surface_read_pixels(goskia_surface* s, void* dst, int dstRowBytes);
#ifdef __cplusplus
}
#endif
#endif
