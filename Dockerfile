FROM node:22-alpine AS frontend
WORKDIR /app
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.27-alpine AS backend
WORKDIR /app
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -o /abacus .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend /abacus /abacus
COPY --from=frontend /app/out /public
ENV STATIC_DIR=/public
EXPOSE 8080
ENTRYPOINT ["/abacus"]
