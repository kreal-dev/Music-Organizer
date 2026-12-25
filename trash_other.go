//go:build !windows && !darwin

package main

import (
	"errors"
	"os/exec"
	"strings"
)

// What the system calls the place deleted files go to.
const trashName = "the trash"

// moveToTrash hands the file to the desktop's trash through gio, which is
// what the file managers use. Without it nothing is deleted: a file removed
// for good is not what was promised.
func moveToTrash(path string) error {
	gio, err := exec.LookPath("gio")
	if err != nil {
		return errors.New("this system has no trash to move it to (gio is not installed)")
	}
	if out, err := exec.Command(gio, "trash", "--", path).CombinedOutput(); err != nil {
		if reason := strings.TrimSpace(string(out)); reason != "" {
			return errors.New(reason)
		}
		return err
	}
	return nil
}
