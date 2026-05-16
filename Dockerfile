FROM golang:1.23-alpine AS build
RUN apk --no-cache add git
WORKDIR /app
COPY go.mod main.go ./
RUN go mod tidy && CGO_ENABLED=0 go build -ldflags="-w -s" -o reader .

FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=build /app/reader .
EXPOSE 8080
CMD ["./reader"]
