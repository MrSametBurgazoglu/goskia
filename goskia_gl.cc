//go:build gl

// A Skia surface backed by the GPU, over EGL.
//
// # Why this is a separate translation unit
//
// Everything here links against libEGL and libGL and calls into Skia's Ganesh
// backend. A build that does not ask for the GPU must not need any of it — no
// EGL headers to compile, no GL libraries to link — so the file carries a
// build constraint and the cgo directives that pull those libraries in live
// beside it in surface_gl.go rather than in surface.go.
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

#include "include/core/SkColorSpace.h"
#include "include/core/SkSurface.h"
#include "include/core/SkImageInfo.h"
#include "include/gpu/ganesh/GrDirectContext.h"
#include "include/gpu/ganesh/SkSurfaceGanesh.h"
#include "include/gpu/ganesh/gl/GrGLDirectContext.h"
#include "include/gpu/ganesh/gl/GrGLInterface.h"
#include "include/gpu/ganesh/gl/egl/GrGLMakeEGLInterface.h"

// The same one-field wrapper goskia.cc defines. Repeated rather than moved to
// the header, because the header is the C API and this is an implementation
// detail of two translation units that both hold SkSurface pointers.
struct goskia_surface { SkSurface* surface; };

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
  auto direct = GrDirectContexts::MakeGL(interface);
  if (!direct) {
    g_gl_error = "GrDirectContexts::MakeGL failed";
    eglDestroyContext(display, context);
    return nullptr;
  }
  return new goskia_gl_context{display, context, direct.release()};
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
  // framebuffer per resize.
  auto surf = SkSurfaces::RenderTarget(c->direct, skgpu::Budgeted::kYes, info);
  if (!surf) {
    g_gl_error = "SkSurfaces::RenderTarget failed";
    return nullptr;
  }
  return new goskia_surface{surf.release()};
}

extern "C" void goskia_gl_flush(goskia_gl_context* c) {
  if (!c || !c->direct) return;
  // Reading pixels back is the only thing that observes the drawing, and a
  // readback on a GPU surface does not flush by itself.
  c->direct->flushAndSubmit();
}
