FROM --platform=$BUILDPLATFORM golang:1.27.4 AS build
WORKDIR /src/compat
COPY march /src/march
COPY compat .
ENV CGO_ENABLED=0
RUN go test -mod=readonly -count=1 -run '^(TestVisionClose|TestLocalVision)$' ./panel
ARG TARGETARCH
RUN GOOS=linux GOARCH=$TARGETARCH go build -mod=readonly -trimpath -ldflags="-s -w" -o /tmp/XrayR .
FROM ghcr.io/xrayr-project/xrayr:v0.9.2
COPY --from=build /tmp/XrayR /usr/local/bin/XrayR
ENTRYPOINT ["/usr/local/bin/XrayR","--config","/etc/XrayR/config.yml"]
