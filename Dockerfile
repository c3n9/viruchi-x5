FROM ghcr.io/cirruslabs/flutter:3.38.3 AS web
WORKDIR /build
COPY mobile/pubspec.yaml mobile/pubspec.lock ./
RUN flutter pub get
COPY mobile/lib ./lib
COPY mobile/web ./web
COPY mobile/assets ./assets
RUN flutter build web --no-pub --release --no-web-resources-cdn --no-wasm-dry-run

FROM golang:1.27.0 AS backend
WORKDIR /build
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/cmd ./cmd
COPY backend/internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /out/vyruchi ./cmd/api

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=backend /out/vyruchi /usr/local/bin/vyruchi
COPY --from=web /build/build/web/ /srv/web/
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/vyruchi"]
