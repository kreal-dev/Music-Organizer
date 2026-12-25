//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <stdlib.h>

// trashFile moves a file to the Trash. It returns NULL when that worked and
// the reason otherwise; where the file ended up is written to *where. Both
// strings are the caller's to free.
static char *trashFile(const char *path, char **where) {
	@autoreleasepool {
		NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSURL *moved = nil;
		NSError *error = nil;
		if ([[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:&moved error:&error]) {
			if (moved != nil) {
				*where = strdup([[moved path] fileSystemRepresentation]);
			}
			return NULL;
		}
		NSString *reason = [error localizedDescription] ?: @"the file could not be moved to the Trash";
		return strdup([reason UTF8String]);
	}
}
*/
import "C"

import (
	"errors"
	"unsafe"
)

// What the system calls the place deleted files go to.
const trashName = "the Trash"

// moveToTrash puts a file in the Trash, from where it can be taken back. It
// asks the system to, the way Finder does, so no permission is needed and a
// file on another volume goes to that volume's own Trash.
func moveToTrash(path string) error {
	_, err := trashTo(path)
	return err
}

// trashTo is moveToTrash that also says where the file is now.
func trashTo(path string) (string, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))

	var where *C.char
	if reason := C.trashFile(cPath, &where); reason != nil {
		defer C.free(unsafe.Pointer(reason))
		return "", errors.New(C.GoString(reason))
	}
	if where == nil {
		return "", nil
	}
	defer C.free(unsafe.Pointer(where))
	return C.GoString(where), nil
}
