// Package scripts embeds the standalone sync scripts so that a binary installed
// with `go install` can write them to disk.
package scripts

import _ "embed"

//go:embed sync.sh
var SyncSh []byte
