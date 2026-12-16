# Build environment for the Linux Consen - Scribble binary.
# Debian 12 (glibc 2.36) is used on purpose: a binary linked here runs on
# Debian 12+, Ubuntu 22.04+, Fedora 37+ and other distros with a newer glibc.
FROM golang:1.26-bookworm
RUN apt-get update \
 && apt-get install -y --no-install-recommends pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev \
 && rm -rf /var/lib/apt/lists/*
