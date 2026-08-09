#ifndef GOSKIA_H
#define GOSKIA_H
#ifdef __cplusplus
extern "C" {
#endif
typedef struct goskia_surface goskia_surface;
goskia_surface* goskia_surface_new_raster(int width, int height);
void goskia_surface_delete(goskia_surface* s);
#ifdef __cplusplus
}
#endif
#endif
