# syntax=docker/dockerfile:1

# Stage 1: Build the program
FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tapal .

# Stage 2: Run it, without Go and without root
FROM alpine:3
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 tapal && install -d -o tapal -g tapal -m 700 /data
COPY --from=builder /tapal /usr/local/bin/tapal
USER tapal
# Folders such as ./data and ./data-live in the settings are then inside the volume.
WORKDIR /data
ENV TAPAL_DATA_DIR=./data TAPAL_ADDR=0.0.0.0:8080 TAPAL_MEDIA_ADDR=0.0.0.0:8081
EXPOSE 8080 8081
CMD ["tapal"]
