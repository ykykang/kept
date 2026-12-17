// Command kept runs the Kept personal-finance server.
package main

import (
	"log"

	"kept/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
