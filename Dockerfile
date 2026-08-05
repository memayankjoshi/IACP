FROM golang:1.23-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /iacp-gateway .

FROM alpine:3.19
RUN apk --no-cache add ca-certificates
WORKDIR /app
COPY --from=builder /iacp-gateway .

EXPOSE 8080

HEALTHCHECK --interval=15s --timeout=3s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

ENV IACP_PORT=8080
ENV IACP_UPSTREAM_URL=https://api.groq.com/openai/v1
ENV IACP_UPSTREAM_MODEL=llama-3.1-8b-instant
ENV IACP_ENABLE_TRANSPILE=false
ENV IACP_ENABLE_FINOPS=true
ENV IACP_STRICT_SCHEMA=false
ENV IACP_SCHEMA_LOCK_DEPTH=4

ENTRYPOINT ["./iacp-gateway"]
