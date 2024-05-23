package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: %s command args...\n", os.Args[0])
		os.Exit(1)
	}

	const keyFile = "/data/key.pem"
	const certFile = "/data/cert.pem"
	const clientCertsDir = "/data/clients"
	const tmpDir = "/data/tmp"
	const readyFile = "/data/ready"

	if os.Args[1] == "server" {
		cc, err := generateOrLoadKeypair(certFile, keyFile)

		if err != nil {
			log.Fatal(err)
		}

		err = os.Mkdir(clientCertsDir, 0700)

		if err != nil && !os.IsExist(err) {
			log.Fatal(err)
		}

		err = os.Mkdir(tmpDir, 0700)

		if err != nil && !os.IsExist(err) {
			log.Fatal(err)
		}

		saveToFile(readyFile, []byte{})

		if len(os.Args) == 3 && !checkAndCacheParameters(os.Args[2]) {
			log.Print("Starting handshake process")
			cmd := exec.Command(os.Args[0], "handshake", os.Args[2])
			cmd.Start()
			err := cmd.Wait()
			if err != nil {
				log.Print("Handshake process failed: ", err)
			}
		}

		server(*cc, clientCertsDir)
	} else if os.Args[1] == "handshake" {
		if len(os.Args) != 3 {
			fmt.Fprintf(os.Stderr, "usage: %s handshake parameters\n", os.Args[0])
			os.Exit(1)
		}

		cc, err := waitForKeypair(certFile, keyFile, readyFile)

		if err != nil {
			log.Fatal(err)
		}

		err = doHandshake(os.Args[2], *cc, clientCertsDir, tmpDir)

		if err != nil {
			log.Fatal(err)
		}
	} else {
		fmt.Fprintf(os.Stderr, "Unknown command %s\n", os.Args[1])
		os.Exit(1)
	}
}
