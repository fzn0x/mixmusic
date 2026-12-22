package usbfs

import (
	"errors"
	"fmt"
	"strconv"
)

// Errno is an error number of Linux, as an ioctl of usbfs returns it, or
// as the kernel writes it, negated, in a URB's status or a packet's:
// asm-generic's numbers, which arm, arm64 and x86 take. It is a type of
// its own, not syscall.Errno, so that the transport reads the same
// numbers on every system its tests run on, Windows' included.
type Errno int

// The numbers usbfs gives, and what a host controller writes in a URB's
// status (Documentation/driver-api/usb/error-codes.rst).
const (
	ENOENT     Errno = 2
	EINTR      Errno = 4
	EIO        Errno = 5
	EBADF      Errno = 9
	EAGAIN     Errno = 11
	ENOMEM     Errno = 12
	EFAULT     Errno = 14
	EBUSY      Errno = 16
	EXDEV      Errno = 18
	ENODEV     Errno = 19
	EINVAL     Errno = 22
	ENOTTY     Errno = 25
	ENOSPC     Errno = 28
	EPIPE      Errno = 32
	ENOSR      Errno = 63
	ECOMM      Errno = 70
	EPROTO     Errno = 71
	EOVERFLOW  Errno = 75
	EILSEQ     Errno = 84
	ECONNRESET Errno = 104
	ESHUTDOWN  Errno = 108
	ETIMEDOUT  Errno = 110
	EREMOTEIO  Errno = 121
)

var errnoNames = map[Errno]string{
	ENOENT: "ENOENT", EINTR: "EINTR", EIO: "EIO", EBADF: "EBADF", EAGAIN: "EAGAIN", ENOMEM: "ENOMEM",
	EFAULT: "EFAULT", EBUSY: "EBUSY", EXDEV: "EXDEV", ENODEV: "ENODEV", EINVAL: "EINVAL",
	ENOTTY: "ENOTTY", ENOSPC: "ENOSPC", EPIPE: "EPIPE", ENOSR: "ENOSR", ECOMM: "ECOMM",
	EPROTO: "EPROTO", EOVERFLOW: "EOVERFLOW", EILSEQ: "EILSEQ", ECONNRESET: "ECONNRESET",
	ESHUTDOWN: "ESHUTDOWN", ETIMEDOUT: "ETIMEDOUT", EREMOTEIO: "EREMOTEIO",
}

// Error returns e's name, as Linux's headers have it, or its number.
func (e Errno) Error() string {
	if n, ok := errnoNames[e]; ok {
		return n
	}
	return "errno " + strconv.Itoa(int(e))
}

var (
	// ErrGone is the error of a device that is no longer there: usbfs
	// answers ENODEV once it is unplugged, and a URB it had ends with
	// ESHUTDOWN.
	ErrGone = errors.New("usbfs: device gone")
	// ErrDiscarded is a Transfer's Err once Discard or Close took it
	// back before it went, or SetInterface or Release did, as usbfs
	// kills the URBs of an interface they change: the URB's status is
	// ENOENT, or ECONNRESET.
	ErrDiscarded = errors.New("usbfs: transfer discarded")
	// ErrClosed is the error of a call once Close has begun.
	ErrClosed = errors.New("usbfs: device closed")
	// ErrIdle is Reap's error when no transfer is in flight, which it
	// would wait for for ever.
	ErrIdle = errors.New("usbfs: no transfer in flight")
	// ErrBusy is Reap's error when another goroutine reaps already:
	// usbfs hands each URB back once, to one of them.
	ErrBusy = errors.New("usbfs: another goroutine reaps")
	// ErrFull is Submit's error when each of the Device's URBs is in
	// flight.
	ErrFull = errors.New("usbfs: every URB in flight")
)

// fail returns the error of an ioctl, op, that returned e: one that
// wraps ErrGone too for a device that is gone.
func fail(op string, e Errno) error {
	if e == ENODEV || e == ESHUTDOWN {
		return fmt.Errorf("%w: %s: %w", ErrGone, op, e)
	}
	return fmt.Errorf("usbfs: %s: %w", op, e)
}

// statusError returns the error of a URB whose status the kernel wrote:
// nil for one that went, ErrDiscarded for one killed or unlinked,
// ErrGone for one whose device went, or the Errno.
func statusError(status int32) error {
	switch e := Errno(-status); e {
	case 0:
		return nil
	case ENOENT, ECONNRESET:
		return ErrDiscarded
	case ENODEV, ESHUTDOWN:
		return ErrGone
	default:
		return e
	}
}
