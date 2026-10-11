FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /smart-notes ./cmd/server
RUN CGO_ENABLED=0 go build -o /consumer ./cmd/consumer

FROM alpine:3.21
RUN adduser -D -u 10001 appuser
COPY --from=build /smart-notes /usr/local/bin/smart-notes
COPY --from=build /consumer /usr/local/bin/consumer
USER appuser
EXPOSE 9090 9093
ENTRYPOINT ["smart-notes"]
