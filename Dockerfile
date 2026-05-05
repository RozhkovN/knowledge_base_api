FROM golang:1.24-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /bin/baza-api ./cmd/server

FROM alpine:3.20

RUN adduser -D -g '' appuser
USER appuser
WORKDIR /app

COPY --from=builder /bin/baza-api /app/baza-api

EXPOSE 8900
ENV PORT=8900

CMD ["/app/baza-api"]
