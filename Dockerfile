FROM node:22-alpine AS frontend-builder
WORKDIR /app/frontend
COPY frontend/package.json ./
RUN --mount=type=cache,target=/root/.npm npm install --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.23-alpine AS backend-builder
WORKDIR /app/backend
COPY backend/go.mod ./
COPY backend/main.go ./
COPY --from=frontend-builder /app/frontend/dist ./dist
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod tidy && CGO_ENABLED=0 go build -ldflags="-s -w" -o /bearnotes .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=backend-builder /bearnotes /app/bearnotes
VOLUME ["/data"]
EXPOSE 8080
CMD ["/app/bearnotes"]
