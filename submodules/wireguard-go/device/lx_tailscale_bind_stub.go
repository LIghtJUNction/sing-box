//go:build !with_tailscale

package device

import "github.com/sagernet/wireguard-go/conn"

func lxTransportBind(bind conn.Bind) conn.Bind { return bind }
