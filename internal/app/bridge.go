package app

import (
	"io"
	"os"
	"path/filepath"
)

// TurnstileBridgeHost is the official origin used by the WebView2 virtual
// host mapping. Cloudflare siteverify binds a token to the widget hostname;
// a challenge rendered on 127.0.0.1 is rejected by upstream.
const TurnstileBridgeHost = "imagifly.net"

// MaterializeTurnstileBridge writes the embedded bridge page to a real folder
// because SetVirtualHostNameToFolderMapping maps a filesystem directory, not
// an embed.FS.
func (s *Server) MaterializeTurnstileBridge() (string, error) {
	dir := filepath.Join(mustConfigDir(), "turnstile-bridge")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	src, err := s.Web.Open("turnstile-bridge.html")
	if err != nil {
		return "", err
	}
	defer src.Close()

	dstPath := filepath.Join(dir, "turnstile.html")
	tmpPath := dstPath + ".tmp"
	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return dir, nil
}
