FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -o /out/loadtest ./cmd/loadtest

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/loadtest /loadtest
ENTRYPOINT ["/loadtest"]
