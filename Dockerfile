# syntax=docker/dockerfile:1
FROM golang:1.26.12-bookworm AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -o /signal ./cmd/signal

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates wget \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /signal /signal
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=5 CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/signal"]
CMD ["-addr", "0.0.0.0:8080"]
