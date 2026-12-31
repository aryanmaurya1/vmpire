FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run check && npm run build

FROM golang:1.27-alpine AS go-builder
ARG TARGETARCH
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY internal/ ./internal/
COPY --from=web-builder /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH:-amd64} go build -ldflags="-s -w" -o /out/vmpire .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 vmpire
COPY --from=go-builder /out/vmpire /usr/local/bin/vmpire
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/vmpire"]
