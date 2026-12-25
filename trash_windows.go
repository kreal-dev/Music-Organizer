//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

// What the system calls the place deleted files go to.
const trashName = "the Recycle Bin"

const (
	foDelete          = 0x0003
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040 // to the Recycle Bin rather than gone for good
	fofNoErrorUI      = 0x0400
)

// shFileOp is SHFILEOPSTRUCTW as 64-bit Windows lays it out, which is the
// only Windows this is built for.
type shFileOp struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

var shFileOperation = syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW")

// moveToTrash puts a file in the Recycle Bin, from where it can be restored.
// The shell is asked to do it quietly: the application has already asked.
func moveToTrash(path string) error {
	full, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	from, err := syscall.UTF16FromString(full)
	if err != nil {
		return err
	}
	// The shell takes a list of names, ended by an empty one.
	from = append(from, 0)

	op := shFileOp{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	code, _, _ := shFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if code != 0 {
		// These are the shell's own codes, which only partly agree with the
		// system's, so the number is given as it is.
		return fmt.Errorf("the Recycle Bin did not take it (code 0x%X)", code)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("moving it to the Recycle Bin was stopped")
	}
	return nil
}
