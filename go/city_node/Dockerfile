FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/city_node .

FROM alpine:3.21
WORKDIR /app
COPY --from=builder /out/city_node /app/city_node
COPY etc/city_node.json /app/etc/city_node.json
EXPOSE 18080
ENTRYPOINT ["/app/city_node", "-f", "/app/etc/city_node.json"]
