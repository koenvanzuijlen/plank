FROM golang:1.27.5 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

RUN mkdir /data

COPY . .

ENV CGO_ENABLED=0

# Build the script of the pages. The binary embeds it.
RUN go generate ./internal/server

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
