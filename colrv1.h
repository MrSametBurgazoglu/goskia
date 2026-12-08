#ifndef GOSKIA_COLRV1_H
#define GOSKIA_COLRV1_H

#include <stddef.h>
#include <stdint.h>
#include "goskia.h"

#ifdef __cplusplus
extern "C" {
#endif

// goskia_colorface is a COLRv1 face on the system FreeType, drawn through
// Skia's COLRv1 painter (colrv1.cc).
typedef struct goskia_colorface goskia_colorface;
goskia_colorface* goskia_colorface_new(const void* data, size_t len);
// The same over bytes the caller keeps mapped and unchanged: nothing is copied.
goskia_colorface* goskia_colorface_new_borrowed(const void* data, size_t len);
void goskia_colorface_delete(goskia_colorface* cf);
int goskia_colorface_has_glyph(goskia_colorface* cf, uint16_t gid);
int goskia_colorface_glyph_bounds(goskia_colorface* cf, float size, uint16_t gid, float* ltrb);
int goskia_canvas_draw_color_glyphs(goskia_canvas* c, goskia_colorface* cf, float size,
                                    const uint16_t* glyphs, const float* xy, int count,
                                    uint32_t foreground);

#ifdef __cplusplus
}
#endif

#endif
