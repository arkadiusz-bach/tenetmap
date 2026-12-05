//go:build !unix

package main

import "os"

// owner is unknown outside Unix: a backup there leaves the owner of the files out.
func owner(os.FileInfo) (uid, gid int, ok bool) { return 0, 0, false }
