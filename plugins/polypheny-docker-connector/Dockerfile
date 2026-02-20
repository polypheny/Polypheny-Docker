FROM golang:latest
WORKDIR /usr/src/polypheny-docker-connector
RUN apt update && apt install -y protobuf-compiler
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest

ADD docker.proto /usr/src/polypheny-docker-connector/
RUN protoc --go_out=. docker.proto

ADD docker.go handshake.go main.go server.go utils.go upgrade.go proxy.go go.mod /usr/src/polypheny-docker-connector/
RUN go mod tidy
# CGO_ENABLED=0 leads to a static build.  See https://stackoverflow.com/questions/33113190
RUN CGO_ENABLED=0 go build main
FROM scratch
WORKDIR /
COPY --from=0 /usr/src/polypheny-docker-connector/main /main
EXPOSE 7001/tcp
EXPOSE 7002/tcp
EXPOSE 7003/tcp
ENTRYPOINT ["/main"]
CMD ["server"]
