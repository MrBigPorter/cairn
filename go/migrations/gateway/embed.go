// Package gatewaymigrations embeds the gateway PostgreSQL migrations.
package gatewaymigrations

import "embed"

// Files contains every up/down SQL migration for the gateway database.
//
//go:embed *.sql
var Files embed.FS
