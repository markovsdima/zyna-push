# zyna-push

APNs push gateway for Zyna Matrix client.

Receives push notifications from Synapse via Matrix Push Gateway API and delivers them to iOS devices through Apple Push Notification service.

## Setup

1. Place your `.p8` key file on the server
2. Copy `config.example.yaml` to `config.yaml` and fill in:
   - Path to `.p8` file
   - Key ID
   - Team ID
   - Bundle ID
3. `go build -o zyna-push ./cmd/zyna-push && ./zyna-push`

## Docker

Build the image:

```bash
docker build -t zyna-push:local .
```

Create a Docker config from the example and fill in your APNs values:

```bash
cp config.docker.example.yaml config.yaml
```

The Docker config should listen on `0.0.0.0:8090`, and `apns.key_path` should point to the mounted key path inside the container, for example `/keys/AuthKey_XXXXXXXXXX.p8`.

Run it as a standalone container:

```bash
docker run --rm --name zyna-push \
  -p 8090:8090 \
  -v "$PWD/config.yaml:/config/config.yaml:ro" \
  -v "/path/to/AuthKey_XXXXXXXXXX.p8:/keys/AuthKey_XXXXXXXXXX.p8:ro" \
  zyna-push:local
```

The image runs as a non-root user and does not include `config.yaml` or `.p8` keys. Mount both at runtime or provide them through Docker Compose secrets/configs.

## Synapse config

```yaml
push:
  - app_id: "com.app.zyna.Zyna"
    url: "http://localhost:PORT/_matrix/push/v1/notify"
```

When Synapse runs in the same Docker Compose project, use the service name:

```yaml
push:
  - app_id: "com.app.zyna.Zyna"
    url: "http://zyna-push:8090/_matrix/push/v1/notify"
```
