FROM golang:1.26 AS builder
WORKDIR /build
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /patrol-server ./cmd/server

FROM scratch AS final
COPY --from=builder /patrol-server /patrol-server
EXPOSE 56713
ENTRYPOINT ["/patrol-server"]
