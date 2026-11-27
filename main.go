package main

import (
	"go-screeps/internal/ui"
	"log"
)

func main() {
	if err := ui.Run(); err != nil {
		log.Fatal(err)
	}
}
