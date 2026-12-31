FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./eneba/cmd \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/seed ./eneba/seed

# alpine instead of distroless: its wget is used by the health check.
FROM alpine:3.23
RUN adduser -D -H -u 10001 app
COPY --from=build /out/ /usr/local/bin/
USER 10001
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=3s --start-period=30s --retries=5 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
CMD ["api"]
