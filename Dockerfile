# syntax=docker/dockerfile:1

FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/unitman-differ .

FROM alpine:3.20
# Метка защищает образ от очистки на раннере:
# docker image prune -af --filter label!=unitman.keep=true удаляет образы без неё.
LABEL unitman.keep=true
RUN apk add --no-cache git
COPY --from=build /out/unitman-differ /usr/local/bin/unitman-differ
ENV UNITMAN_DIR=/workspace \
    UNITMAN_HOST=0.0.0.0 \
    UNITMAN_PORT=8080 \
    HOME=/tmp
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["unitman-differ"]
