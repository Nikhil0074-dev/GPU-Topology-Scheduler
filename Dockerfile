# Run hack/deps.sh before building.
FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY . .
RUN mkdir /out && CGO_ENABLED=1 go build -tags nvml -o /out/ ./cmd/...

FROM debian:bookworm-slim
COPY --from=build /out/ /usr/local/bin/
