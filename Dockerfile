FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /passphrase .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /passphrase /passphrase
EXPOSE 8080
ENTRYPOINT ["/passphrase"]
