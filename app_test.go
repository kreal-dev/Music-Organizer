package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"musiclibraryorganizer/internal/library"
)

// recorder stands in for the window: it takes the events the application
// sends and keeps them, so a job that reports through events can run in a test.
type recorder struct {
	mu     sync.Mutex
	events []emitted
}

type emitted struct {
	name string
	data []interface{}
}

func (r *recorder) Emit(name string, data ...interface{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, emitted{name, data})
}

func (r *recorder) named(name string) (found []emitted) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, event := range r.events {
		if event.name == name {
			found = append(found, event)
		}
	}
	return found
}

// testApp is an application with a window that only listens.
func testApp(t *testing.T) (*App, *recorder) {
	t.Helper()
	events := &recorder{}
	return &App{ctx: context.Background(), heard: events.Emit}, events
}

// tempDir is a temporary folder by its real name: on a Mac the one handed
// out lies behind a symlink, and paths are compared as written.
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// A file the Trash takes is gone, one it refuses is reported with the reason,
// and one that is no longer there counts as gone without the Trash being asked.
func TestTrashFilesSaysWhatWentAndWhatDidNot(t *testing.T) {
	dir := tempDir(t)
	fine, stuck, absent := filepath.Join(dir, "fine.mp3"), filepath.Join(dir, "stuck.mp3"), filepath.Join(dir, "absent.mp3")
	writeFile(t, fine, "x")
	writeFile(t, stuck, "x")

	var asked []string
	gone, failed := trashFiles([]string{fine, stuck, absent}, func(path string) error {
		asked = append(asked, path)
		if path == stuck {
			return errors.New("the file is in use")
		}
		return nil
	})

	if want := []string{fine, absent}; !reflect.DeepEqual(gone, want) {
		t.Errorf("gone = %v, want %v", gone, want)
	}
	if want := []DeleteFailure{{Path: stuck, Reason: "the file is in use"}}; !reflect.DeepEqual(failed, want) {
		t.Errorf("failed = %v, want %v", failed, want)
	}
	if want := []string{fine, stuck}; !reflect.DeepEqual(asked, want) {
		t.Errorf("the Trash was asked about %v, want %v", asked, want)
	}
}

func TestStillThereListsWhatThePhoneKept(t *testing.T) {
	failed := stillThere([]string{"/a", "/b", "/c"}, []string{"/b"}, "it is still on the phone")
	want := []DeleteFailure{{"/a", "it is still on the phone"}, {"/c", "it is still on the phone"}}
	if !reflect.DeepEqual(failed, want) {
		t.Errorf("failed = %v, want %v", failed, want)
	}
	if left := stillThere([]string{"/a"}, []string{"/a"}, "x"); len(left) != 0 {
		t.Errorf("nothing was left, got %v", left)
	}
}

// Only files the scan could not read go, they go to the Trash and not for
// good, and a file the Trash refuses comes back with the reason and stays in
// the list of unreadable files.
func TestDeleteUnreadable(t *testing.T) {
	dir := tempDir(t)
	broken, locked, healthy := filepath.Join(dir, "broken.mp3"), filepath.Join(dir, "locked.mp3"), filepath.Join(dir, "healthy.mp3")
	for _, path := range []string{broken, locked, healthy} {
		writeFile(t, path, "x")
	}

	app, _ := testApp(t)
	app.lib = &library.Library{Root: dir, Errors: []library.Failure{
		{Path: broken, Reason: "no audio"},
		{Path: locked, Reason: "no audio"},
	}}
	var confirmed, trashed []string
	app.confirm = func(paths []string, onPhone bool) bool {
		if onPhone {
			t.Error("asked about a phone for a library on this computer")
		}
		confirmed = paths
		return true
	}
	app.trash = func(path string) error {
		if path == locked {
			return errors.New("permission denied")
		}
		trashed = append(trashed, path)
		return nil
	}

	result, err := app.DeleteUnreadable([]string{broken, locked, healthy})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{broken, locked}; !reflect.DeepEqual(confirmed, want) {
		t.Errorf("confirmation listed %v, want %v", confirmed, want)
	}
	if want := []string{broken}; !reflect.DeepEqual(trashed, want) || !reflect.DeepEqual(result.Gone, want) {
		t.Errorf("trashed %v and reported %v gone, want %v", trashed, result.Gone, want)
	}
	if want := []DeleteFailure{{Path: locked, Reason: "permission denied"}}; !reflect.DeepEqual(result.Failed, want) {
		t.Errorf("failed = %v, want %v", result.Failed, want)
	}
	if want := []library.Failure{{Path: locked, Reason: "no audio"}}; !reflect.DeepEqual(app.lib.Errors, want) {
		t.Errorf("still listed as unreadable: %v, want %v", app.lib.Errors, want)
	}
	// Nothing here removes a file by itself: that is the Trash's to do.
	for _, path := range []string{broken, locked, healthy} {
		if !exists(path) {
			t.Errorf("%s was removed outright", filepath.Base(path))
		}
	}
}

func TestDeleteUnreadableDoesNothingWhenTheAnswerIsNo(t *testing.T) {
	dir := tempDir(t)
	broken := filepath.Join(dir, "broken.mp3")
	writeFile(t, broken, "x")

	app, _ := testApp(t)
	app.lib = &library.Library{Root: dir, Errors: []library.Failure{{Path: broken, Reason: "no audio"}}}
	app.confirm = func([]string, bool) bool { return false }
	app.trash = func(path string) error {
		t.Errorf("%s went to the Trash after a no", path)
		return nil
	}

	result, err := app.DeleteUnreadable([]string{broken})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Cancelled || len(result.Gone) != 0 || len(result.Failed) != 0 {
		t.Errorf("result = %+v, want only cancelled", result)
	}
	if len(app.lib.Errors) != 1 {
		t.Errorf("the file left the list of unreadable files: %v", app.lib.Errors)
	}
}

// A path the scan read without trouble is not deleted whatever is asked, and
// without anything to delete nobody is asked anything.
func TestDeleteUnreadableLeavesReadableFilesAlone(t *testing.T) {
	dir := tempDir(t)
	healthy := filepath.Join(dir, "healthy.mp3")
	writeFile(t, healthy, "x")

	app, _ := testApp(t)
	app.lib = &library.Library{Root: dir}
	app.confirm = func([]string, bool) bool {
		t.Error("asked to confirm deleting nothing")
		return true
	}
	app.trash = func(path string) error {
		t.Errorf("%s went to the Trash", path)
		return nil
	}

	result, err := app.DeleteUnreadable([]string{healthy})
	if err != nil {
		t.Fatal(err)
	}
	if result.Gone == nil || result.Failed == nil || len(result.Gone)+len(result.Failed) != 0 {
		t.Errorf("result = %+v, want empty lists", result)
	}

	if _, err := (&App{}).DeleteUnreadable([]string{healthy}); err == nil {
		t.Error("deleting without a scanned library gave no error")
	}
}
