# syntax=docker/dockerfile:1

FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux
COPY go/go.mod go/go.sum ./go/
RUN cd go && go mod download
COPY go/ ./go/
ARG VERSION=0.1.0
RUN cd go \
    && go build -trimpath -ldflags="-s -w -X github.com/MrBigPorter/cairn/go/internal/platform/version.Version=${VERSION}" -o /out/gateway ./cmd/gateway \
    && go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f AS runtime
ARG VERSION=0.1.0
ENV VERSION=${VERSION}
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 cairn \
    && adduser -S -D -H -u 10001 -G cairn cairn
COPY --from=build /out/gateway /usr/local/bin/gateway
COPY --from=build /out/migrate /usr/local/bin/migrate
USER 10001:10001
EXPOSE 8080
ENTRYPOINT []
CMD ["/usr/local/bin/gateway"]
