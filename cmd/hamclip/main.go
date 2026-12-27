package main

import (
	"log"

	"github.com/DeepenLau/HamClip/pkg/hamclip"
)

func main() {
	if err := hamclip.Run(hamclip.Options{}); err != nil {
		log.Fatal(err)
	}
}
