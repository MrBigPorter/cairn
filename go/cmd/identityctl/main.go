// Command identityctl performs controlled operational provisioning of apps,
// identity source allowlists, and named API keys.
package main

import (
	"os"

	"github.com/MrBigPorter/cairn/go/internal/apps/identityctl/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
