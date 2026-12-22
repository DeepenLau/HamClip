package main

import (
	"log"

	"github.com/DeepenLau/OpenPaste/internal/ui"
)

func main() {
	if err := ui.Run(); err != nil {
		log.Fatal(err)
	}
}
