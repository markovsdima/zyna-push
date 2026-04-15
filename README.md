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
3. `go build && ./zyna-push`

## Synapse config

```yaml
push:
  - app_id: "com.app.zyna.Zyna"
    url: "http://localhost:PORT/_matrix/push/v1/notify"
```
