# Build environment for the Linux Consen - Scribble binary.
# Debian 12 (glibc 2.36) is used on purpose: a binary linked here runs on
# Debian 12+, Ubuntu 22.04+, Fedora 37+ and other distros with a newer glibc.
# The Gio toolkit needs cgo, X11, EGL, Wayland and Vulkan headers - no GTK, no
# WebKit. (Vulkan is only needed at compile time: Gio dlopen()s it at runtime.)
# Pinned to a patch release: GOTOOLCHAIN=local in this image ignores go.mod's
# toolchain line, so the patch level that ships comes from this tag.
FROM golang:1.27.5-bookworm
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      pkg-config \
      libx11-dev \
      libx11-xcb-dev \
      libxcursor-dev \
      libxfixes-dev \
      libxkbcommon-dev \
      libxkbcommon-x11-dev \
      libvulkan-dev \
      libwayland-dev \
      libegl-dev \
 && rm -rf /var/lib/apt/lists/*
# Fail here, with a clear message, if a package above stopped providing one of
# the modules Gio's cgo directives ask pkg-config for.
RUN for m in x11 x11-xcb xcursor xfixes xkbcommon xkbcommon-x11 egl \
      wayland-client wayland-cursor wayland-egl; do \
      pkg-config --exists "$m" || { echo "missing pkg-config module: $m" >&2; exit 1; }; \
    done \
 && { test -f /usr/include/vulkan/vulkan.h || { echo "missing vulkan/vulkan.h" >&2; exit 1; }; }