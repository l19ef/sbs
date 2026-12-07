FROM node:24-alpine AS console
WORKDIR /src/ui
COPY ui/package*.json ./
RUN npm ci
COPY ui/index.html ui/vite.config.js ./
COPY ui/src/ ./src/
RUN npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal/builder/*.go ./internal/builder/
COPY cmd/sbs/*.go ./cmd/sbs/
COPY --from=console /src/cmd/sbs/web/ ./cmd/sbs/web/
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -o /out/sbs ./cmd/sbs

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/sbs /sbs
WORKDIR /etc/sbs
USER 65532:65532
ENTRYPOINT ["/sbs"]
