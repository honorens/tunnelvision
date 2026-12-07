FROM alpine:3.25.0
RUN apk add --no-cache nftables && install -d -m 755 /etc/tunnelvision
COPY --chmod=755 guard.sh /usr/local/bin/guard
COPY --chmod=644 scanners.txt /etc/tunnelvision/scanners.txt
ENTRYPOINT ["/usr/local/bin/guard"]
