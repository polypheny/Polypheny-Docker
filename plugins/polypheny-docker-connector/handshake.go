package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// DO NOT INCREASE TO 255 WITHOUT FIXING THE AUTHENTICATION VALUE
const HANDSHAKE_VERSION = 1

type HandshakeParameters struct {
	expectedFingerprint []byte
	psk                 []byte
	uuid                []byte
}

func parseHandshakeParameters(params string) (*HandshakeParameters, error) {
	parts := strings.Split(params, ",")

	if parts[0] != strconv.Itoa(HANDSHAKE_VERSION) {
		return nil, fmt.Errorf("Mismatched protocols, update the container or Polypheny (Requested version: %s, supported version: %d)", parts[0], HANDSHAKE_VERSION)
	}

	if len(parts) != 4 {
		return nil, fmt.Errorf("Expected exactly four comma separated values")
	}

	fingerprint, err := base64.StdEncoding.DecodeString(parts[1])

	if err != nil {
		return nil, err
	}

	psk, err := base64.StdEncoding.DecodeString(parts[2])

	if err != nil {
		return nil, err
	}

	uuid, err := base64.StdEncoding.DecodeString(parts[3])

	if err != nil {
		return nil, err
	}

	if len(uuid) == 0 {
		return nil, fmt.Errorf("UUID must not be empty")
	}

	return &HandshakeParameters{
		expectedFingerprint: fingerprint,
		psk:                 psk,
		uuid:                uuid,
	}, nil
}

func appendLengthAndValue(buf *bytes.Buffer, data []byte) error {
	var length [4]byte

	binary.LittleEndian.PutUint32(length[:], uint32(len(data)))
	_, err := buf.Write(length[:])

	if err != nil {
		return err
	}

	_, err = buf.Write(data)

	if err != nil {
		return err
	}

	return nil
}

func computeAuthenticationValueV1(psk []byte, uuid []byte, channelBinding []byte, serverCert []byte, clientCert []byte) ([]byte, error) {
	// When changing the format of this, the HANDSHAKE_VERSION must be incremented
	buf := bytes.NewBuffer(nil)
	err := buf.WriteByte(byte(HANDSHAKE_VERSION))

	if err != nil {
		return nil, err
	}

	err = appendLengthAndValue(buf, uuid)

	if err != nil {
		return nil, err
	}

	err = appendLengthAndValue(buf, channelBinding)

	if err != nil {
		return nil, err
	}

	err = appendLengthAndValue(buf, serverCert)

	if err != nil {
		return nil, err
	}

	err = appendLengthAndValue(buf, clientCert)

	if err != nil {
		return nil, err
	}

	mac := hmac.New(sha256.New, psk)
	mac.Write(buf.Bytes())
	authValue := mac.Sum(nil)

	return authValue, nil
}

func saveCertificate(uuid, raw []byte, clientCertsDir, tmpDir string) error {
	filename := base64.StdEncoding.EncodeToString(uuid)

	file, err := os.CreateTemp(tmpDir, "temp-client-cert-*")

	if err != nil {
		return err
	}

	defer os.Remove(file.Name())

	err = saveEncodePemFile(file, "CERTIFICATE", raw)

	if err != nil {
		return err
	}

	err = os.Rename(file.Name(), fmt.Sprintf("%s/client-%s.cert", clientCertsDir, filename))

	return err
}

func doHandshake(handshakeParams string, serverCert tls.Certificate, clientCertsDir string, tmpDir string) error {
	params, err := parseHandshakeParameters(handshakeParams)

	if err != nil {
		return err
	}

	config := tls.Config{
		ClientAuth:             tls.RequestClientCert,
		Certificates:           []tls.Certificate{serverCert},
		SessionTicketsDisabled: true,
		MinVersion:             tls.VersionTLS13,
		VerifyPeerCertificate: func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {

			if verifiedChains != nil {
				return fmt.Errorf("Expected verifiedChains to be nil")
			}

			if len(rawCerts) != 1 {
				return fmt.Errorf("Expected exactly one client certificate")
			}

			clientCertFingerprint := sha256.Sum256(rawCerts[0])

			// No timing issue, we compare public values
			if bytes.Equal(clientCertFingerprint[:], params.expectedFingerprint) {
				return nil
			}

			return fmt.Errorf("Invalid certificate fingerprint")
		},
	}

	// Shutdown any other handshake listener
	_, _ = http.Post("http://127.0.0.1:7102/cancel", "text/html", nil)

	l, err := tls.Listen("tcp", "0.0.0.0:7002", &config)

	if err != nil {
		return err
	}

	var srv http.Server
	srv.Addr = "127.0.0.1:7102"
	http.HandleFunc("/cancel", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			log.Print("Another handshake was started, exiting...")
			l.Close()
			srv.Close()
			w.WriteHeader(200)
		}
		w.WriteHeader(405)
	})

	go srv.ListenAndServe()

	if err != nil {
		return err
	}

	// TODO: timeout, unless first handshake

	for {
		conn, err := l.Accept()

		if err != nil {
			return err
		}

		tlsconn := conn.(*tls.Conn)

		err = tlsconn.Handshake()

		if err != nil {
			log.Print("Handshake failed: ", err)
			continue
		}

		cs := tlsconn.ConnectionState()

		// Some checks here are redundant, this is why they crash: they should never be true
		if cs.PeerCertificates == nil {
			log.Fatal("Expected client certificate")
		}

		if len(cs.PeerCertificates) != 1 {
			log.Fatal("Invalid number of certificates")
		}

		c := cs.PeerCertificates[0]
		fp := sha256.Sum256(c.Raw)

		if !bytes.Equal(fp[:], params.expectedFingerprint) {
			log.Fatal("Unable to authenticate client")
		}

		if c.Subject.CommonName != string(params.uuid) || strings.Contains(c.Subject.CommonName, "_") {
			log.Fatal("Invalid UUID in certificate")
		}

		err = saveCertificate(params.uuid, c.Raw, clientCertsDir, tmpDir)

		if err != nil {
			return err
		}

		cb, err := cs.ExportKeyingMaterial("EXPORTER-Channel-Binding", []byte{}, 32)

		if err != nil {
			return err
		}

		auth, err := computeAuthenticationValueV1(params.psk, params.uuid, cb, serverCert.Certificate[0], c.Raw)

		if err != nil {
			return err
		}

		/*
		* Inform the main process (if available) about the new
		* certificate.  This is done before writing the authentication
		* value in order that the new certificate is already loaded
		* when the client will connect.  In the initial run the main
		* process will not listen yet and just wait for us to finish.
		 */
		_, err = http.Post("http://127.0.0.1:7101/reloadClientCert", "text/html", nil)

		if err != nil {
			log.Print("Post failed: ", err)
		}

		conn.Write(auth)

		conn.Close()
		l.Close()

		// Success
		return nil
	}
}
