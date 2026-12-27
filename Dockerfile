FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY server ./server
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/4g2proxy-server ./server

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /data
COPY --from=build /out/4g2proxy-server /usr/local/bin/4g2proxy-server
EXPOSE 7443 10801
ENTRYPOINT ["/usr/local/bin/4g2proxy-server", "-config", "/data/config.json"]
