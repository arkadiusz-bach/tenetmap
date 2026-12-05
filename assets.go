// Package tenetmap holds the files the Go programs embed from the repository: the message catalogs.
package tenetmap

import "embed"

// Locales holds locales/*.json, the translations of the English messages.
//
//go:embed locales/*.json
var Locales embed.FS
