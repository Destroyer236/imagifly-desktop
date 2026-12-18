//go:build !windows

package main

import "github.com/jchv/go-webview2"

func enableTurnstileBridge(_ webview2.WebView, _ string) error {
	return nil
}
