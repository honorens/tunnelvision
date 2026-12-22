# Minimal Xray image: official static release binary + geoip.dat on scratch.
# The fetch stage only downloads files, so it runs on the build platform (no QEMU needed).
FROM --platform=$BUILDPLATFORM alpine:3.25.1 AS fetch
ARG XRAY_VERSION=v26.12.22
ARG TARGETARCH
RUN apk add --no-cache curl unzip
WORKDIR /x
RUN set -eu; \
    case "$TARGETARCH" in \
      amd64) asset=Xray-linux-64.zip ;; \
      arm64) asset=Xray-linux-arm64-v8a.zip ;; \
      *) echo "unsupported arch: $TARGETARCH" >&2; exit 1 ;; \
    esac; \
    base="https://github.com/XTLS/Xray-core/releases/download/${XRAY_VERSION}"; \
    curl -fsSL --retry 3 -o x.zip "$base/$asset"; \
    curl -fsSL --retry 3 -o x.dgst "$base/$asset.dgst"; \
    want=$(sed -n 's/^SHA2-256= *//p' x.dgst); \
    [ -n "$want" ] && echo "$want  x.zip" | sha256sum -c -; \
    unzip -q x.zip xray geoip.dat; \
    mkdir -p out/etc/xray; \
    mv xray geoip.dat out/; \
    chmod 755 out/xray; chmod 644 out/geoip.dat

FROM scratch
COPY --from=fetch /x/out/ /
# geoip.dat is looked up next to the binary; geosite.dat (7.7 MB) is intentionally omitted.
ENV XRAY_LOCATION_ASSET=/
USER 65532:65532
ENTRYPOINT ["/xray"]
CMD ["run", "-c", "/etc/xray/config.json"]
