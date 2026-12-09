FROM golang:1.25-alpine

WORKDIR /app

RUN apk add --no-cache git && go install github.com/air-verse/air@latest

COPY go.mod ./
RUN go mod download

COPY . .

EXPOSE 8080
# air rebuilds ./cmd/mydata on change and runs `mydata serve` (see .air.toml).
CMD ["air", "-c", ".air.toml"]
