package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
)

func main() {
	log.Print(os.Args)
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: %s command args...\n", os.Args[0])
		os.Exit(1)
	}

	if os.Args[1] == "server" {
		cc, err := generateOrLoadKeypair()

		if err != nil {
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

		server(*cc)
	} else if os.Args[1] == "handshake" {
		if len(os.Args) != 3 {
			fmt.Fprintf(os.Stderr, "usage: %s handshake parameters\n", os.Args[0])
			os.Exit(1)
		}

		cc, err := waitForKeypair()

		if err != nil {
			log.Fatal(err)
		}

		err := doHandshake(os.Args[2], *cc)

		if err != nil {
			log.Fatal(err)
		}
	} else {
		fmt.Fprintf(os.Stderr, "Unknown command %s\n", os.Args[1])
		os.Exit(1)
	}
}
