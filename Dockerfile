# syntax=docker/dockerfile:1

# the base image with all the required dependencies for the application to run:
# - static ffmpeg/ffprobe (with some patches necessary for smooth integration with yt-dlp; glibc is required)
# - deno (JavaScript runtime, single binary executable with no external dependencies)
# - yt-dlp (installed python 3.11+ is required)
FROM docker.io/library/python:3.15-slim AS base

RUN --mount=type=bind,source=requirements-ytdlp.txt,target=/tmp/requirements-ytdlp.txt,readonly \
    set -x \
    && export DEBIAN_FRONTEND=noninteractive \
    && BUILD_DEPS='curl xz-utils unzip' \
    && CURRENT_ARCH="$(dpkg --print-architecture)" \
    && YT_DLP_VERSION="$(awk -F'[=.]' '/^yt-dlp==/{printf "%d.%02d.%02d", $3, $4, $5; exit}' /tmp/requirements-ytdlp.txt)" \
    && apt-get -qq update \
    && apt-get install -q -y --no-install-recommends ca-certificates ${BUILD_DEPS} \
    && case "${CURRENT_ARCH}" in \
        amd64) \
          FFMPEG_FILE_NAME='ffmpeg-master-latest-linux64-gpl.tar.xz'; \
          DENO_FILE_NAME='deno-x86_64-unknown-linux-gnu.zip' ;; \
        arm64) \
          FFMPEG_FILE_NAME='ffmpeg-master-latest-linuxarm64-gpl.tar.xz'; \
          DENO_FILE_NAME='deno-aarch64-unknown-linux-gnu.zip' ;; \
        *) echo >&2 "error: unsupported architecture: ${CURRENT_ARCH}"; exit 1 ;; \
    esac \
    && curl -fsSL "https://github.com/yt-dlp/FFmpeg-Builds/releases/download/latest/${FFMPEG_FILE_NAME}" | tar -vxJ \
      -C /bin \
      --strip-components=2 \
      --no-same-owner \
      --wildcards '*/bin/ffmpeg' '*/bin/ffprobe' \
    && curl -fsSL -o /tmp/deno.zip "https://github.com/denoland/deno/releases/latest/download/${DENO_FILE_NAME}" \
    && unzip -q /tmp/deno.zip -d /tmp \
    && install -m 0755 -t /bin /tmp/deno \
    && curl -fsSL -o /tmp/yt-dlp "https://github.com/yt-dlp/yt-dlp/releases/download/${YT_DLP_VERSION}/yt-dlp" \
    && install -m 0755 -t /bin /tmp/yt-dlp \
    && apt-get purge -qq -y --auto-remove ${BUILD_DEPS} \
    && rm -rfv /tmp/deno* /tmp/yt-dlp /var/lib/apt/lists/* \
    && groupadd --gid 10001 appuser \
    && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /usr/sbin/nologin appuser \
    && ffmpeg -hide_banner -version \
    && ffprobe -hide_banner -version \
    && deno --version \
    && yt-dlp --version \
    && su -s /bin/sh appuser -c 'yt-dlp --version'
