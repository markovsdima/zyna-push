# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/zyna-push ./cmd/zyna-push

FROM alpine:3.20

RUN apk add --no-cache ca-certificates \
	&& addgroup -S zyna \
	&& adduser -S -G zyna -H -h /nonexistent zyna \
	&& mkdir -p /config /keys \
	&& chown zyna:zyna /config /keys

COPY --from=build /out/zyna-push /usr/local/bin/zyna-push

USER zyna:zyna
WORKDIR /config

ENV HEALTHCHECK_URL=http://127.0.0.1:8090/health

EXPOSE 8090

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
	CMD wget -q -O - "$HEALTHCHECK_URL" >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/zyna-push"]
CMD ["-config", "/config/config.yaml"]
