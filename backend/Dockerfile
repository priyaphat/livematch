FROM golang:1.26.12-alpine AS build

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /livematch-backend .

FROM alpine:3.22
RUN apk upgrade --no-cache

WORKDIR /app
COPY --from=build /livematch-backend /usr/local/bin/livematch-backend
EXPOSE 8080
CMD ["livematch-backend"]

