//go:build with_tailscale

package device

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/sagernet/wireguard-go/conn"
)

type plainTestBind struct{ conn.Bind }

type magicTestBind struct {
	*plainTestBind
	send func([][]byte, conn.Endpoint, int) error
}

func (m *magicTestBind) Bind() conn.Bind { return m }
func (*magicTestBind) ReSTUN(string)     {}
func (m *magicTestBind) Send(bufs [][]byte, ep conn.Endpoint, offset int) error {
	return m.send(bufs, ep, offset)
}

func TestTailscaleBindHeadroom(t *testing.T) {
	plain := new(plainTestBind)
	if lxTransportBind(plain) != plain {
		t.Fatal("regular bind was wrapped")
	}
	sentinel := errors.New("test send error")
	orig := [][]byte{{1, 2, 3}, {4, 5}}
	magic := &magicTestBind{plainTestBind: plain}
	calls := 0
	magic.send = func(batch [][]byte, ep conn.Endpoint, offset int) error {
		calls++
		if offset != 8 || len(batch) != len(orig) {
			t.Fatalf("offset=%d batch=%d", offset, len(batch))
		}
		for i, packet := range batch {
			if len(packet) != offset+len(orig[i]) || cap(packet) != len(packet) ||
				!bytes.Equal(packet[:offset], make([]byte, offset)) || !bytes.Equal(packet[offset:], orig[i]) {
				t.Fatalf("wrong datagram %d", i)
			}
			packet[0] = 99
			packet[offset] = 99
		}
		return sentinel
	}
	bind := lxTransportBind(magic)
	for range 3 {
		if err := bind.Send(orig, nil, 0); !errors.Is(err, sentinel) {
			t.Fatal("send error lost")
		}
		if orig[0][0] != 1 || orig[1][0] != 4 {
			t.Fatal("input overwritten")
		}
	}
	if calls != 3 {
		t.Fatal("unexpected send count")
	}
	ready := [][]byte{make([]byte, 16)}
	magic.send = func(batch [][]byte, ep conn.Endpoint, offset int) error {
		if offset != 8 || &batch[0][0] != &ready[0][0] {
			t.Fatal("double reservation")
		}
		return nil
	}
	if err := bind.Send(ready, nil, 8); err != nil {
		t.Fatal(err)
	}
}

func TestTailscaleBindConcurrentBatches(t *testing.T) {
	magic := &magicTestBind{plainTestBind: new(plainTestBind)}
	magic.send = func(batch [][]byte, ep conn.Endpoint, offset int) error {
		if len(batch) != 2 || offset != 8 || !bytes.Equal(batch[0], batch[1]) || batch[1][0] != 0 {
			return fmt.Errorf("wrong batch or prefix")
		}
		batch[0][0] = 0xff
		return nil
	}
	bind := lxTransportBind(magic)
	var wg sync.WaitGroup
	for i := 1; i <= 12; i++ {
		wg.Go(func() {
			for n := 1; n <= 100; n++ {
				p := bytes.Repeat([]byte{byte(i)}, i*n)
				if err := bind.Send([][]byte{p, p}, nil, 0); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}
