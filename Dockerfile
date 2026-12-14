# syntax=docker/dockerfile:1

# -✂- builder: fetch external binaries and assemble /rootfs for the final image ---------------------------------------
# - static ffmpeg/ffprobe from yt-dlp/FFmpeg-Builds (glibc)
# - deno (js runtime, standalone glibc binary)
# - yt-dlp standalone (PyInstaller, glibc; no system python required)
#
# notes:
# - there's no point in pinning the FFmpeg-Builds version, as new builds are released quite frequently
# - binaries are dynamically linked against glibc (need ld-linux + libgcc_s)
FROM docker.io/library/debian:13-slim AS base

RUN --mount=type=bind,source=requirements-docker.txt,target=/tmp/requirements-docker.txt,readonly \
    set -x \
    && export DEBIAN_FRONTEND=noninteractive \
    && BUILD_DEPS='curl xz-utils unzip' \
    && CURRENT_ARCH="$(dpkg --print-architecture)" \
    && YT_DLP_VERSION="$(awk -F'[=.]' '/^yt-dlp==/{printf "%d.%02d.%02d", $3, $4, $5; exit}' /tmp/requirements-docker.txt)" \
    && DENO_VERSION="$(sed -n 's/^deno==//p' /tmp/requirements-docker.txt)" \
    && apt-get -qq update \
    && apt-get install -q -y --no-install-recommends ca-certificates ${BUILD_DEPS} \
    && case "${CURRENT_ARCH}" in \
        amd64) \
          FFMPEG_FILE_NAME='ffmpeg-master-latest-linux64-gpl.tar.xz'; \
          DENO_FILE_NAME='deno-x86_64-unknown-linux-gnu.zip'; \
          YT_DLP_FILE_NAME='yt-dlp_linux' ;; \
        arm64) \
          FFMPEG_FILE_NAME='ffmpeg-master-latest-linuxarm64-gpl.tar.xz'; \
          DENO_FILE_NAME='deno-aarch64-unknown-linux-gnu.zip'; \
          YT_DLP_FILE_NAME='yt-dlp_linux_aarch64' ;; \
        *) \
          echo >&2 "error: unsupported architecture: ${CURRENT_ARCH}"; \
          exit 1 ;; \
    esac \
    && mkdir -pv /rootfs/usr/bin /rootfs/etc/ssl/certs /rootfs/tmp/.cache/yt-dlp /rootfs/tmp/.cache/deno \
    && curl -fsSL -o /tmp/ffmpeg.tar.xz \
      "https://github.com/yt-dlp/FFmpeg-Builds/releases/download/latest/${FFMPEG_FILE_NAME}" \
    && tar -vxJf /tmp/ffmpeg.tar.xz \
      -C /rootfs/usr/bin \
      --strip-components=2 \
      --no-same-owner \
      --wildcards '*/bin/ffmpeg' '*/bin/ffprobe' \
    && rm -v /tmp/ffmpeg.tar.xz \
    && curl -fsSL -o /tmp/deno.zip \
      "https://github.com/denoland/deno/releases/download/v${DENO_VERSION}/${DENO_FILE_NAME}" \
    && unzip -q /tmp/deno.zip -d /tmp \
    && mv /tmp/deno /rootfs/usr/bin \
    && rm -v /tmp/deno.zip \
    && curl -fsSL -o /rootfs/usr/bin/yt-dlp \
      "https://github.com/yt-dlp/yt-dlp/releases/download/${YT_DLP_VERSION}/${YT_DLP_FILE_NAME}" \
    && apt-get purge -qq -y --auto-remove ${BUILD_DEPS} \
    && rm -rfv /var/lib/apt/lists/* \
    && echo 'root:x:0:0:root:/root:/sbin/nologin' > /rootfs/etc/passwd \
    && echo 'appuser:x:10001:10001::/tmp:/sbin/nologin' >> /rootfs/etc/passwd \
    && echo 'root:x:0:' > /rootfs/etc/group \
    && echo 'appuser:x:10001:' >> /rootfs/etc/group \
    && cp /etc/ssl/certs/ca-certificates.crt /rootfs/etc/ssl/certs/ca-certificates.crt \
    && chown -Rv 0:0 /rootfs/tmp /rootfs/usr/bin \
    && chown -Rv 10001:10001 /rootfs/tmp/.cache \
    && chmod -Rv 0755 /rootfs/usr/bin \
    && chmod -Rv 777 /rootfs/tmp \
    && chmod -v 1777 /rootfs/tmp \
    && /rootfs/usr/bin/ffmpeg -hide_banner -version \
    && /rootfs/usr/bin/ffprobe -hide_banner -version \
    && /rootfs/usr/bin/deno --version \
    && /rootfs/usr/bin/yt-dlp --version

# add super-lightweight HTTP checking tool to use it in the healthcheck
# docs: https://github.com/tarampampam/microcheck
COPY --from=ghcr.io/tarampampam/microcheck:1 /bin/httpcheck /rootfs/usr/bin/httpcheck

# -✂- stage for compiling the app -------------------------------------------------------------------------------------
FROM docker.io/library/golang:1.27-alpine AS app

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

# -✂- final runtime image ---------------------------------------------------------------------------------------------
FROM scratch AS runtime

# collapse the glibc-based distroless base into a single layer (to reduce the final layer count; its env variables
# are lost too)
COPY --from=gcr.io/distroless/cc-debian13:latest / /

# copy the rootfs with all the required binaries and other files
COPY --from=base /rootfs /

# copy the compiled app binary
COPY --from=app /src/video-dl-bot /usr/bin/video-dl-bot

ARG APP_VERSION="0.0.0"

# https://github.com/opencontainers/image-spec/blob/main/annotations.md
LABEL \
    org.opencontainers.image.title="video-dl-bot" \
    org.opencontainers.image.description="Telegram bot for downloading videos" \
    org.opencontainers.image.url="https://github.com/tarampampam/video-dl-bot" \
    org.opencontainers.image.source="https://github.com/tarampampam/video-dl-bot" \
    org.opencontainers.image.vendor="tarampampam" \
    org.opencontainers.version="$APP_VERSION" \
    org.opencontainers.image.licenses="MIT"

USER 10001:10001

ENV \
  PATH="/usr/bin" \
  HOME="/tmp" \
  SSL_CERT_FILE="/etc/ssl/certs/ca-certificates.crt" \
  XDG_CACHE_HOME="/tmp/.cache" \
  DENO_DIR="/tmp/.cache/deno" \
  DENO_NO_UPDATE_CHECK=1 \
  DENO_NO_PROMPT=1 \
  NO_COLOR=1

# docs: https://docs.docker.com/reference/dockerfile/#healthcheck
HEALTHCHECK --interval=10s --start-interval=1s --start-period=1s CMD [\
  "/usr/bin/httpcheck", "--port-env", "HTTP_PORT", "http://127.0.0.1:8080/healthz"\
]

ENTRYPOINT ["/usr/bin/video-dl-bot"]
