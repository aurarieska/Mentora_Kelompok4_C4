FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/app .

FROM alpine:3.24
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 1000 app \
    && adduser -S -D -H -u 1000 -G app app \
    && mkdir -p /opt/mentora/logs \
    && chown app:app /opt/mentora/logs
WORKDIR /opt/mentora
COPY --from=build /out/app ./app
USER app
ENTRYPOINT ["./app"]
CMD ["-role=api"]
