// Command migrate applies gateway PostgreSQL migrations.
package main

import (
	"os"

	"github.com/MrBigPorter/cairn/go/internal/apps/migrate/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
