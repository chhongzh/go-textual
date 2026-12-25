//go:build linux

package textual

import (
	"fmt"
	"syscall"
	"unsafe"
)

// linuxTCFLSH is the ioctl request that flushes the terminal input/output
// buffers (TCFLSH in <asm-generic/ioctls.h>). The syscall package may not
// export it on every architecture, so it is defined here.
const linuxTCFLSH = 0x540B

// linuxTCIFLUSH is the argument to TCFLSH that flushes pending input.
const linuxTCIFLUSH = 0

// Termios ioctl requests used by LinuxDriver on Linux.
const (
	driverTermiosGetRequest = syscall.TCGETS
	driverTermiosSetRequest = syscall.TCSETS
)

// driverFlushInput discards pending terminal input.
func driverFlushInput(fd int) {
	_, _, _ = syscall.Syscall(
		syscall.SYS_IOCTL,
		uintptr(fd),
		uintptr(linuxTCFLSH),
		uintptr(linuxTCIFLUSH),
	)
}

// driverFDSetWords exposes the descriptor set words as uintptr values.
// syscall.FdSet stores its bits in an array whose element width matches
// uintptr on every Linux architecture (int32 on 32-bit, int64 on 64-bit).
func driverFDSetWords(set *syscall.FdSet) []uintptr {
	if set == nil {
		return nil
	}
	const wordSize = int(unsafe.Sizeof(uintptr(0)))
	return unsafe.Slice(
		(*uintptr)(unsafe.Pointer(&set.Bits[0])),
		int(unsafe.Sizeof(set.Bits))/wordSize,
	)
}

// driverFDSet adds fd to the descriptor set.
func driverFDSet(set *syscall.FdSet, fd int) {
	if fd < 0 {
		return
	}
	words := driverFDSetWords(set)
	wordBits := int(unsafe.Sizeof(uintptr(0)) * 8)
	word := fd / wordBits
	if word >= len(words) {
		return
	}
	words[word] |= uintptr(1) << uint(fd%wordBits)
}

// driverFDIsSet reports whether fd is set in the descriptor set.
func driverFDIsSet(set *syscall.FdSet, fd int) bool {
	if fd < 0 {
		return false
	}
	words := driverFDSetWords(set)
	wordBits := int(unsafe.Sizeof(uintptr(0)) * 8)
	word := fd / wordBits
	if word >= len(words) {
		return false
	}
	return words[word]&(uintptr(1)<<uint(fd%wordBits)) != 0
}

// driverSelectRead waits until fd is readable or timeout elapses.
func driverSelectRead(fd int, timeout *syscall.Timeval) (bool, error) {
	var readfds syscall.FdSet
	driverFDSet(&readfds, fd)
	n, err := syscall.Select(fd+1, &readfds, nil, nil, timeout)
	if err != nil {
		return false, fmt.Errorf("select: %w", err)
	}
	return n > 0 && driverFDIsSet(&readfds, fd), nil
}
