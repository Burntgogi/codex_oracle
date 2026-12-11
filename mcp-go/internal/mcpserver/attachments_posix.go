//go:build !windows

package mcpserver

import "os"

func newPrivateAttachmentDir() (string, error) {
	return os.MkdirTemp("", "codex-oracle-attachment-")
}
