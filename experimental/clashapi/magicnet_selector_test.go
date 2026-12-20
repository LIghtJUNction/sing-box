//go:build linux

package clashapi

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMagicNetSelectorHook(t *testing.T) {
	dir := t.TempDir()
	helper := filepath.Join(dir, "helper")
	output := filepath.Join(dir, "output")
	t.Setenv("MAGICNET_SELECTOR_HELPER", helper)
	t.Setenv("MAGICNET_TEST_OUTPUT", output)
	if err := os.WriteFile(helper, []byte("#!/bin/sh\n[ \"$1\" = __selector-persist ] || exit 2\ncat > \"$MAGICNET_TEST_OUTPUT\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("PUT", "/proxies/youtube-music-proxy", nil)
	if err := persistMagicNetSelector(request, "youtube-music-proxy", "node with spaces"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil || !strings.Contains(string(data), `"node":"node with spaces"`) {
		t.Fatalf("hook did not save selected member: %v", err)
	}
	request.RemoteAddr = "127.0.0.1:12345"
	request.Header.Set("X-MagicNet-Selector-Transient", "1")
	if err := persistMagicNetSelector(request, "youtube-music-proxy", "auto"); err != nil {
		t.Fatal(err)
	}
	request.Header.Del("X-MagicNet-Selector-Transient")
	if err := persistMagicNetSelector(request, "hotspot", "direct"); err != nil {
		t.Fatal(err)
	}
	updated, err := os.ReadFile(output)
	if err != nil || string(updated) != string(data) {
		t.Fatal("internal or hotspot update overwrote user preference")
	}
	t.Setenv("MAGICNET_SELECTOR_HELPER", filepath.Join(dir, "missing"))
	if persistMagicNetSelector(request, "youtube-music-proxy", "auto") == nil {
		t.Fatal("missing persistence helper must fail")
	}
}
