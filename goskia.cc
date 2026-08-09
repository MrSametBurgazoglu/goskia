#include "include/core/SkSurface.h"
#include "include/core/SkImageInfo.h"
struct goskia_surface { SkSurface* surface; };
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
