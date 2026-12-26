# Fanar's server mode as a container image. Nothing is compiled here: the
# image takes a Linux build of fanar that build.sh puts in bin/ARCH (in a
# release, the binary from the published tarball, after its SHA-256 check),
# so it has no build steps and builds for amd64 and arm64 on any machine.
# See NOTES.md before changing it.
#
# The base is distroless static: no shell, no package manager, only CA
# certificates, time zones and the nonroot user (65532). Pinned by digest;
# Dependabot updates it.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

ARG TARGETARCH
ARG VERSION=dev
ARG REVISION=unknown
LABEL org.opencontainers.image.title="Fanar" \
      org.opencontainers.image.description="Light network monitor, server mode: HTTPS on port 8443 for the office network, with accounts" \
      org.opencontainers.image.source="https://github.com/AhmedElbedfy/fanar" \
      org.opencontainers.image.documentation="https://ahmedelbedfy.github.io/fanar/docker.html" \
      org.opencontainers.image.licenses="GPL-3.0-only" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"

COPY --chmod=0755 bin/${TARGETARCH}/fanar /usr/bin/fanar
COPY --chmod=0644 LICENSE /usr/share/licenses/fanar/LICENSE
# The data folder, owned by the nonroot user and closed to everyone else.
# A named volume starts as a copy of it, with the same owner and mode.
COPY --chown=65532:65532 --chmod=0700 data/ /var/lib/fanar/

# Tells Fanar it runs from this image: its hints name docker exec, and it
# exits with code 1 to finish a restore, so the restart policy starts it.
ENV FANAR_CONTAINER=docker
USER 65532:65532
WORKDIR /var/lib/fanar
VOLUME ["/var/lib/fanar"]
EXPOSE 8443/tcp

# fanar health checks HTTPS on the port with the certificate Fanar started
# with (the image has no curl or shell).
HEALTHCHECK --interval=30s --timeout=10s --start-period=60s --retries=3 \
    CMD ["/usr/bin/fanar", "health", "-q"]

ENTRYPOINT ["/usr/bin/fanar"]
CMD ["-server", "-data", "/var/lib/fanar"]
