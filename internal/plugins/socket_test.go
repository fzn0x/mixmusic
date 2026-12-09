package plugins

import (
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

// TestSocket has a plugin talk to an app of this computer, which echoes
// what it gets in capitals, and refuses every address that isn't this
// computer's.
func TestSocket(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback to listen on: %v", err)
	}
	defer ln.Close()
	gone := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 4)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		conn.Write([]byte{buf[0] - 32, buf[1] - 32, buf[2] - 32, buf[3] - 32})
		// The plugin stopping closes its end.
		io.Copy(io.Discard, conn)
		close(gone)
	}()
	port := ln.Addr().(*net.TCPAddr).Port

	h := newTestHost(t)
	h.install("sock", manifest("sock"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  for (const host of ["192.0.2.1", "example.com", "0.0.0.0"]) {
    try { await api.net.connect(host, %[1]d) } catch (e) { api.ui.toast("refused " + host) }
  }
  try { await api.net.connect("localhost", 0) } catch (e) { api.ui.toast("refused port 0") }
  const socket = await api.net.connect("localhost", %[1]d);
  await socket.write(new Uint8Array([100, 101, 102, 103]));
  const back = await socket.read(4);
  api.ui.toast("echo " + String.fromCharCode(...back) + " " + (back instanceof Uint8Array));
  try { await socket.read(4) } catch (e) { api.ui.toast("read " + e.message) }
}`, port)})
	h.enable("sock")
	for _, host := range []string{"192.0.2.1", "example.com", "0.0.0.0", "port 0"} {
		h.wait("the refusal of "+host, func() bool { return h.ui.said("refused " + host) })
	}
	h.wait("the echo", func() bool { return h.ui.said("echo DEFG true") })
	// The server has nothing more to say: the read waits, until the plugin
	// stops and its socket closes.
	h.enable()
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the socket stayed open after the plugin stopped")
	}
}

// TestSocketLimit keeps a plugin to its sockets.
func TestSocketLimit(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback to listen on: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
		}
	}()
	h := newTestHost(t)
	h.install("many", manifest("many"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  const open = [];
  try { for (let i = 0; i < 20; i++) open.push(await api.net.connect("127.0.0.1", %d)) } catch (e) { api.ui.toast("stopped at " + open.length + ": " + e.message) }
  open[0].close();
  await api.net.connect("127.0.0.1", %d);
  api.ui.toast("a place came free");
}`, ln.Addr().(*net.TCPAddr).Port, ln.Addr().(*net.TCPAddr).Port)})
	h.enable("many")
	h.wait("the limit", func() bool { return h.ui.said("stopped at 8: a plugin keeps 8 sockets open at most") })
	h.wait("a free place", func() bool { return h.ui.said("a place came free") })
}
