//go:build darwin

package textual

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Termios ioctl requests used by LinuxDriver on macOS.
const (
	driverTermiosGetRequest = syscall.TIOCGETA
	driverTermiosSetRequest = syscall.TIOCSETA
)

// driverFlushInput discards pending terminal input. macOS implements
// tcflush(fd, TCIFLUSH) as TIOCFLUSH with the FREAD flag.
func driverFlushInput(fd int) {
	flags := int32(syscall.TCIFLUSH)
	_, _, _ = syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(fd),
		uintptr(syscall.TIOCFLUSH),
		uintptr(unsafe.Pointer(&flags)),
	)
}

// driverFDSet adds fd to the descriptor set. macOS FdSet uses 32-bit words
// on both amd64 and arm64.
func driverFDSet(set *syscall.FdSet, fd int) {
	if set == nil || fd < 0 {
		return
	}
	word := fd / 32
	if word >= len(set.Bits) {
		return
	}
	set.Bits[word] |= int32(1) << uint(fd%32)
}

// driverFDIsSet reports whether fd is set in the descriptor set.
func driverFDIsSet(set *syscall.FdSet, fd int) bool {
	if set == nil || fd < 0 {
		return false
	}
	word := fd / 32
	if word >= len(set.Bits) {
		return false
	}
	return set.Bits[word]&(int32(1)<<uint(fd%32)) != 0
}

// driverSelectRead waits until fd is readable or timeout elapses.
func driverSelectRead(fd int, timeout *syscall.Timeval) (bool, error) {
	var readfds syscall.FdSet
	driverFDSet(&readfds, fd)
	if err := syscall.Select(fd+1, &readfds, nil, nil, timeout); err != nil {
		return false, fmt.Errorf("select: %w", err)
	}
	return driverFDIsSet(&readfds, fd), nil
}
