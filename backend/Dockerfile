# One image for every backend service. The command picks the job: api, worker, bot or migrate.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /vocabbia ./cmd/vocabbia

FROM alpine:3.24
# opusenc turns voice samples into the format that Telegram plays in a chat.
RUN apk add --no-cache ca-certificates opus-tools && adduser -D -u 10001 vocabbia
COPY --from=build /vocabbia /usr/local/bin/vocabbia
USER vocabbia
EXPOSE 8080
CMD ["vocabbia", "api"]
