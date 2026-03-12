FROM golang:1.25-alpine

WORKDIR /app

RUN apk add --no-cache git && go install github.com/air-verse/air@latest

COPY go.mod ./
RUN go mod download

COPY . .

EXPOSE 8080
CMD ["air", "-c", ".air.toml"]
