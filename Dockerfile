FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/briefmap ./cmd/briefmap

FROM scratch
COPY --from=build /out/briefmap /briefmap
ENTRYPOINT ["/briefmap"]
