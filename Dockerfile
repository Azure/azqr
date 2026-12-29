# Dockerfile for Azure Quick Review (MCP server and web UI)
# This Dockerfile copies a pre-built binary into a minimal scratch image.
# Build the web UI first (make web) and then the binary so the UI is embedded.
ARG BUILDPLATFORM=linux/amd64

# Extract CA certificates from a known-good base image and prepare writable directories
FROM --platform=$BUILDPLATFORM alpine:3.21@sha256:48b0309ca019d89d40f670aa1bc06e426dc0931948452e8491e3d65087abc07d AS certs
RUN apk --no-cache add ca-certificates && mkdir -p /data /tmp && chmod 1777 /tmp

FROM --platform=$BUILDPLATFORM scratch

# Build arguments for multi-architecture support
ARG TARGETARCH=amd64

# Include CA certificates so TLS verification works for Azure endpoints
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt

# Temp directory (report exports) and data directory (session store at $HOME/.azqr/azqr.db)
COPY --from=certs /tmp /tmp
COPY --from=certs /data /data
ENV HOME=/data
VOLUME /data

# Copy the pre-built binary from local build to /usr/local/bin
COPY bin/linux_${TARGETARCH}/azqr /usr/local/bin/azqr

# 8080: MCP server (HTTP). 8765: web UI (docker run ... azqr ui --open=false --addr 0.0.0.0:8765 --allow-remote)
EXPOSE 8080 8765

# The MCP server requires a bearer token: set AZQR_MCP_TOKEN, or a random one is printed at startup.
# --allow-remote is required to listen on a non-loopback address inside the container.
ENTRYPOINT ["/usr/local/bin/azqr"]
CMD ["mcp", "--mode", "http", "--addr", "0.0.0.0:8080", "--allow-remote"]
