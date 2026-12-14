FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/workshop-desk ./cmd/server

FROM debian:bookworm-slim
WORKDIR /app
COPY --from=build /out/workshop-desk /usr/local/bin/workshop-desk
COPY web /app/web
ENV ADDR=:8080
EXPOSE 8080
CMD ["workshop-desk"]
