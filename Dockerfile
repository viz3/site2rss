# syntax=docker/dockerfile:1

FROM golang:1.27.4-alpine AS build
WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /site2rss .

FROM alpine:3.21
RUN addgroup -S site2rss && adduser -S -G site2rss site2rss
USER site2rss

COPY --from=build /site2rss /usr/local/bin/site2rss

EXPOSE 49567
ENTRYPOINT ["site2rss"]
CMD ["-serve", "-addr", "0.0.0.0:49567"]
