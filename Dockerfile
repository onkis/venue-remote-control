# The venue server as a small Linux image, made for TrueNAS SCALE
# (spec 41). Build it with `make image`; see deploy/truenas.

# Build on the machine's own CPU and let Go cross-compile, so an ARM
# Mac builds the amd64 image without emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY assets ./assets
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /venue ./cmd/venue

FROM alpine:3
RUN apk add --no-cache tzdata
COPY --from=build /venue /usr/local/bin/venue
# 568 is TrueNAS's "apps" user, so a dataset with the Apps permissions
# preset is writable. venue keeps its state in ./var: here, /data/var.
RUN mkdir /data && chown 568:568 /data
USER 568:568
WORKDIR /data
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD wget -q --spider http://127.0.0.1:8080/ || exit 1
ENTRYPOINT ["venue"]
CMD ["serve"]
