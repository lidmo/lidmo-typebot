FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/lidmo-typebot ./cmd/lidmo-typebot \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/provision ./cmd/provision \
 && mkdir /out/data

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/lidmo-typebot /lidmo-typebot
COPY --from=build /out/provision /provision
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV STORE_PATH=/data/lidmo-typebot.db
ENV PORT=8080
VOLUME /data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/lidmo-typebot"]
