FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY fonts ./fonts
RUN CGO_ENABLED=0 go build -o /discord-rpc-sharing .

FROM scratch
COPY --from=build /discord-rpc-sharing /discord-rpc-sharing
EXPOSE 8080
ENTRYPOINT ["/discord-rpc-sharing"]
