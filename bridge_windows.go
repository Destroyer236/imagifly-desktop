//go:build windows

package main

import (
	"fmt"
	"reflect"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
)

type runtimeInterfaceHeader struct {
	itab unsafe.Pointer
	data unsafe.Pointer
}

// enableTurnstileBridge maps https://imagifly.net/<bridge-file> to a local
// folder inside the existing WebView2. The main UI remains on loopback; only
// the Turnstile iframe uses the official hostname required by siteverify.
//
// go-webview2 does not expose its Chromium/ICoreWebView2_3 handles, but the
// dependency version is pinned in go.mod. We read the private browser field
// once and use the library's own COM wrapper instead of duplicating its
// window/message-loop implementation.
func enableTurnstileBridge(w webview2.WebView, dir string) error {
	rv := reflect.ValueOf(w)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("invalid webview")
	}
	elem := rv.Elem()
	browserField := elem.FieldByName("browser")
	if !browserField.IsValid() || browserField.Kind() != reflect.Interface {
		return fmt.Errorf("unsupported webview layout: browser field missing")
	}
	if !browserField.CanAddr() {
		return fmt.Errorf("webview browser field is not addressable")
	}

	header := (*runtimeInterfaceHeader)(unsafe.Pointer(browserField.UnsafeAddr()))
	if header.data == nil {
		return fmt.Errorf("webview browser is not initialized")
	}
	chromium := (*edge.Chromium)(header.data)
	webview3 := chromium.GetICoreWebView2_3()
	if webview3 == nil {
		return fmt.Errorf("ICoreWebView2_3 is unavailable")
	}
	if err := webview3.SetVirtualHostNameToFolderMapping(
		"imagifly.net",
		dir,
		edge.COREWEBVIEW2_HOST_RESOURCE_ACCESS_KIND_ALLOW,
	); err != nil {
		return fmt.Errorf("map turnstile bridge host: %w", err)
	}
	return nil
}
