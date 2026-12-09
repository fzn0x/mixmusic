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

// listening is a local app that takes connections, and its port.
func listening(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback to listen on: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { conn.Close() })
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// connectCommand installs a plugin whose command "try" connects to port
// and tells how that went.
func (h *testHost) connectCommand(id string, port int) {
	h.install(id, manifest(id), map[string]string{"index.js": fmt.Sprintf(`
let n = 0;
export default function activate(api) {
  api.commands.register({ id: "try", title: "Try", run: async () => {
    const at = ++n;
    try { (await api.net.connect("localhost", %d)).close(); api.ui.toast(at + " connected") }
    catch (e) { api.ui.toast(at + " failed: " + e.message) }
  } });
}`, port)})
	h.enable(id)
	h.wait("the command", func() bool { return len(h.Commands()) == 1 })
}

// try runs the plugin's command for the nth time, and waits for how it went.
func (h *testHost) try(n int, outcome string) {
	h.t.Helper()
	h.Commands()[0].Run()
	h.wait("try "+fmt.Sprint(n), func() bool { return h.ui.said(fmt.Sprintf("%d %s", n, outcome)) })
}

func (u *testUI) askedList() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.asked...)
}

// TestPortAsked asks once the first time a plugin connects to a port, and
// keeps the answer allowed.
func TestPortAsked(t *testing.T) {
	port := listening(t)
	h := newTestHost(t)
	h.connectCommand("lights", port)
	h.try(1, "connected")
	h.try(2, "connected")
	if asked := h.ui.askedList(); len(asked) != 1 || asked[0] != fmt.Sprintf("lights:%d", port) {
		t.Errorf("asked %q, want once", asked)
	}
	if allowed, answered := h.a.Services().Addons.PluginPort("lights", port); !allowed || !answered {
		t.Errorf("kept allowed %v, answered %v", allowed, answered)
	}
}

// TestPortRefused fails at once for a plugin the user refused, and doesn't
// ask again, until the user clears the answer in Settings.
func TestPortRefused(t *testing.T) {
	port := listening(t)
	h := newTestHost(t)
	h.ui.allowPorts = false
	h.connectCommand("lights", port)
	h.try(1, "failed: not allowed")
	// The user would allow it now, but isn't asked.
	h.ui.mu.Lock()
	h.ui.allowPorts = true
	h.ui.mu.Unlock()
	h.try(2, "failed: not allowed")
	if asked := h.ui.askedList(); len(asked) != 1 {
		t.Errorf("asked %q, want once", asked)
	}
	if allowed, answered := h.a.Services().Addons.PluginPort("lights", port); allowed || !answered {
		t.Errorf("kept allowed %v, answered %v", allowed, answered)
	}
	// Settings takes the answer back: the plugin is asked again.
	if err := h.a.Services().Addons.ForgetPluginPort("lights", port); err != nil {
		t.Fatal(err)
	}
	h.try(3, "connected")
	if asked := h.ui.askedList(); len(asked) != 2 {
		t.Errorf("asked %q, want twice", asked)
	}
}

// TestPortPerPort asks for each port, and of each plugin, on its own.
func TestPortPerPort(t *testing.T) {
	one, two := listening(t), listening(t)
	h := newTestHost(t)
	h.connectCommand("lights", one)
	h.try(1, "connected")
	h.install("other", manifest("other"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  await api.net.connect("127.0.0.1", %d); await api.net.connect("127.0.0.1", %d); api.ui.toast("other connected");
}`, one, two)})
	h.enable("lights", "other")
	h.wait("the other plugin", func() bool { return h.ui.said("other connected") })
	if asked := h.ui.askedList(); len(asked) != 3 {
		t.Errorf("asked %q, want one question for each plugin and port", asked)
	}
}

// TestPortForgottenOnUninstall forgets the answers of a plugin removed.
func TestPortForgottenOnUninstall(t *testing.T) {
	port := listening(t)
	h := newTestHost(t)
	h.connectCommand("lights", port)
	h.try(1, "connected")
	h.enable()
	if _, err := h.a.Services().Addons.Uninstall("plugin", "lights"); err != nil {
		t.Fatal(err)
	}
	if _, answered := h.a.Services().Addons.PluginPort("lights", port); answered {
		t.Error("the answer stayed after the plugin was removed")
	}
}

// TestPortNoWindow allows nothing, and keeps nothing, where no window can ask.
func TestPortNoWindow(t *testing.T) {
	port := listening(t)
	h := newTestHost(t)
	h.SetUI(nil)
	h.install("lights", manifest("lights"), map[string]string{"index.js": fmt.Sprintf(`
export default async function activate(api) {
  try { await api.net.connect("localhost", %d) } catch (e) { console.log("failed: " + e.message) }
}`, port)})
	h.enable("lights")
	time.Sleep(200 * time.Millisecond)
	if _, answered := h.a.Services().Addons.PluginPort("lights", port); answered {
		t.Error("kept an answer nobody gave")
	}
}
