// Command gateway runs the Cairn IM gateway process.
package main

import (
	"os"

	"github.com/MrBigPorter/cairn/go/internal/apps/gateway/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
