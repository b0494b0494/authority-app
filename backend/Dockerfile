FROM golang:1.27-alpine

WORKDIR /app

# go-sqlite3 needs cgo.
RUN apk add --no-cache gcc musl-dev
ENV CGO_ENABLED=1

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o /server

EXPOSE 8080

CMD [ "/server" ]
