# syntax=docker/dockerfile:1

ARG GO_VERSION="1.27"
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build

WORKDIR /build
RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum ./
RUN go mod download
COPY . .

ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT

# Embed the time zone database so TZ also controls archive timestamps in scratch.
RUN --mount=type=cache,target=/root/.cache/go-build \
    GOOS="${TARGETOS}" GOARCH="${TARGETARCH}" GOARM="${TARGETVARIANT#v}" \
    CGO_ENABLED=0 go build -tags timetzdata -ldflags "-s -w" -trimpath -o /go2rtc

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /go2rtc /usr/local/bin/

EXPOSE 1984 8554 8555 8555/udp
VOLUME /config
WORKDIR /config
ENTRYPOINT ["/usr/local/bin/go2rtc"]
CMD ["-config", "/config/go2rtc.yaml"]
