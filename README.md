<p align="center">
  <a href="https://github.com/tarampampam/video-dl-bot#readme">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://socialify.git.ci/tarampampam/video-dl-bot/image?description=1&font=Raleway&forks=1&issues=1&owner=1&pulls=1&pattern=Solid&stargazers=1&theme=Dark">
      <img align="center" src="https://socialify.git.ci/tarampampam/video-dl-bot/image?description=1&font=Raleway&forks=1&issues=1&owner=1&pulls=1&pattern=Solid&stargazers=1&theme=Light">
    </picture>
  </a>
</p>

A Telegram bot for downloading videos from various platforms directly within Telegram. Built with Go and
powered by `yt-dlp`, it supports [downloading from any platform that `yt-dlp` supports][yt-dlp-supported-sites].

[yt-dlp-supported-sites]:https://github.com/yt-dlp/yt-dlp/blob/master/supportedsites.md

## 🔥 Features

- **Smart delivery** - videos up to 50 MiB are sent inline in the chat, larger files are uploaded to several temporary
  free file hostings (in parallel, max 2 GiB video size)
- **MP4 output** - downloads are remuxed into MP4 with a preference for H.264/AAC (stream copy, no transcode),
  which plays on practically every device (but it's not guaranteed)
- **Link extraction** - just send or forward a message containing a video link - no command needed in private chats
- **Visual feedback** - message reactions plus a live "recording / uploading video" chat action show progress
- **Concurrent download limiting** - a configurable cap on parallel downloads
- **Admin controls** - restrict the bot to a list of admins, and let admins receive the full `yt-dlp` error
  log when a download fails
- **Distroless&rootless Docker image** - bundles all dependencies, with structured json logging

## Usage

The bot exposes two commands:

- `/start` - greeting and short help
- `/dl <url>` - download the video at the given URL

In **private chats** you don't need any command - just send or forward a message containing a link and the
bot picks it up. In **group chats** Telegram only delivers commands addressed to the bot, so there you must
use `/dl@botname <url>`.

## Configuration

Every option is a CLI flag backed by an environment variable. When both are set, the flag wins.

| CLI flag                     | ENV var                    | Default value         | Description                                                                              |
|------------------------------|----------------------------|-----------------------|------------------------------------------------------------------------------------------|
| `--bot-token`                | `TG_BOT_TOKEN`             | _empty_, **required** | Telegram bot token (`<id>:<secret>`).                                                    |
| `--yt-dlp-bin`               | `YTDLP_BIN_PATH`           | _auto-detected_       | Use a specific `yt-dlp` binary instead of searching `PATH`.                              |
| `--cookies-file`             | `COOKIES_FILE`             | _empty_               | Netscape-format cookies file, read once at startup.                                      |
| `--js-runtimes`              | `JS_RUNTIMES`              | _auto-detected_       | External JS runtimes for yt-dlp (`deno`, `node`, `bun`, `quickjs`); needed for YouTube.  |
| `--max-concurrent-downloads` | `MAX_CONCURRENT_DOWNLOADS` | `5`                   | Parallel download cap; `0` = unlimited.                                                  |
| `--ignore-config`            | `IGNORE_CONFIG`            | `false`               | Ignore the system `yt-dlp` config file (reproducible runs).                              |
| `--tg-admin-ids`             | `TG_ADMIN_IDS`             | _empty_               | Admin account IDs (e.g. `5551231234,5553213210`); admins receive full error diagnostics. |
| `--tg-respond-admins-only`   | `TG_RESPOND_ADMINS_ONLY`   | `false`               | Respond only to admins (requires `--tg-admin-ids`).                                      |
| `--http-addr`                | `HTTP_ADDR`                | `0.0.0.0`             | Health server listen address; empty string disables the server.                          |
| `--http-port`                | `HTTP_PORT`                | `8080`                | Health server port (`GET /healthz`).                                                     |

Run `video-dl-bot --help` for the exact, built-in list.

> [!IMPORTANT]
> A cookies file is practically a must-have. Experience shows the bot won't behave without one. See the
> [yt-dlp FAQ][grab-cookies] for a detailed walkthrough - don't skip it, sort this out before you start.

> [!TIP]
>
> To get a Telegram Bot Token you need to:
>
> - Open Telegram and search for [@BotFather](https://t.me/BotFather)
> - Send the `/newbot` command
> - Follow the prompts to choose a name and username for your bot
> - BotFather provides a token in the format `123456789:ABCdefGHIjklMNOpqrsTUVwxyz`
> - Pass it via the `TG_BOT_TOKEN` environment variable or the `--bot-token` flag

[grab-cookies]:https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp

## Docker image

| Registry                          | Image                                |
|-----------------------------------|--------------------------------------|
| [GitHub Container Registry][ghcr] | `ghcr.io/tarampampam/video-dl-bot`   |
| [Quay.io][quay]                   | `quay.io/tarampampam/video-dl-bot`   |

[ghcr]:https://github.com/users/tarampampam/packages/container/package/video-dl-bot
[quay]:https://quay.io/repository/tarampampam/video-dl-bot

The image is distroless+rootless and bundles all the required dependencies (`yt-dlp`, `ffmpeg`/`ffprobe`, `deno`).

> [!IMPORTANT]
> Using the `latest` tag is highly discouraged due to potential backward-incompatible changes during **major**
> upgrades. Please use tags in the `X.Y.Z` format.

Supported image architectures - `linux/amd64`, `linux/arm64`. All images are signed with [Cosign][cosign] using keyless
signing (GitHub OIDC).

[cosign]:https://github.com/sigstore/cosign

## Quick Start

### Using Docker

```bash
docker run --rm \
  -e TG_BOT_TOKEN='your-telegram-bot-token' \
  -e TG_ADMIN_IDS='5551231234' \
  -v $(pwd)/cookies.txt:/tmp/cookies.txt:ro \
    ghcr.io/tarampampam/video-dl-bot \
      --cookies-file=/tmp/cookies.txt
```

### Using prebuilt binaries

Static Linux binaries (`amd64`, `arm64`) are attached to every [release][releases]:

```bash
curl -SL https://github.com/tarampampam/video-dl-bot/releases/latest/download/video-dl-bot-linux-amd64.tar.gz | tar -xzv
./video-dl-bot --bot-token='your-telegram-bot-token'
```

[releases]:https://github.com/tarampampam/video-dl-bot/releases

### Using Kubernetes (Helm)

A Helm chart for Kubernetes is included with each release ([download][latest-helm-chart]), published on
[Artifact Hub][artifacthub], and also available via an OCI registry (Helm v3.8+ required):

```shell
helm install video-dl-bot oci://ghcr.io/tarampampam/video-dl-bot/charts/video-dl-bot \
  --namespace video-dl-bot --create-namespace \
  --version X.Y.Z \
  --set config.botToken='your-telegram-bot-token'
```

All supported chart values, examples, and usage instructions can be found at [Artifact Hub][artifacthub].

> Helm chart sources are located in the [deploy/helm](deploy/helm) directory of the repository.

[latest-helm-chart]:https://github.com/tarampampam/video-dl-bot/releases/latest/download/helm-chart.tgz
[artifacthub]: https://artifacthub.io/packages/helm/video-dl-bot/video-dl-bot/

## 🔧 Development

### Requirements

- [**Go 1.27+**](https://go.dev/doc/install) for building from source and running tests
- [yt-dlp](https://github.com/yt-dlp/yt-dlp/releases/latest) for downloading videos
- [ffmpeg/ffprobe](https://github.com/yt-dlp/FFmpeg-Builds/releases/latest) for video postprocessing (yt-dlp's dependency)
- [deno](https://github.com/denoland/deno/releases/latest) for running JavaScript code in yt-dlp (yt-dlp's dependency)
- Optional: [golangci-lint](https://golangci-lint.run/docs/welcome/install/local/) for linting
- Optional: [docker](https://docs.docker.com/engine/install/debian/#install-using-the-convenience-script) for testing
  the Docker image locally
- Optional: [helm](https://helm.sh/docs/intro/install/) + [kind](https://kind.sigs.k8s.io/docs/user/quick-start/) + docker
  for testing the Helm chart locally in Kubernetes
- Optional: [helm-docs](https://github.com/norwoodj/helm-docs/releases/latest) for generating Helm chart documentation

**Commands**:

```shell
go build ./cmd/video-dl-bot/ # build the app
go test -race ./...          # run all tests
golangci-lint run --fix      # lint the code and apply any available auto fixes
helm-docs -c ./deploy/helm/ -t README.tpl.md -o README.md # regenerate chart readme file
```

## 👾 Support

[![Issues][badge-issues]][issues]
[![Issues][badge-prs]][prs]

If you encounter any bugs in the project, please [create an issue][new-issue] in this repository.

[badge-issues]:https://img.shields.io/github/issues/tarampampam/video-dl-bot.svg?maxAge=45
[badge-prs]:https://img.shields.io/github/issues-pr/tarampampam/video-dl-bot.svg?maxAge=45
[issues]:https://github.com/tarampampam/video-dl-bot/issues
[prs]:https://github.com/tarampampam/video-dl-bot/pulls
[new-issue]:https://github.com/tarampampam/video-dl-bot/issues/new/choose

## 📖 License

This is open-sourced software licensed under the [MIT License][license].

[license]:https://github.com/tarampampam/video-dl-bot/blob/master/LICENSE
