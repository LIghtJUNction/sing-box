package clashapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

var magicnetSelectorMu sync.Mutex

// MagicNet opts in at core launch, never via HTTP input. The local CLI owns
// the same atomic, locked store used by CLI selector transactions.
func persistMagicNetSelector(r *http.Request, group, node string) error {
	helper := os.Getenv("MAGICNET_SELECTOR_HELPER")
	if helper == "" || group == "" || group == "hotspot" ||
		isMagicNetTransient(r) {
		return nil
	}
	if !filepath.IsAbs(helper) {
		return os.ErrInvalid
	}
	payload, err := json.Marshal(map[string]string{"group": group, "node": node})
	if err != nil {
		return err
	}
	// Finish or fail within a bounded interval even if the browser disconnects.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, helper, "__selector-persist")
	cmd.Stdin = bytes.NewReader(payload)
	return cmd.Run()
}

func isMagicNetTransient(r *http.Request) bool {
	if r.Header.Get("X-MagicNet-Selector-Transient") != "1" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && net.ParseIP(host).IsLoopback()
}
