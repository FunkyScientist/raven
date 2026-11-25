# --- web ---
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci
COPY web/ .
RUN npx vite build --outDir /out/dist --emptyOutDir

# --- go ---
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /out/dist ./internal/web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/raven ./cmd/raven \
 && mkdir -p /out/data

# --- runtime ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/raven /raven
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV RAVEN_DATA_DIR=/data
VOLUME /data
EXPOSE 8080 8081
ENTRYPOINT ["/raven", "serve"]
