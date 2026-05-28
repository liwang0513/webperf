FROM golang:1.23-alpine AS build

WORKDIR /src
COPY go.mod .
COPY main.go .
RUN go build -o /worker .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates wget
COPY --from=build /worker /worker
EXPOSE 9100
CMD ["/worker"]

