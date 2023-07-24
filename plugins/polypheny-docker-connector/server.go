package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"sync"

	"google.golang.org/protobuf/encoding/protodelim"
	"main/proto"
)

// Don't forget to change PolyphenyDockerClient as well!
const VERSION = 1

// Returns true if the version matches, false otherwise
func checkVersion(client *PolyphenyDockerClient, req *proto.VersionRequest) (*proto.VersionResponse, bool) {
	uuid, err := client.GetHostId()

	if err != nil {
		log.Print("GetHostId: ", err)
		return nil, false
	}

	return &proto.VersionResponse{Version: VERSION, Uuid: uuid}, req.Version == VERSION
}

func handleConnection(client *PolyphenyDockerClient, br *bufio.Reader, conn net.Conn) {
	// TODO: should there only be one active connection per UUID?
	req := &proto.Request{}

	// The first message is special
	err := protodelim.UnmarshalFrom(br, req)

	if err != nil {
		log.Print("Unmarshal first message: ", err)
		return
	}

	resp := &proto.Response{MessageId: req.MessageId}
	switch m := req.InnerMessage.(type) {
	case *proto.Request_Version:
		r, ok := checkVersion(client, m.Version)
		resp.InnerMessage = &proto.Response_Version{r}
		_, err = protodelim.MarshalTo(conn, resp)

		if err != nil {
			log.Print("Marshal version message: ", err)
			return
		}

		if !ok {
			log.Print("Version mismatch, aborting")
			return
		}

	case *proto.Request_Upgrade:
		r, uuid := checkUpgrade(m.Upgrade)
		resp.InnerMessage = &proto.Response_Upgrade{r}
		_, err = protodelim.MarshalTo(conn, resp)

		if err != nil {
			log.Print("Marshal upgrade message: ", err)
			return
		}

		if uuid != "" {
			startUpgrade(uuid)
		}
		return

	default:
		log.Print("First message must either be a version or a update")
		return
	}

	for {
		err = protodelim.UnmarshalFrom(br, req)

		if err != nil {
			if err != io.EOF {
				log.Print("Unmarshal: ", err)
			}
			break
		}

		resp = &proto.Response{MessageId: req.MessageId}
		switch m := req.InnerMessage.(type) {
		case *proto.Request_Version:
			log.Print("Unexpected version message: version can only appear as first message")
			break

		case *proto.Request_Upgrade:
			log.Print("Unexpected update message: update can only appear as first message")
			break

		case *proto.Request_CreateContainer:
			r := client.CreateContainer(m.CreateContainer)
			resp.InnerMessage = &proto.Response_CreateContainer{r}

		case *proto.Request_StartContainer:
			r := client.StartContainer(m.StartContainer)
			resp.InnerMessage = &proto.Response_StartContainer{r}

		case *proto.Request_InspectContainer:
			r := client.InspectContainer(m.InspectContainer)
			resp.InnerMessage = &proto.Response_InspectContainer{r}

		case *proto.Request_StopContainer:
			r := client.StopContainer(m.StopContainer)
			resp.InnerMessage = &proto.Response_StopContainer{r}

		case *proto.Request_DeleteContainer:
			r := client.DeleteContainer(m.DeleteContainer)
			resp.InnerMessage = &proto.Response_DeleteContainer{r}

		case *proto.Request_ListContainers:
			r := client.ListContainers(m.ListContainers)
			resp.InnerMessage = &proto.Response_ListContainers{r}

		case *proto.Request_GetPorts:
			r := client.GetPorts(m.GetPorts)
			resp.InnerMessage = &proto.Response_GetPorts{r}

		case *proto.Request_ExecuteCommand:
			r := client.ExecuteCommand(m.ExecuteCommand)
			resp.InnerMessage = &proto.Response_ExecuteCommand{r}

		case *proto.Request_CreateVolume:
			r := client.CreateVolume(m.CreateVolume)
			resp.InnerMessage = &proto.Response_CreateVolume{r}

		case *proto.Request_DeleteVolume:
			r := client.DeleteVolume(m.DeleteVolume)
			resp.InnerMessage = &proto.Response_DeleteVolume{r}

		case *proto.Request_Ping:
			r := client.PingRequest(m.Ping)
			resp.InnerMessage = &proto.Response_Ping{r}

		case nil:
			log.Print("No inner field")
		}

		_, err = protodelim.MarshalTo(conn, resp)

		if err != nil {
			log.Print("Marshal response: ", err)
			break
		}
	}
}

var clientCertLock sync.Mutex
var clientCert []byte

func updateClientCert() {
	cert, err := loadDecodePem(clientCertFile, "CERTIFICATE")

	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			log.Print("No client certificate yet")
		} else {
			log.Printf("Failed to load client certificate: %s", err.Error())
		}
		return
	}

	if cert != nil && len(cert) > 0 {
		clientCertLock.Lock()
		clientCert = cert
		clientCertLock.Unlock()
	}
}

func server(cc tls.Certificate) {
	http.HandleFunc("/reloadClientCert", func(w http.ResponseWriter, r *http.Request) {
		updateClientCert()
	})

	go http.ListenAndServe("127.0.0.1:7101", nil)

	updateClientCert()

	config := tls.Config{
		ClientAuth:             tls.RequireAnyClientCert,
		Certificates:           []tls.Certificate{cc},
		SessionTicketsDisabled: true,
		MinVersion:             tls.VersionTLS13,
		VerifyPeerCertificate: func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
			if verifiedChains != nil {
				return fmt.Errorf("Expected verifiedChains to be nil")
			}

			if len(rawCerts) != 1 {
				return fmt.Errorf("Expected exactly one client certificate")
			}

			clientCertLock.Lock()
			defer clientCertLock.Unlock()

			if clientCert != nil && len(clientCert) > 0 && bytes.Equal(clientCert, rawCerts[0]) {
				return nil
			}

			return fmt.Errorf("Invalid certificate")
		},
	}

	go proxy_server(&config)

	log.Print("Starting TLS Server on 0.0.0.0:7001")
	l, err := tls.Listen("tcp", "0.0.0.0:7001", &config)

	if err != nil {
		log.Fatal(err)
	}

	for {
		conn, err := l.Accept()

		if err != nil {
			log.Print("Accept: ", err)
			continue
		}

		tlsconn := conn.(*tls.Conn)
		err = tlsconn.Handshake()

		if err != nil {
			log.Print("Handshake: ", err)
			continue
		}

		cs := tlsconn.ConnectionState()
		c := cs.PeerCertificates[0]
		client, err := NewWithUUID(c.Subject.CommonName)

		if err != nil {
			log.Print("NewWithUUID: ", err)
			conn.Close()
			continue
		}

		br := bufio.NewReader(conn)

		go handleConnection(client, br, conn)
	}
}
