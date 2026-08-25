FROM golang:1.26

ENV GOPROXY=off GOSUMDB=off CGO_ENABLED=1

WORKDIR /app
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN go build -mod=vendor -o /usr/local/bin/runwayguard ./cmd/runwayguard

EXPOSE 21215
CMD ["runwayguard", "-addr", "0.0.0.0:21215", "-data", "/var/lib/runwayguard", "-web", "/app/web"]
