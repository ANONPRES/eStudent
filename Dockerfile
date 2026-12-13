FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/estudent ./cmd/estudent \
 && mkdir -p /data/identity /data/directory /data/schedule /data/grades /data/campus /data/assistant

FROM scratch AS runtime
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/estudent /estudent
COPY --chown=10001:10001 --from=build /data /data
COPY web /web
USER 10001:10001
ENV LISTEN_ADDR=:8080 WEB_DIR=/web
EXPOSE 8080
ENTRYPOINT ["/estudent"]
