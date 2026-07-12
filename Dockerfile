FROM golang:1.25-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/task-api ./cmd/api

FROM alpine:3.22

WORKDIR /app
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /bin/task-api /usr/local/bin/task-api

EXPOSE 8080
ENTRYPOINT ["task-api"]
