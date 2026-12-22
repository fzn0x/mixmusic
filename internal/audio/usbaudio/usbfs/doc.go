// Package usbfs is the transport of MixMusic's own driver of USB audio
// devices (#1209): Linux's usbfs, the ioctls on a USB device's file
// descriptor that send isochronous URBs and control transfers, in plain
// Go, without cgo. Android has no isochronous transfers in Java, so on
// Android Kotlin opens the DAC, claims its audio interfaces and hands
// over the descriptor (UsbDeviceConnection.getFileDescriptor), which Open
// takes; the stream that plays through it comes in a later pull request.
//
// The kernel holds the address of a URB from SUBMITURB until REAPURB,
// and writes the URB's results there when it is reaped, long after the
// call that gave it. So a Device keeps its URBs, their packet
// descriptors and their data in memory of its own, mapped with mmap, off
// Go's heap, where the garbage collector never moves or frees them.
// Callers never see that memory: Submit copies a Transfer's packets into
// a URB, and Reap copies the URB's results back out. A Transfer is plain
// Go memory, and Close unmaps the URBs only once each is back, so the
// kernel never writes to memory that is gone or used for something else.
//
// The structures and ioctl numbers are those of Linux's UAPI header,
// include/uapi/linux/usbdevice_fs.h, whose syscall note lets any program
// use them, on arm64, 32-bit arm and amd64, the ABIs MixMusic builds for
// Android. How usbfs treats them is from drivers/usb/core/devio.c, read
// and not copied. Other systems and architectures build without the
// transport, where Open returns an error wrapping errors.ErrUnsupported;
// its logic runs under go test on every system, over a fake of the
// ioctls.
package usbfs
