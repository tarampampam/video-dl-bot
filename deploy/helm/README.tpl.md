## Installing the chart

```shell
# Install a specific version
helm install video-dl-bot oci://ghcr.io/tarampampam/video-dl-bot/charts/video-dl-bot \
  --namespace video-dl-bot --create-namespace \
  --version {{ template "chart.version" . }}

# Install with custom values file
helm install video-dl-bot oci://ghcr.io/tarampampam/video-dl-bot/charts/video-dl-bot \
  --namespace video-dl-bot --create-namespace \
  --version {{ template "chart.version" . }} \
  --values my-values.yaml
```

## Upgrading

```shell
helm upgrade video-dl-bot oci://ghcr.io/tarampampam/video-dl-bot/charts/video-dl-bot \
  --namespace video-dl-bot
```

## Configuration

### Bot token

Required. The simplest way - a plain value (rendered as the env value directly):

```yaml
config:
  botToken: "123456789:AA..."
  # ... other config keys ...
```

Or reference your own Secret to keep the token out of the Deployment manifest:

```yaml
config:
  botToken:
    valueFrom:
      secretKeyRef: {name: my-secret, key: token}
  # ... other config keys ...
```

> The same `scalar` / `valueFrom` form works for `config.botToken` and `config.adminIds`.

### Cookies

Create a Secret with your cookies file yourself, then let the chart mount it and set `COOKIES_FILE` for you:

> Read more information about creating cookies file for `yt-dlp`
> [here](https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp).

```shell
kubectl create secret generic my-cookies --namespace video-dl-bot --from-file=cookies.txt=./cookies.txt
```

```yaml
config:
  cookies:
    existingSecret: {name: my-cookies, key: cookies.txt} # key defaults to cookies.txt
  # ... other config keys ...
```

Or manage the file yourself and just point the bot at its path. If the file is baked into the image, set only
`filePath`. If you mount it yourself (e.g. from your own Secret), you need all three pieces below - the volume,
the mount, and the path:

```yaml
deployment:
  volumes:
    # declare a volume from your Secret (without `items`, each Secret key is exposed as a file named after the key;
    # the `cookies.txt` key -> a `cookies.txt` file)
    - {name: cookies, secret: {secretName: my-cookies}}
  volumeMounts:
    # mount that volume into the container, read-only (its files appear under `mountPath`)
    - {name: cookies, mountPath: /etc/cookies, readOnly: true}
config:
  cookies:
    # tell the bot where the file ended up - mountPath (/etc/cookies) + Secret key (cookies.txt)
    filePath: /etc/cookies/cookies.txt
```

## 💊 Support

If you need a chart option that doesn't exist yet, or something isn't working as expected, please
[open an issue](https://github.com/tarampampam/video-dl-bot/issues/new/choose) - I'll be happy to help.

{{ template "chart.valuesSection" . }}
