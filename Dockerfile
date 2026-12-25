# docker run -d -p 8080:8080 -v edu-chess:/datos ghcr.io/reasol-edu/edu-chess
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY web web
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/edu-chess ./cmd/edu-chess && mkdir /out/datos

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/edu-chess /edu-chess
COPY --from=build --chown=65532:65532 /out/datos /datos
ENV EDU_CHESS_DATA=/datos TMPDIR=/datos
USER 65532
VOLUME /datos
EXPOSE 8080
ENTRYPOINT ["/edu-chess"]
