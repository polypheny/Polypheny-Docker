package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const paramCacheFile = "/data/param_cache"

func saveToFile(filename string, data []byte) error {
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)

	if err != nil {
		return err
	}

	_, err = f.Write(data)

	return err
}

func saveEncodePemFile(f *os.File, description string, data []byte) error {
	pemdata := pem.EncodeToMemory(&pem.Block{Type: description, Bytes: data})
	_, err := f.Write(pemdata)
	return err
}

func saveEncodePem(filename string, description string, extraFlags int, data []byte) error {
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|extraFlags, 0600)

	if err != nil {
		return err
	}

	defer f.Close()

	return saveEncodePemFile(f, description, data)
}

func loadFile(filename string) ([]byte, error) {
	f, err := os.Open(filename)

	if err != nil {
		return nil, err
	}

	defer f.Close()

	return io.ReadAll(f)
}

func loadDecodePem(filename string, description string) ([]byte, error) {
	content, err := loadFile(filename)

	if err != nil {
		return nil, err
	}

	block, rem := pem.Decode(content)

	if block == nil || len(rem) != 0 {
		return nil, fmt.Errorf("Expected exactly one PEM encoded block")
	}

	if block.Type != description {
		return nil, fmt.Errorf("Expected block of type %s", description)
	}

	return block.Bytes, nil
}

func generateAndSaveKeypair(certFile string, keyFile string) error {
	pk, sk, err := ed25519.GenerateKey(rand.Reader)

	if err != nil {
		return err
	}

	crt := x509.Certificate{
		Version:      3,
		SerialNumber: big.NewInt(0),
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(time.Hour * 24 * 365 * 10),
		Issuer:       pkix.Name{CommonName: "polypheny-docker-connector"},
		Subject:      pkix.Name{CommonName: "polypheny-docker-connector"},
	}

	derkey, err := x509.MarshalPKCS8PrivateKey(sk)

	der, err := x509.CreateCertificate(rand.Reader, &crt, &crt, pk, sk)

	if err != nil {
		return fmt.Errorf("Creating certificate: ", err)
	}

	err = saveEncodePem(keyFile, "PRIVATE KEY", os.O_EXCL, derkey)

	if err != nil {
		return fmt.Errorf("Saving key: ", err)
	}

	err = saveEncodePem(certFile, "CERTIFICATE", os.O_EXCL, der)

	if err != nil {
		return fmt.Errorf("Saving certificate: ", err)
	}

	return nil
}

func loadKeypair(certFile string, keyFile string) (*tls.Certificate, error) {
	keyPem, err := loadFile(keyFile)

	if err != nil {
		return nil, err
	}

	certPem, err := loadFile(certFile)

	if err != nil {
		return nil, err
	}

	cc, err := tls.X509KeyPair(certPem, keyPem)

	if err != nil {
		return nil, err
	}

	return &cc, nil
}

func generateOrLoadKeypair(certFile string, keyFile string) (*tls.Certificate, error) {
	// We check for the keyFile to know if we have to generate a keypair.
	// generateAndSaveKeypair uses O_EXCL to create the file, so even when
	// two processes should call the function, one will fail.  Because of
	// the setup with docker, there should be no two main processes anyways
	_, err := os.Open(keyFile)

	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		err = generateAndSaveKeypair(certFile, keyFile)
		if err != nil {
			return nil, err
		}
	}

	return loadKeypair(certFile, keyFile)
}

func waitForKeypair(certFile string, keyFile string, readyFile string) (*tls.Certificate, error) {
	for {
		_, err := os.Open(readyFile)

		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				time.Sleep(1 * time.Second)
				continue
			}
			return nil, err
		}
		break
	}

	return loadKeypair(certFile, keyFile)
}

// returns true if the server was started with the same parameters before
func checkAndCacheParameters(params string) bool {
	newParams := sha256.Sum256([]byte(params))

	old, err := loadFile(paramCacheFile)

	if err != nil {
		err = saveToFile(paramCacheFile, newParams[:])
		if err != nil {
			log.Print(err)
		}
		return false
	}

	// This can only happen if we create a new container with an old volume
	if !hmac.Equal(old, newParams[:]) {
		err = saveToFile(paramCacheFile, newParams[:])
		if err != nil {
			log.Print(err)
		}
		return false
	}

	return true
}

type clientCertificate []byte

type clientCertificates struct {
	clientCerts    []clientCertificate
	lock           sync.Mutex
	clientCertsDir string
}

func newClientCertificate(clientCertsDir string) *clientCertificates {
	return &clientCertificates{clientCertsDir: clientCertsDir}
}

func (c *clientCertificates) update() {
	clientCerts := make([]clientCertificate, 0)

	entries, err := fs.ReadDir(os.DirFS(filepath.Dir(c.clientCertsDir)), filepath.Base(c.clientCertsDir))

	if err != nil {
		log.Printf("Failed to scan for client certificates: %v", err)
		return
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "client-") && strings.HasSuffix(entry.Name(), ".cert") {
			certFile := fmt.Sprintf("%s/%s", c.clientCertsDir, entry.Name())
			cert, err := loadDecodePem(certFile, "CERTIFICATE")
			if err != nil {
				log.Printf("Could not load certificate from %s: %v", certFile, err)
				continue
			}
			if cert != nil && len(cert) > 0 {
				clientCerts = append(clientCerts, cert)
			}
		}
	}

	log.Printf("Loaded %d client certificates", len(clientCerts))

	c.lock.Lock()
	c.clientCerts = clientCerts
	c.lock.Unlock()
}

func (c *clientCertificates) verifier() func([][]byte, [][]*x509.Certificate) error {
	return func(rawCerts [][]byte, verifiedChains [][]*x509.Certificate) error {
		if verifiedChains != nil {
			return fmt.Errorf("Expected verifiedChains to be nil")
		}

		if len(rawCerts) != 1 {
			return fmt.Errorf("Expected exactly one client certificate")
		}

		c.lock.Lock()
		defer c.lock.Unlock()

		for _, cert := range c.clientCerts {
			if bytes.Equal(cert, rawCerts[0]) {
				return nil
			}
		}

		return fmt.Errorf("Invalid certificate")
	}
}
