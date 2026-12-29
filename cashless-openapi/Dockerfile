FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /app .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -H cashless
COPY --from=builder /app /app
USER cashless
EXPOSE 8089
CMD ["/app"]
