# packaging/docker

Stamp: 1.17.0

Fanar's server mode as a container image, `ghcr.io/OWNER/fanar`, for amd64 and arm64. The Linux service is in `../linux`.

## Files

| File | Job |
|---|---|
| `Dockerfile` | Copies `bin/ARCH/fanar`, the license and an empty 0700 data folder onto distroless static (nonroot, pinned by digest, Dependabot updates it). `FANAR_CONTAINER=docker`, user 65532, volume `/var/lib/fanar`, port 8443, `HEALTHCHECK fanar health -q`, `fanar -server -data /var/lib/fanar` |
| `build.sh` | `build.sh BINARY TAG ARCH IMAGE`: makes the build context in a temporary folder and runs `docker build --platform linux/ARCH`, with the version and commit as labels |
| `compose.yaml` | What people run: the port on IPv4 only, the named volume, `TZ`, `read_only`, `/tmp` in memory, `cap_drop: ALL`, `no-new-privileges`, process and memory limits. `FANAR_IMAGE` overrides the image (the test uses it) |
| `test.sh` | CI only, as root: runs `compose.yaml` and checks about 30 things: user, no capabilities, read-only, HTTPS and TLS 1.2, IPv4 only, health, setup code by `docker exec` and not in the log, fingerprint, first admin, `fanar user`, ping with no capability, restart and a new container keeping the data, the volume's owner and mode, no shell |

CI: the `docker` job in `test.yml` builds this commit for amd64 and arm64 and runs `test.sh` on a runner of the same architecture. `release.yml`: the `docker` job downloads the release's tarball for each architecture, checks its SHA-256, builds the image around that program, runs `test.sh`, and pushes `X.Y.Z-ARCH`; `docker-tags` joins the two as `X.Y.Z`, `X.Y` and `latest` with `docker buildx imagetools create`. Only the release workflow pushes, with the workflow's own token (`packages: write` on those jobs only).

## What Fanar does differently in the image

`FANAR_CONTAINER=docker` (`service.InContainer`) changes only:

- the hints (`service.Hint`): `docker exec fanar fanar setup-info` in the log line, `docker exec fanar fanar user reset NAME` in `setup-info`;
- `setup-info` names `https://DOCKER-HOST:PORT/` instead of the container's own addresses, which no browser can reach;
- after a restore, server mode exits with code 1 so the restart policy starts it again, as a Windows or systemd service does.

`fanar health` (internal/app/health.go) reads the port and fingerprint from `server-info.json`, connects to 127.0.0.1 and accepts only the certificate with that fingerprint, then `GET /api/ping`.

## Gotchas

- The Dockerfile has no `RUN`: everything is a `COPY`, so building for the other architecture needs no emulation. Keep it that way; anything that needs a shell has no place in a distroless image anyway.
- Ping: there are no capabilities, and a non-root process wouldn't get `CAP_NET_RAW` from `cap_add` anyway. Fanar falls back to the unprivileged ICMP socket (internal/checks/icmp_linux.go), which Docker allows by setting `net.ipv4.ping_group_range` in each container. With `network_mode: host` the host's range applies.
- Docker's published ports go around ufw and firewalld. Fanar's `allow` list still sees the real client address over IPv4 (DNAT). Over IPv6, docker-proxy hands the connection in from the bridge's gateway address, a private one, which `allow` would let in: that is why `compose.yaml` publishes `0.0.0.0:8443`. Don't change it to a bare `8443:8443`.
- The self-signed certificate names `localhost`, the container's hostname and the container's addresses, never the host's. The fingerprint check is what makes the warning safe.
- A named volume copies the image's `/var/lib/fanar` (owner 65532, 0700) the first time. A host folder doesn't: it must be made for 65532 by hand (docs: Server mode in Docker).
- The image doesn't hold any secret or data: `data/` in the build context is empty, and `.sha256`-checked binaries come from the release.
- GHCR: the first push makes the package, linked to the repository by the `org.opencontainers.image.source` label. Whether it is public is a package setting on GitHub, the owner's choice.
- Not built yet: image signing (cosign) and an SBOM; `docker build` with the default driver adds provenance only where the builder supports it.
