# Multi-stage production Dockerfile for Backend Go API + Customized Stockfish C++ + Analyzer
FROM debian:bookworm-slim AS cpp-builder
RUN apt-get update && apt-get install -y --no-install-recommends \
    g++ make curl ca-certificates && rm -rf /var/lib/apt/lists/*

WORKDIR /src
COPY engine ./engine

# Build customized Stockfish (x86-64-sse41-popcnt for broad cloud CPU compatibility)
RUN cd engine/stockfish/src && \
    make -j"$(nproc)" build ARCH=x86-64-sse41-popcnt COMP=gcc && \
    mkdir -p /out/bin && \
    cp stockfish /out/bin/stockfish && \
    cp nn-*.nnue /out/bin/

# Build C++20 analyzer worker
RUN g++ -std=c++20 -O3 -Wall -Wextra engine/analyzer/main.cpp -o /out/bin/analyzer

FROM golang:1.22-bookworm AS go-builder
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/server ./cmd/server

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates libstdc++6 && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=cpp-builder /out/bin /app/bin
COPY --from=go-builder /out/server /app/server
COPY database/migrations /app/database/migrations

ENV PORT=8080
ENV STOCKFISH_PATH=/app/bin/stockfish
ENV ANALYZER_PATH=/app/bin/analyzer
ENV ANALYSIS_DEPTH=15
ENV FREE_DAILY_REVIEWS=2

EXPOSE 8080
CMD ["/app/server"]
