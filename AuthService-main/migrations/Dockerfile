FROM golang:1.24-alpine

RUN apk add --no-cache git
RUN go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.3

ENTRYPOINT ["migrate"]
