FROM python:3.12-slim-bookworm AS preview
WORKDIR /app
COPY api/dashboard api/dashboard
COPY api/directory api/directory
COPY scripts/preview-ui.py scripts/preview-ui.py
USER 65532:65532
CMD ["python3","-B","-u","scripts/preview-ui.py","--container-preview"]

FROM golang:1.24.1-bookworm AS go-tools
FROM rust:1.101.0-bookworm AS tests
COPY --from=go-tools /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}" GOWORK=off
RUN apt-get update && apt-get install -y --no-install-recommends python3 redis-tools redis-server age nodejs && rm -rf /var/lib/apt/lists/* && rustup component add clippy
WORKDIR /app
COPY . .
RUN go mod download all && cargo fetch --locked --manifest-path verifier/Cargo.toml
CMD ["bash","scripts/test-local.sh"]
