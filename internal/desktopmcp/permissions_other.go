//go:build !unix

package desktopmcp

import "os"

// The Windows user profile supplies the ACL for its AF_UNIX socket.
func privateMode(os.FileInfo) bool { return true }
