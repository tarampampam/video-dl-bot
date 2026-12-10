# syntax=docker/dockerfile:1

# -✂- base image with all the dependencies required to run the application: -------------------------------------------
# - static ffmpeg/ffprobe (includes a few patches for seamless integration with yt-dlp; requires glibc)
# - deno (js runtime distributed as a single standalone binary)
# - yt-dlp (installed python 3.11+ is required)
#
# notes:
# - there's no point in pinning the FFmpeg-Builds version, as new builds are released quite frequently
# - `apt-get upgrade` is recommended security-wise to get the latest security patches (only) for the base image
FROM docker.io/library/python:3.15-slim AS base

RUN --mount=type=bind,source=requirements-ytdlp.txt,target=/tmp/requirements-ytdlp.txt,readonly \
    set -x \
    && export DEBIAN_FRONTEND=noninteractive \
    && BUILD_DEPS='curl xz-utils unzip' \
    && CURRENT_ARCH="$(dpkg --print-architecture)" \
    && YT_DLP_VERSION="$(awk -F'[=.]' '/^yt-dlp==/{printf "%d.%02d.%02d", $3, $4, $5; exit}' /tmp/requirements-ytdlp.txt)" \
    && DENO_VERSION="$(sed -n 's/^deno==//p' /tmp/requirements-ytdlp.txt)" \
    && apt-get -qq update \
    && apt-get -qq upgrade -y \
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
    && curl -fsSL -o /tmp/ffmpeg.tar.xz \
      "https://github.com/yt-dlp/FFmpeg-Builds/releases/download/latest/${FFMPEG_FILE_NAME}" \
    && tar -vxJf /tmp/ffmpeg.tar.xz \
      -C /bin \
      --strip-components=2 \
      --no-same-owner \
      --wildcards '*/bin/ffmpeg' '*/bin/ffprobe' \
    && curl -fsSL -o /tmp/deno.zip \
      "https://github.com/denoland/deno/releases/download/v${DENO_VERSION}/${DENO_FILE_NAME}" \
    && unzip -q /tmp/deno.zip -d /tmp \
    && install -v -m 0755 -t /bin /tmp/deno \
    && curl -fsSL -o /tmp/yt-dlp "https://github.com/yt-dlp/yt-dlp/releases/download/${YT_DLP_VERSION}/yt-dlp" \
    && install -v -m 0755 -t /bin /tmp/yt-dlp \
    && apt-get purge -qq -y --auto-remove ${BUILD_DEPS} \
    && rm -rfv /tmp/ffmpeg* /tmp/deno* /tmp/yt-dlp /var/lib/apt/lists/* \
    && groupadd --gid 10001 appuser \
    && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /usr/sbin/nologin appuser \
    && mkdir -pv /tmp/.cache/yt-dlp /tmp/.cache/deno \
    && chown -Rv 10001:10001 /tmp/.cache \
    && ffmpeg -hide_banner -version \
    && ffprobe -hide_banner -version \
    && deno --version \
    && yt-dlp --version

ENV \
  PYTHONUNBUFFERED=1 \
  PYTHONDONTWRITEBYTECODE=1 \
  DENO_NO_UPDATE_CHECK=1 \
  DENO_NO_PROMPT=1

# -✂- stage for compiling the app -------------------------------------------------------------------------------------
FROM docker.io/library/golang:1.27-alpine AS compiler

# copy the source code (.dockerignore excludes everything except white-listed files, keep it in mind).
# dependencies caching is not required, as rebuilding the image is not a frequent operation, and the build time
# is quite small
COPY . /src
WORKDIR /src

ARG APP_VERSION="0.0.0"

RUN set -x \
    && go generate ./... \
    && CGO_ENABLED=0 go build \
      -trimpath \
      -ldflags "-s -w -X gh.tarampamp.am/video-dl-bot/v2/internal/appmeta.version=${APP_VERSION}" \
      -o ./video-dl-bot \
      ./cmd/video-dl-bot/

# -✂- stage for the final runtime image -------------------------------------------------------------------------------
FROM base AS runtime

COPY --from=compiler /src/video-dl-bot /bin/video-dl-bot

USER 10001:10001

ENV \
  HOME="/tmp" \
  XDG_CACHE_HOME="/tmp/.cache" \
  DENO_DIR="/tmp/.cache/deno" \
  NO_COLOR=1

ENTRYPOINT ["/bin/video-dl-bot"]
