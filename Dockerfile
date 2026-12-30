FROM node:26.13.0-slim AS assets

WORKDIR /src

COPY package.json package-lock.json ./
RUN npm ci

COPY scripts/generate-assets.sh scripts/
COPY internal/server/browser internal/server/browser
COPY internal/server/icons/icons.txt internal/server/icons/

RUN sh scripts/generate-assets.sh

FROM golang:1.27.5 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

RUN mkdir /data

COPY . .
COPY --from=assets /src/internal/server/static internal/server/static
COPY --from=assets /src/internal/server/icons internal/server/icons

ENV CGO_ENABLED=0

RUN sh scripts/generate-code.sh

ARG VERSION=dev
RUN go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/plank ./cmd/plank

FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=build /out/plank /plank
COPY --from=build --chown=nonroot:nonroot /data /data

ENV DATABASE_PATH=/data/plank.db

USER nonroot

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/plank", "healthcheck"]

VOLUME /data

ENTRYPOINT ["/plank"]
