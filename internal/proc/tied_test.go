package proc

import (
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestMain runs the test program as another, as MIXMUSIC_PROC_TEST says: one
// that ties a third to itself and waits to be killed, or that third, which
// waits for longer than any test.
func TestMain(m *testing.M) {
	switch os.Getenv("MIXMUSIC_PROC_TEST") {
	case "":
		os.Exit(m.Run())
	case "owner":
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "MIXMUSIC_PROC_TEST=tied")
		cmd.Stdout = os.Stdout
		if _, err := Tied(cmd); err != nil {
			os.Stdout.WriteString(err.Error() + "\n")
			os.Exit(1)
		}
		time.Sleep(time.Minute)
	case "tied":
		os.Stdout.WriteString("runs\n")
		time.Sleep(time.Minute)
	}
}

// TestTiedEndsWithItsOwner kills a program that tied another to itself: the
// other ends too, though nothing asked it.
func TestTiedEndsWithItsOwner(t *testing.T) {
	t.Setenv("MIXMUSIC_PROC_TEST", "owner")
	owner := exec.Command(os.Args[0])
	out, err := owner.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	said := make([]byte, len("runs\n"))
	if _, err := io.ReadFull(out, said); err != nil || string(said) != "runs\n" {
		rest, _ := io.ReadAll(out)
		t.Fatalf("the tied program doesn't run: %q %v", string(said)+string(rest), err)
	}
	ended := make(chan struct{})
	go func() {
		// Both write to it: it ends once neither runs.
		_, _ = io.Copy(io.Discard, out)
		close(ended)
	}()
	select {
	case <-ended:
		t.Fatal("the programs ended by themselves")
	case <-time.After(200 * time.Millisecond):
	}
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Error("the tied program goes on without its owner")
	}
	_ = owner.Wait()
}

// TestEnd ends a tied program, which Tied's channel tells.
func TestEnd(t *testing.T) {
	cmd := Command(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), "MIXMUSIC_PROC_TEST=tied")
	said, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	done, err := Tied(cmd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(said, make([]byte, len("runs\n"))); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		if err := <-done; err == nil {
			t.Error("a program ended by force tells no error")
		}
		close(ended)
	}()
	start := time.Now()
	End(cmd.Process, 10*time.Second, ended)
	if took := time.Since(start); took > 9*time.Second {
		t.Errorf("it took %s to end", took)
	}
}

// TestTiedMissing tells that there is no program to start.
func TestTiedMissing(t *testing.T) {
	if _, err := Tied(exec.Command(strings.Repeat("x", 20))); err == nil {
		t.Error("a program that isn't there starts")
	}
}
