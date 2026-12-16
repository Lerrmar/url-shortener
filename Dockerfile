FROM golang:1.24-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /url-shortener ./cmd/url-shortener

FROM alpine:3.22
WORKDIR /app
COPY --from=build /url-shortener /app/url-shortener
COPY config ./config
CMD ["/app/url-shortener"]
