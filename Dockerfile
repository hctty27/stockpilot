FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY skills ./skills
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /stockpilot .
FROM alpine:3.22
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 stockpilot && mkdir -p /app/data && chown -R stockpilot /app
WORKDIR /app
COPY --from=build /stockpilot /usr/local/bin/stockpilot
USER stockpilot
ENV HTTP_ADDR=0.0.0.0:8080 STATE_PATH=/app/data/state.json DATABASE_PATH=/app/data/stockpilot.db
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["stockpilot"]
