FROM golang:1.26-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/app .

FROM alpine:3.24

RUN adduser -D -u 1000 app
WORKDIR /app

COPY --from=builder /out/app ./app
RUN mkdir -p /app/logs && chown -R app:app /app

USER app
EXPOSE 3000

ENTRYPOINT ["./app"]
CMD ["-role=api"]
