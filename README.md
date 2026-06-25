# zyna-push

Push gateway for Zyna Matrix client.

Receives push notifications from Synapse via Matrix Push Gateway API and delivers them to iOS devices through Apple Push Notification service and Android devices through Firebase Cloud Messaging.

## Setup

1. Place your APNS `.p8` key file on the server
2. Place your Firebase service account JSON file on the server if Android pushes are enabled
3. Copy `config.example.yaml` to `config.yaml` and fill in:
   - Path to `.p8` file
   - Key ID
   - Team ID
   - Bundle ID
   - Android app id, Firebase project id, and service account JSON path
4. `go build -o zyna-push ./cmd/zyna-push && ./zyna-push`

## Firebase credentials

The server needs a Firebase service account JSON file for FCM HTTP v1. Create it in Firebase Console: Project settings -> Service accounts -> Generate new private key. Store it outside git and mount it read-only on the server.

This is different from Android's `google-services.json`: `google-services.json` goes into the Android app, while the service account JSON is a server secret used by `zyna-push` to call FCM.

For Android, the Matrix pusher `pushkey` should be the Firebase Installation ID (FID) reported by the app. `zyna-push` sends FCM HTTP v1 messages to that `fid` target.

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
  -v "/path/to/firebase-service-account.json:/keys/firebase-service-account.json:ro" \
  zyna-push:local
```

The image runs as a non-root user and does not include `config.yaml`, `.p8` keys, or Firebase service account JSON. Mount them at runtime or provide them through Docker Compose secrets/configs.

## Synapse config

```yaml
push:
  - app_id: "com.app.zyna.Zyna"
    url: "http://localhost:PORT/_matrix/push/v1/notify"
  - app_id: "com.zyna.app"
    url: "http://localhost:PORT/_matrix/push/v1/notify"
```

When Synapse runs in the same Docker Compose project, use the service name:

```yaml
push:
  - app_id: "com.app.zyna.Zyna"
    url: "http://zyna-push:8090/_matrix/push/v1/notify"
  - app_id: "com.zyna.app"
    url: "http://zyna-push:8090/_matrix/push/v1/notify"
```
