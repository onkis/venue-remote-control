# 41: Container Image for TrueNAS SCALE

**Phase:** Crawl. **Files:** `Dockerfile`, `.dockerignore`, `Makefile`, `deploy/truenas/compose.yaml`. No Go change.

## Goal

Run `venue serve` on Mike's TrueNAS SCALE box as a Docker app, from the image `onkisdocker/venue-remote-control` on Docker Hub, built and pushed with one `make` command from the Mac.

## Behavior

- `make image` builds the image for `linux/amd64` and keeps it in the local Docker, tagged `latest` and the short git commit.
- `make push` builds the same and pushes both tags. It refuses while there are uncommitted changes, so the commit tag always names what is in the image. It needs `docker login` first.
- `make image-demo` runs the local image as a pretend console on port 8080.
- `make build` and `make test` are the plain Go build and tests. `make` alone lists the targets.
- `IMAGE`, `PLATFORM` and `TAG` can be set on the command line, e.g. `make image PLATFORM=linux/arm64`.

## The image

- Two stages. The build stage runs on the Mac's own CPU and Go cross-compiles, so nothing is emulated. The result is `alpine:3` plus the one static binary, about 20 MB.
- Runs as user and group **568**, TrueNAS's `apps` user.
- The working directory is `/data`, a volume. `venue` writes its state to `./var`, so names, sends, the action log and failure screenshots are in `/data/var`.
- Port 8080. A health check fetches the page every 30 s.
- The entry point is `venue` and the default command is `serve`; a compose `command` such as `["serve", "--read-only"]` replaces it.
- Settings come from the environment: `VENUE_VNC_ADDR`, `VENUE_VNC_PASSWORD`, and optionally `VENUE_VERSION`. `VENUE_VNC_BIND` is not for containers: binding to an interface needs extra privileges there.
- `.dockerignore` lets only `go.mod`, `go.sum`, `cmd`, `internal` and `assets` reach Docker. `.env` and `venue-manual.pdf` never do.

## On TrueNAS

`deploy/truenas/compose.yaml` is pasted into Apps > Discover Apps > Install via YAML. Three lines are changed there: the console's address, its ECx password, and the dataset mounted at `/data`. The dataset needs the Apps permissions preset.

TrueNAS fetches a new `latest` only when the app is updated or redeployed.

## Decisions

Mike's (2026-12-16):

- The image is `onkisdocker/venue-remote-control` on Docker Hub.
- `linux/amd64` only.
- Tags are `latest` and the short git commit.
- A compose YAML for TrueNAS is included.

Claude's (change if wrong):

- Alpine, not scratch: a shell for TrueNAS's app shell and `wget` for the health check.
- User 568 and state in `/data`.
- `make push` refuses a dirty working tree.

## Status (2026-12-16): built and run on the Mac in demo mode. Not pushed; not yet run on TrueNAS.

- `make image`: `amd64`, user `568:568`, 20.0 MB.
- No `.env` and no PDF anywhere in the image.
- `serve --demo` in the container (emulated on the Mac): the page answered 200 and the container became `healthy`.
- `serve` with no settings stops with "VENUE_VNC_ADDR is not set". With an address nothing listens on, it retries, and `/data/var/actions.jsonl` and `/data/var/shots` were made, owned by 568.

## To check (Mike)

- `docker login`, then `make push`. A new Docker Hub repository is **public** unless it is made private first. The image holds no password.
- On TrueNAS: the app starts, reaches the console from the NAS's network, and writes to the dataset.
