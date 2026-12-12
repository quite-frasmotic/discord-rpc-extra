FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY fonts ./fonts
COPY hdr ./hdr
RUN CGO_ENABLED=0 go build -o /discord-rpc-sharing .

# ffmpeg makes the videos for link previews (EMBED_MODE=video).
FROM alpine:3
RUN apk add --no-cache ffmpeg
COPY --from=build /discord-rpc-sharing /discord-rpc-sharing
EXPOSE 8080
ENTRYPOINT ["/discord-rpc-sharing"]
