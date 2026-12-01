FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/monolith ./cmd/monolith

FROM alpine:3.21
RUN adduser -D -u 10001 app
COPY --from=build /out/monolith /app/monolith
USER app
EXPOSE 8080
ENTRYPOINT ["/app/monolith"]
