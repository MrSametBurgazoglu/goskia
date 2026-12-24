// A Skia surface backed by the GPU, over EGL.
//
// # Why this is a separate translation unit
//
// Everything here links against libEGL and libGL and calls into Skia's Ganesh
// backend. It was once optional behind a `gl` build tag; it is part of every
// build now, and the cgo directives that pull those libraries in live beside
// it in surface_gl.go.
//
// # Surfaceless, and what to do when that is not available
//
// The context is created on EGL's surfaceless platform: there is no window and
// nothing is presented, because what this is for is rasterising into a
// framebuffer the engine already owns. A driver without
// EGL_MESA_platform_surfaceless leaves eglGetPlatformDisplay answering nothing,
// and the constructor then reports a typed failure rather than crashing — a
// headless machine is the ordinary case for this codebase's tests, not an
// exceptional one.

#include <cstddef>

#include "goskia.h"

#include <EGL/egl.h>
#include <EGL/eglext.h>
#include <GL/gl.h>

#include "include/core/SkColorSpace.h"
#include "include/core/SkSurface.h"
#include "include/core/SkSurfaceProps.h"
#include "include/core/SkImageInfo.h"
#include "include/gpu/ganesh/GrContextOptions.h"
#include "include/gpu/ganesh/GrDirectContext.h"
#include "include/gpu/ganesh/SkSurfaceGanesh.h"
#include "include/gpu/ganesh/gl/GrGLDirectContext.h"
#include "include/gpu/ganesh/gl/GrGLInterface.h"
#include "include/gpu/ganesh/gl/egl/GrGLMakeEGLInterface.h"
#include "include/core/SkPicture.h"
#include "include/core/SkYUVAInfo.h"
#include "include/core/SkYUVAPixmaps.h"
#include "include/gpu/ganesh/SkImageGanesh.h"

// The same one-field wrapper goskia.cc defines. Repeated rather than moved to
// the header, because the header is the C API and this is an implementation
// detail of two translation units that both hold SkSurface pointers.
struct goskia_surface { SkSurface* surface; };

SkSurfaceProps goskia_surface_props(uint32_t flags);

// The surface properties every GL surface is made with. See the options in
// goskia_gl_context_new: the flag is what lets fMinDistanceFieldFontSize keep
// distance-field text out of the mask range. Text contrast and gamma are
// goskia_surface_props', the same as a raster surface's.
static const SkSurfaceProps* goskia_gl_surface_props() {
  static const SkSurfaceProps props =
      goskia_surface_props(SkSurfaceProps::kUseDeviceIndependentFonts_Flag);
  return &props;
}

struct goskia_gl_context {
  EGLDisplay display;
  EGLContext context;
  GrDirectContext* direct;
};

// The last failure, as a string a caller can report. One per process, which is
// what a constructor that is called on the loop thread needs and all it needs:
// two threads racing to create a GPU context is not a thing this does.
static const char* g_gl_error = nullptr;

extern "C" const char* goskia_gl_last_error() { return g_gl_error; }

extern "C" goskia_gl_context* goskia_gl_context_new() {
  g_gl_error = nullptr;

  EGLDisplay display = eglGetPlatformDisplay(EGL_PLATFORM_SURFACELESS_MESA,
                                             EGL_DEFAULT_DISPLAY, nullptr);
  if (display == EGL_NO_DISPLAY) {
    // Falling back to the default display covers a driver with no surfaceless
    // platform but a usable default one — which is what a machine with a real
    // X or Wayland session has.
    display = eglGetDisplay(EGL_DEFAULT_DISPLAY);
  }
  if (display == EGL_NO_DISPLAY) {
    g_gl_error = "no EGL display";
    return nullptr;
  }
  if (!eglInitialize(display, nullptr, nullptr)) {
    g_gl_error = "eglInitialize failed";
    return nullptr;
  }
  if (!eglBindAPI(EGL_OPENGL_API)) {
    g_gl_error = "no desktop OpenGL on this driver";
    return nullptr;
  }

  // No surface is configured because none is used: a pbuffer would be a
  // window's worth of memory allocated to be ignored.
  const EGLint config_attributes[] = {
      EGL_SURFACE_TYPE, EGL_PBUFFER_BIT,
      EGL_RENDERABLE_TYPE, EGL_OPENGL_BIT,
      EGL_RED_SIZE, 8, EGL_GREEN_SIZE, 8, EGL_BLUE_SIZE, 8, EGL_ALPHA_SIZE, 8,
      EGL_NONE};
  EGLConfig config;
  EGLint config_count = 0;
  if (!eglChooseConfig(display, config_attributes, &config, 1, &config_count) ||
      config_count == 0) {
    g_gl_error = "no suitable EGL config";
    return nullptr;
  }

  const EGLint context_attributes[] = {EGL_CONTEXT_MAJOR_VERSION, 3,
                                       EGL_CONTEXT_MINOR_VERSION, 3, EGL_NONE};
  EGLContext context =
      eglCreateContext(display, config, EGL_NO_CONTEXT, context_attributes);
  if (context == EGL_NO_CONTEXT) {
    g_gl_error = "eglCreateContext failed";
    return nullptr;
  }
  if (!eglMakeCurrent(display, EGL_NO_SURFACE, EGL_NO_SURFACE, context)) {
    g_gl_error = "eglMakeCurrent failed";
    eglDestroyContext(display, context);
    return nullptr;
  }

  auto interface = GrGLInterfaces::MakeEGL();
  if (!interface) {
    g_gl_error = "GrGLInterfaces::MakeEGL failed";
    eglDestroyContext(display, context);
    return nullptr;
  }
  // Text on these surfaces is never drawn from a distance field. Ganesh's
  // default draws a run whose device size lies between 162px and
  // fGlyphsAsPathsFontSize (324) from a signed distance field, and that field's
  // edges are soft: Ahem's square glyph at 200px covered its outer columns by
  // 82%. The raster canvas draws a FreeType mask below 256px and a path above,
  // which is Chromium's text. Ganesh has no switch for SDF text alone: the
  // range is [162, max] on a surface without kUseDeviceIndependentFonts and
  // [fMinDistanceFieldFontSize, max] on one with it, and max is also the
  // ceiling for masks -- lowering it sends mid-size runs to 64px canonical
  // paths, which sit 1/20000 em off where the mask does. So: the flag on every
  // surface (goskia_gl_surface_props), and min = max = 256. A mask is taken
  // only below max, and SDF only at or above min, so neither ever reaches SDF;
  // masks stay masks to 256px and paths begin there, as on the raster canvas.
  //
  // Paths are kept off distance fields for the same reason. The small-path
  // renderer otherwise draws a path from a field it rendered once at a
  // canonical size and caches, so the same path drawn twice in one process
  // came out a count apart on its edges depending on which draw made the
  // field: a 500px glyph's "X" turned through four writing modes differed
  // from the same glyphs in its reference by +-1 on ten edge pixels
  // (css/css-inline/dominant-baseline/dominant-baseline-mixed-writing-modes-002).
  // Coverage masks key on the transform, are exact, and are what the raster
  // canvas draws.
  GrContextOptions options;
  options.fMinDistanceFieldFontSize = 256;
  options.fGlyphsAsPathsFontSize = 256;
  options.fDisableDistanceFieldPaths = true;
  auto direct = GrDirectContexts::MakeGL(interface, options);
  if (!direct) {
    g_gl_error = "GrDirectContexts::MakeGL failed";
    eglDestroyContext(display, context);
    return nullptr;
  }
  return new goskia_gl_context{display, context, direct.release()};
}

// goskia_gl_context_make_current binds the context to the calling thread.
//
// It exists because an EGL context belongs to a *thread* and a Go goroutine
// does not: the constructor binds it to whichever thread created it, and any
// other thread that draws through it draws nothing at all — every call
// succeeds and no pixel changes. A caller that paints from more than one
// goroutine over a process's life therefore has to say, per frame, "this
// thread now", and this is how.
//
// Rebinding to the thread that already holds it is what EGL calls a no-op, so
// the ordinary case — one loop thread, every frame — costs a driver call and
// nothing else.
extern "C" int goskia_gl_context_make_current(goskia_gl_context* c) {
  if (!c) {
    g_gl_error = "no GL context";
    return 0;
  }
  if (!eglMakeCurrent(c->display, EGL_NO_SURFACE, EGL_NO_SURFACE, c->context)) {
    g_gl_error = "eglMakeCurrent failed";
    return 0;
  }
  // Skia caches GL state it believes is current. After a rebind — which may
  // have happened on another thread in between — that belief is stale, and the
  // first draw through it can go to the wrong place. Telling Ganesh to forget
  // is cheap and is exactly what this call is for.
  if (c->direct) c->direct->resetContext();
  return 1;
}

// goskia_gl_context_release_current unbinds the context from the calling
// thread.
//
// It is the other half of make_current and not an optimisation: **EGL allows a
// context to be current on one thread at a time**, so a thread that keeps a
// binding it has finished with makes the next thread's eglMakeCurrent fail with
// EGL_BAD_ACCESS. The symptom is not an error a caller sees — the next frame
// simply draws through no context and comes out blank, which is how a corpus of
// a hundred and eighty cases rendered the first one and nothing after it.
extern "C" void goskia_gl_context_release_current(goskia_gl_context* c) {
  if (!c) return;
  // Skia's pending work goes to the driver before the context is let go, or it
  // is submitted through a context that is no longer current.
  if (c->direct) c->direct->flushAndSubmit();
  eglMakeCurrent(c->display, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
}

extern "C" void goskia_gl_context_delete(goskia_gl_context* c) {
  if (!c) return;
  if (c->direct) {
    // Skia's resources go before the GL context they live in; the other order
    // frees GPU objects through a context that is no longer current.
    c->direct->abandonContext();
    c->direct->unref();
  }
  if (c->context != EGL_NO_CONTEXT) eglDestroyContext(c->display, c->context);
  delete c;
}

extern "C" goskia_surface* goskia_surface_new_gl(goskia_gl_context* c, int width,
                                                 int height) {
  if (!c || !c->direct) {
    g_gl_error = "no GL context";
    return nullptr;
  }
  auto info = SkImageInfo::MakeN32Premul(width, height);
  // Budgeted: the surface belongs to Skia's own cache, which is what lets a
  // resized viewport reuse the memory rather than growing the process by one
  // framebuffer per resize. Top-left origin: GL's default stores rows
  // bottom-up, and an exported DMA-BUF is read by the compositor top-down,
  // so a bottom-left surface appeared upside down in the shell.
  auto surf = SkSurfaces::RenderTarget(c->direct, skgpu::Budgeted::kYes, info, 0,
                                       kTopLeft_GrSurfaceOrigin, goskia_gl_surface_props());
  if (!surf) {
    g_gl_error = "SkSurfaces::RenderTarget failed";
    return nullptr;
  }
  return new goskia_surface{surf.release()};
}

sk_sp<SkColorSpace> goskia_color_space_for(int cs);

extern "C" goskia_surface* goskia_surface_new_gl_tagged(goskia_gl_context* c, int width,
                                                        int height, int color_space) {
  if (!c || !c->direct) {
    g_gl_error = "no GL context";
    return nullptr;
  }
  auto info = SkImageInfo::MakeN32Premul(width, height, goskia_color_space_for(color_space));
  auto surf = SkSurfaces::RenderTarget(c->direct, skgpu::Budgeted::kYes, info, 0,
                                       kTopLeft_GrSurfaceOrigin, goskia_gl_surface_props());
  if (!surf) {
    g_gl_error = "SkSurfaces::RenderTarget failed";
    return nullptr;
  }
  return new goskia_surface{surf.release()};
}

// goskia_gl_renderer is GL_RENDERER for the context, which must be current:
// "AMD Radeon RX 9060 XT (radeonsi, gfx1200, ...)", or "llvmpipe (LLVM ...)"
// when Mesa fell back to rasterising on the CPU. NULL when unavailable.
extern "C" const char* goskia_gl_renderer(goskia_gl_context* c) {
  if (!c || !c->context) return nullptr;
  return reinterpret_cast<const char*>(glGetString(GL_RENDERER));
}

extern "C" void goskia_gl_flush(goskia_gl_context* c) {
  if (!c || !c->direct) return;
  // Reading pixels back is the only thing that observes the drawing, and a
  // readback on a GPU surface does not flush by itself.
  c->direct->flushAndSubmit();
}

// ---- DMA-BUF export -----------------------------------------------------------
//
// The surface's backing texture becomes an EGLImage, and Mesa exports that as
// a DMA-BUF descriptor (EGL_MESA_image_dma_buf_export). The queue is flushed
// first, so the descriptor names the pixels the last frame drew. A new
// descriptor per call; the image is released at once, since the descriptor
// alone keeps the buffer alive.

#include "include/gpu/ganesh/GrBackendSurface.h"
#include "include/gpu/ganesh/gl/GrGLBackendSurface.h"

static PFNEGLCREATEIMAGEKHRPROC g_create_image = nullptr;
static PFNEGLDESTROYIMAGEKHRPROC g_destroy_image = nullptr;
static PFNEGLEXPORTDMABUFIMAGEQUERYMESAPROC g_export_query = nullptr;
static PFNEGLEXPORTDMABUFIMAGEMESAPROC g_export = nullptr;

static bool goskia_dmabuf_procs(void) {
  if (g_export) return true;
  g_create_image = (PFNEGLCREATEIMAGEKHRPROC)eglGetProcAddress("eglCreateImageKHR");
  g_destroy_image = (PFNEGLDESTROYIMAGEKHRPROC)eglGetProcAddress("eglDestroyImageKHR");
  g_export_query = (PFNEGLEXPORTDMABUFIMAGEQUERYMESAPROC)eglGetProcAddress("eglExportDMABUFImageQueryMESA");
  g_export = (PFNEGLEXPORTDMABUFIMAGEMESAPROC)eglGetProcAddress("eglExportDMABUFImageMESA");
  return g_create_image && g_destroy_image && g_export_query && g_export;
}

extern "C" int goskia_surface_export_dmabuf(goskia_gl_context* c, goskia_surface* s, goskia_dmabuf* out) {
  g_gl_error = nullptr;
  if (!c || !c->direct || !s || !s->surface || !out) {
    g_gl_error = "no GL surface to export";
    return 0;
  }
  if (!goskia_dmabuf_procs()) {
    g_gl_error = "this EGL cannot export a DMA-BUF (EGL_MESA_image_dma_buf_export)";
    return 0;
  }
  GrBackendTexture texture = SkSurfaces::GetBackendTexture(
      s->surface, SkSurfaces::BackendHandleAccess::kFlushRead);
  GrGLTextureInfo info;
  if (!texture.isValid() || !GrBackendTextures::GetGLTextureInfo(texture, &info)) {
    g_gl_error = "the surface has no GL texture behind it";
    return 0;
  }
  c->direct->flushAndSubmit();
  EGLImageKHR image = g_create_image(c->display, c->context, EGL_GL_TEXTURE_2D_KHR,
                                     (EGLClientBuffer)(uintptr_t)info.fID, nullptr);
  if (image == EGL_NO_IMAGE_KHR) {
    g_gl_error = "eglCreateImage from the surface's texture failed";
    return 0;
  }
  int fourcc = 0, planes = 0;
  EGLuint64KHR modifier = 0;
  if (!g_export_query(c->display, image, &fourcc, &planes, &modifier) || planes != 1) {
    g_destroy_image(c->display, image);
    g_gl_error = "the driver would not describe the texture as a single-plane DMA-BUF";
    return 0;
  }
  int fd = -1;
  EGLint stride = 0, offset = 0;
  if (!g_export(c->display, image, &fd, &stride, &offset) || fd < 0) {
    g_destroy_image(c->display, image);
    g_gl_error = "eglExportDMABUFImageMESA failed";
    return 0;
  }
  g_destroy_image(c->display, image);
  out->fd = fd;
  out->stride = stride;
  out->offset = offset;
  out->fourcc = (unsigned int)fourcc;
  out->modifier = (unsigned long long)modifier;
  out->width = s->surface->width();
  out->height = s->surface->height();
  return 1;
}

// ---- GL texture as an image ----------------------------------------------------

#include "include/gpu/ganesh/SkImageGanesh.h"

struct goskia_image { sk_sp<SkImage> image; };

extern "C" goskia_image* goskia_image_from_gl_texture(goskia_gl_context* c, unsigned int texture, int width, int height) {
  g_gl_error = nullptr;
  if (!c || !c->direct || texture == 0 || width <= 0 || height <= 0) {
    g_gl_error = "no GL context or texture to borrow";
    return nullptr;
  }
  GrGLTextureInfo info;
  info.fTarget = 0x0DE1;  // GL_TEXTURE_2D
  info.fID = texture;
  info.fFormat = 0x8058;  // GL_RGBA8
  GrBackendTexture backend = GrBackendTextures::MakeGL(width, height, skgpu::Mipmapped::kNo, info);
  sk_sp<SkImage> image = SkImages::BorrowTextureFrom(c->direct, backend, kBottomLeft_GrSurfaceOrigin,
                                                     kRGBA_8888_SkColorType, kPremul_SkAlphaType, nullptr);
  if (!image) {
    g_gl_error = "SkImages::BorrowTextureFrom refused the texture";
    return nullptr;
  }
  auto* out = new goskia_image();
  out->image = std::move(image);
  return out;
}

// goskia_image_from_yuv_planes: Skia's own YUVA image, which samples the
// planes as textures and converts in the shader. The upload happens here —
// a direct context instantiates the plane proxies at once — so the caller's
// buffers are free when this returns; the test over it rewrites them to
// make sure.
extern "C" goskia_image* goskia_image_from_yuv_planes(goskia_gl_context* c, int width, int height,
                                                      int nv12, int color_space,
                                                      const void* y, int y_stride,
                                                      const void* u, int u_stride,
                                                      const void* v, int v_stride) {
  g_gl_error = nullptr;
  if (!c || !c->direct || width <= 0 || height <= 0 || !y || !u || (!nv12 && !v)) {
    g_gl_error = "no GL context or planes to upload";
    return nullptr;
  }
  if (color_space < 0 || color_space > kLastEnum_SkYUVColorSpace) {
    g_gl_error = "unknown YUV colour space";
    return nullptr;
  }
  const int chromaW = (width + 1) / 2, chromaH = (height + 1) / 2;
  SkYUVAInfo info({width, height},
                  nv12 ? SkYUVAInfo::PlaneConfig::kY_UV : SkYUVAInfo::PlaneConfig::kY_U_V,
                  SkYUVAInfo::Subsampling::k420, (SkYUVColorSpace)color_space);
  SkPixmap planes[SkYUVAInfo::kMaxPlanes];
  planes[0] = SkPixmap(SkImageInfo::Make(width, height, kGray_8_SkColorType, kUnpremul_SkAlphaType), y, (size_t)y_stride);
  if (nv12) {
    planes[1] = SkPixmap(SkImageInfo::Make(chromaW, chromaH, kR8G8_unorm_SkColorType, kUnpremul_SkAlphaType), u, (size_t)u_stride);
  } else {
    planes[1] = SkPixmap(SkImageInfo::Make(chromaW, chromaH, kGray_8_SkColorType, kUnpremul_SkAlphaType), u, (size_t)u_stride);
    planes[2] = SkPixmap(SkImageInfo::Make(chromaW, chromaH, kGray_8_SkColorType, kUnpremul_SkAlphaType), v, (size_t)v_stride);
  }
  SkYUVAPixmaps pixmaps = SkYUVAPixmaps::FromExternalPixmaps(info, planes);
  if (!pixmaps.isValid()) {
    g_gl_error = "the planes do not describe a YUV image Skia accepts";
    return nullptr;
  }
  sk_sp<SkImage> image = SkImages::TextureFromYUVAPixmaps(c->direct, pixmaps, skgpu::Mipmapped::kNo, false, nullptr);
  if (!image) {
    g_gl_error = "SkImages::TextureFromYUVAPixmaps refused the planes";
    return nullptr;
  }
  auto* out = new goskia_image();
  out->image = std::move(image);
  return out;
}

struct goskia_picture { sk_sp<SkPicture> picture; };

extern "C" goskia_image* goskia_image_from_picture(goskia_picture* p, int width, int height) {
  if (!p || !p->picture || width <= 0 || height <= 0) return nullptr;
  // Skia refuses a picture image with no colour space. sRGB is what an
  // untagged surface's pixels are taken for wherever they are drawn.
  auto image = SkImages::DeferredFromPicture(p->picture, SkISize::Make(width, height), nullptr, nullptr,
                                             SkImages::BitDepth::kU8, SkColorSpace::MakeSRGB(), *goskia_gl_surface_props());
  if (!image) return nullptr;
  return new goskia_image{std::move(image)};
}
