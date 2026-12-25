//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The real Trash: the file leaves its folder and turns up in a Trash, whole.
func TestMoveToTrashPutsTheFileInTheTrash(t *testing.T) {
	file := filepath.Join(tempDir(t), "music-library-organizer-test-"+t.Name()+".mp3")
	writeFile(t, file, "not really music")

	where, err := trashTo(file)
	if err != nil {
		t.Fatal(err)
	}
	// The test's own file does not stay behind in the user's Trash.
	t.Cleanup(func() {
		if where != "" {
			os.Remove(where)
		}
	})

	if exists(file) {
		t.Error("the file is still in its folder")
	}
	if !strings.Contains(where, "/.Trash") {
		t.Errorf("the file went to %q, which is not a Trash", where)
	}
	// Reading the Trash takes a permission a test run may not have, so a
	// refusal is not a failure; contents that differ are.
	data, err := os.ReadFile(where)
	if err == nil && string(data) != "not really music" {
		t.Errorf("the file in the Trash holds %q", data)
	}
	t.Logf("now at %s (read back: %v)", where, err == nil)
}

func TestMoveToTrashSaysWhyItCouldNot(t *testing.T) {
	err := moveToTrash(filepath.Join(tempDir(t), "never-was.mp3"))
	if err == nil || strings.TrimSpace(err.Error()) == "" {
		t.Errorf("trashing a file that is not there gave %v, want a reason", err)
	}
}
