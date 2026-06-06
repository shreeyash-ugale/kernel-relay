FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/kernel-relay-fixture ./cmd/kernel-relay-fixture
COPY internal/fixture ./internal/fixture
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /fixture ./cmd/kernel-relay-fixture

FROM alpine:3.21
COPY --from=build /fixture /usr/local/bin/kernel-relay-fixture
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/kernel-relay-fixture"]
