#include "include/core/SkSurface.h"
#include "include/core/SkImageInfo.h"
#include "include/core/SkCanvas.h"
#include "include/core/SkPaint.h"
#include "include/core/SkColor.h"
#include "include/core/SkRect.h"
#include "include/core/SkRRect.h"
#include "include/core/SkPath.h"
#include "include/core/SkPathBuilder.h"

struct goskia_surface { SkSurface* surface; };
struct goskia_canvas  { SkCanvas*  canvas;  };  // non-owning; tied to surface lifetime
struct goskia_paint   { SkPaint    paint;   };  // value type; heap-alloc for a stable handle
struct goskia_path    { SkPathBuilder builder; };  // m150: builders produce immutable SkPaths

extern "C" goskia_surface* goskia_surface_new_raster(int width, int height) {
  auto info = SkImageInfo::MakeN32Premul(width, height);
  auto surf = SkSurfaces::Raster(info, 0, nullptr);
  if (!surf) return nullptr;
  return new goskia_surface{surf.release()};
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
  c->canvas->drawPath(path->builder.snapshot(), p->paint);
}

extern "C" goskia_paint* goskia_paint_new(void) {
  return new goskia_paint{};
}

extern "C" void goskia_paint_delete(goskia_paint* p) {
  delete p;
}

extern "C" void goskia_paint_set_color(goskia_paint* p, uint32_t argb) {
  if (!p) return;
  p->paint.setColor(SkColor(argb));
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

extern "C" void goskia_path_line_to(goskia_path* p, float x, float y) {
  if (!p) return;
  p->builder.lineTo(x, y);
}

extern "C" void goskia_path_quad_to(goskia_path* p, float x1, float y1,
                                    float x2, float y2) {
  if (!p) return;
  p->builder.quadTo(x1, y1, x2, y2);
}

extern "C" void goskia_path_close(goskia_path* p) {
  if (!p) return;
  p->builder.close();
}

extern "C" int goskia_surface_read_pixels(goskia_surface* s, void* dst, int dstRowBytes) {
  if (!s || !s->surface || !dst) return 0;
  auto info = SkImageInfo::MakeN32Premul(s->surface->width(), s->surface->height());
  bool ok = s->surface->readPixels(info, dst, (size_t)dstRowBytes, 0, 0);
  return ok ? 1 : 0;
}
