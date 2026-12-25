package main

import (
	"log"

	"github.com/DeepenLau/HamClip/internal/ui"
)

func main() {
	if err := ui.Run(); err != nil {
		log.Fatal(err)
	}
}
