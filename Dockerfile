FROM golang:1-alpine AS builder
WORKDIR /src
COPY go.mod *.go index.html ./
COPY inbox/example.txt inbox/example.txt
RUN CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -trimpath -o /observer .
FROM alpine:3
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 observer && mkdir /data && chown observer /data
COPY --from=builder /observer /usr/local/bin/observer
WORKDIR /home/observer
USER observer
ENV OBSERVER_DATA=/data PORT=8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/observer"]
