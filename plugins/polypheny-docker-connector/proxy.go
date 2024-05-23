package main

import (
	"context"
	"crypto/tls"
	"log"
	"net"
	"strings"
	"time"
)

func read_conn_string(conn net.Conn) (string, error) {
	connline := make([]byte, 0)
	for {
		b := make([]byte, 1)
		n, err := conn.Read(b)

		if n == 1 {
			if b[0] == '\n' {
				break
			}
			connline = append(connline, b[0])
		}

		if err != nil {
			return "", err
		}
	}

	return string(connline), nil
}

func proxy_server(cc tls.Certificate, proxyClientCert *clientCertificates) {
	config := tls.Config{
		ClientAuth:             tls.RequireAnyClientCert,
		Certificates:           []tls.Certificate{cc},
		SessionTicketsDisabled: true,
		MinVersion:             tls.VersionTLS13,
		VerifyPeerCertificate:  proxyClientCert.verifier(),
	}

	l, err := tls.Listen("tcp", "0.0.0.0:7003", &config)

	if err != nil {
		log.Fatal(err)
	}

	log.Print("Listening on 0.0.0.0:7003")

	for {
		conn, err := l.Accept()
		log.Print("NEW CONNECTION")

		if err != nil {
			log.Print("Accept: ", err)
			continue
		}

		tlsconn := conn.(*tls.Conn)

		ctx, _ := context.WithTimeout(context.Background(), 500*time.Millisecond)
		err = tlsconn.HandshakeContext(ctx)

		if err != nil {
			log.Print("Handshake: ", err)
			continue
		}

		cs := tlsconn.ConnectionState()
		c := cs.PeerCertificates[0]
		client, err := NewWithUUID(c.Subject.CommonName)

		if err != nil {
			log.Print("NewWithUUID: ", err)
			continue
		}

		connline, err := read_conn_string(conn)

		if err != nil {
			log.Print("ConnString: ", err)
			continue
		}

		uuid, port, cut := strings.Cut(connline, ":")

		if !cut {
			log.Print("Invalid connection string")
			continue
		}

		ip, err := client.GetInternalIP(uuid)

		if err != nil {
			log.Print("Could not get IP address", err)
			continue
		}

		dc, err := net.Dial("tcp", ip+":"+port)

		if err != nil {
			log.Print(err)
			conn.Close()
			continue
		}

		go func() {
			for {
				buf := make([]byte, 256)
				n, err := dc.Read(buf)

				if n > 0 {
					conn.Write(buf[:n])
				}

				if err != nil {
					break
				}
			}
		}()

		go func() {
			for {
				buf := make([]byte, 256)
				n, err := conn.Read(buf)

				if n > 0 {
					dc.Write(buf[:n])
				}

				if err != nil {
					break
				}
			}
		}()

		log.Print("Established connection for " + c.Subject.CommonName + " from " + conn.RemoteAddr().String() + " to " + uuid + " port " + port)
	}
}
