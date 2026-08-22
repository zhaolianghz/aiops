FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN GOPROXY=https://goproxy.cn,direct go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /aiops ./cmd/aiops

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /aiops /usr/local/bin/aiops
EXPOSE 8080
ENTRYPOINT ["aiops"]
