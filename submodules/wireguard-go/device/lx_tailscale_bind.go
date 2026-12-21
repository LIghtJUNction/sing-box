//go:build with_tailscale

package device

import (
	"sync"

	"github.com/sagernet/wireguard-go/conn"
)

// magicsock's connBind embeds *magicsock.Conn. Recognize that bind only,
// without importing Tailscale back into its WireGuard dependency.
type magicsockBind interface {
	conn.Bind
	Bind() conn.Bind
	ReSTUN(string)
}

func lxTransportBind(bind conn.Bind) conn.Bind {
	if _, ok := bind.(magicsockBind); ok {
		return &tailscaleBind{Bind: bind}
	}
	return bind
}

// The vendored device supplies complete datagrams at offset zero. Magicsock
// requires packet.GeneveFixedHeaderLength writable bytes even on a direct
// path. Reserve them at the bind boundary for every kind of outgoing packet.
const geneveHeadroom = 8

type tailscaleBind struct {
	conn.Bind
	batches sync.Pool
}

type sendBatch struct {
	data    []byte
	packets [][]byte
}

func (b *tailscaleBind) Send(bufs [][]byte, ep conn.Endpoint, offset int) error {
	if offset != 0 {
		return b.Bind.Send(bufs, ep, offset)
	}
	batch, _ := b.batches.Get().(*sendBatch)
	if batch == nil {
		batch = new(sendBatch)
	}
	n := len(bufs) * geneveHeadroom
	for _, buf := range bufs {
		n += len(buf)
	}
	if cap(batch.data) < n {
		batch.data = make([]byte, n)
	}
	if cap(batch.packets) < len(bufs) {
		batch.packets = make([][]byte, len(bufs))
	}
	packets := batch.packets[:len(bufs)]
	pos := 0
	for i, buf := range bufs {
		end := pos + geneveHeadroom + len(buf)
		packet := batch.data[pos:end:end]
		clear(packet[:geneveHeadroom])
		copy(packet[geneveHeadroom:], buf)
		packets[i] = packet
		pos = end
	}
	err := b.Bind.Send(packets, ep, geneveHeadroom)
	clear(packets)
	if cap(batch.data) <= 256<<10 && cap(batch.packets) <= 256 {
		b.batches.Put(batch)
	}
	return err
}
