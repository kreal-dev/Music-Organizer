package main

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"musiclibraryorganizer/internal/library"
	"musiclibraryorganizer/internal/playlist"
)

// names lists what is in a folder.
func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	sort.Strings(found)
	return found
}

func TestBackupName(t *testing.T) {
	for n, want := range map[int]string{1: "Mix.m3u.bak", 2: "Mix.m3u.2.bak", 11: "Mix.m3u.11.bak"} {
		if got := backupName("Mix.m3u", n); got != want {
			t.Errorf("backupName(%d) = %q, want %q", n, got, want)
		}
		// A name a player or a scan would read is no place for a backup.
		if playlist.IsPlaylistName(want) || playlist.IsMediaName(want) {
			t.Errorf("%q reads as a playlist or as music", want)
		}
	}
}

func TestWriteKeepingOldWritesANewFile(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "Mix.m3u")
	if err := writeKeepingOld(file, []byte("one"), true); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, file); got != "one" {
		t.Errorf("file holds %q", got)
	}
	if got, want := names(t, dir), []string{"Mix.m3u"}; !reflect.DeepEqual(got, want) {
		t.Errorf("folder holds %v, want %v", got, want)
	}
}

// The point of the backup: saving a second time must not cost the playlist
// the user started with.
func TestWriteKeepingOldNeverWritesOverABackup(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "Mix.m3u")
	writeFile(t, file, "original")

	for _, next := range []string{"second", "third", "fourth"} {
		if err := writeKeepingOld(file, []byte(next), true); err != nil {
			t.Fatal(err)
		}
	}

	want := map[string]string{
		"Mix.m3u":       "fourth",
		"Mix.m3u.bak":   "original",
		"Mix.m3u.2.bak": "second",
		"Mix.m3u.3.bak": "third",
	}
	if got := names(t, dir); len(got) != len(want) {
		t.Errorf("folder holds %v", got)
	}
	for name, content := range want {
		if got := readFile(t, filepath.Join(dir, name)); got != content {
			t.Errorf("%s holds %q, want %q", name, got, content)
		}
	}
}

func TestWriteKeepingOldLeavesTheSameFileAlone(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "Mix.m3u")
	writeFile(t, file, "same")
	before, _ := os.Stat(file)

	if err := writeKeepingOld(file, []byte("same"), true); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(file)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("a playlist that did not change was written again")
	}
	if got, want := names(t, dir), []string{"Mix.m3u"}; !reflect.DeepEqual(got, want) {
		t.Errorf("folder holds %v, want %v", got, want)
	}
}

func TestWriteKeepingOldWithoutBackupKeepsNothing(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "Mix.m3u")
	writeFile(t, file, "old")
	writeFile(t, file+".bak", "from before")

	if err := writeKeepingOld(file, []byte("new"), false); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, file); got != "new" {
		t.Errorf("file holds %q", got)
	}
	if got := readFile(t, file+".bak"); got != "from before" {
		t.Errorf("an earlier backup was touched: %q", got)
	}
	if got, want := names(t, dir), []string{"Mix.m3u", "Mix.m3u.bak"}; !reflect.DeepEqual(got, want) {
		t.Errorf("folder holds %v, want %v", got, want)
	}
}

// Going back and forth between two versions does not pile copies up: a
// backup that already holds the old contents is enough.
func TestWriteKeepingOldDoesNotRepeatABackup(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "Mix.m3u")
	writeFile(t, file, "a")

	for _, next := range []string{"b", "a", "b", "a"} {
		if err := writeKeepingOld(file, []byte(next), true); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := names(t, dir), []string{"Mix.m3u", "Mix.m3u.2.bak", "Mix.m3u.bak"}; !reflect.DeepEqual(got, want) {
		t.Errorf("folder holds %v, want %v", got, want)
	}
	if a, b := readFile(t, file+".bak"), readFile(t, file+".2.bak"); a != "a" || b != "b" {
		t.Errorf("backups hold %q and %q", a, b)
	}
}

// When the old playlist cannot be kept, the new one is not written over it.
func TestWriteKeepingOldStopsWhenTheBackupFails(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes anywhere")
	}
	dir := tempDir(t)
	file := filepath.Join(dir, "Mix.m3u")
	writeFile(t, file, "old")
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if probe, err := os.Create(filepath.Join(dir, "probe")); err == nil {
		probe.Close()
		t.Skip("this system lets a read-only folder be written to")
	}

	err := writeKeepingOld(file, []byte("new"), true)
	if err == nil || !strings.Contains(err.Error(), "could not keep the old playlist") {
		t.Errorf("err = %v, want the backup's failure", err)
	}
	if got := readFile(t, file); got != "old" {
		t.Errorf("file holds %q after a failed backup", got)
	}
}

func TestSetAsideTakesTheNextFreeName(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "Old.m3u")

	for _, content := range []string{"first", "second", "third"} {
		writeFile(t, file, content)
		if err := setAside(file); err != nil {
			t.Fatal(err)
		}
		if exists(file) {
			t.Fatal("the playlist is still in place")
		}
	}
	for name, content := range map[string]string{"Old.m3u.bak": "first", "Old.m3u.2.bak": "second", "Old.m3u.3.bak": "third"} {
		if got := readFile(t, filepath.Join(dir, name)); got != content {
			t.Errorf("%s holds %q, want %q", name, got, content)
		}
	}
	if err := setAside(file); err == nil {
		t.Error("setting aside a playlist that is not there gave no error")
	}
}

// items is the one playlist a request asks to have saved.
func items(id, name string) (list []struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}) {
	return append(list, struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}{id, name})
}

// openLibrary builds a folder of "music" and an application that has it open.
func openLibrary(t *testing.T, tracks ...string) (*App, *recorder, string) {
	t.Helper()
	root := tempDir(t)
	for _, track := range tracks {
		writeFile(t, filepath.Join(root, filepath.FromSlash(track)), "audio")
	}
	app, events := testApp(t)
	app.lib = &library.Library{Root: filepath.ToSlash(root)}
	return app, events, root
}

// read hands the application a playlist as if the Playlists view had read
// it from file, and returns its id.
func read(t *testing.T, app *App, list playlist.Playlist, file string) string {
	t.Helper()
	items := app.keep(app.ctx, []playlist.Playlist{list}, "computer", file, -1)
	if len(items) != 1 {
		t.Fatalf("kept %d playlists", len(items))
	}
	return items[0].ID
}

func TestSavePlaylistsWritesBesideTheLibrary(t *testing.T) {
	app, events, root := openLibrary(t, "Artist/One.mp3", "Artist/Two.mp3")
	id := read(t, app, playlist.Playlist{Name: "Mix", Format: "M3U", Folder: filepath.ToSlash(root), Entries: []playlist.Entry{
		{Location: "Artist/One.mp3", Duration: -1},
		{Location: "Artist/Gone.mp3", Duration: -1},
		{Location: "Artist/Two.mp3", Duration: -1},
	}}, "")

	saved, err := app.SavePlaylists(PlaylistSave{
		Items:       items(id, "Mix"),
		Target:      playlist.Android,
		Destination: "library",
		Backup:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 {
		t.Fatalf("saved %d playlists", len(saved))
	}
	got := saved[0]
	file := filepath.Join(root, "Mix.m3u")
	if got.Error != "" || got.File != file || got.Entries != 3 || got.Found != 2 || got.Visible != -1 {
		t.Errorf("result = %+v", got)
	}
	if want := []string{"Artist/Gone.mp3"}; !reflect.DeepEqual(got.Missing, want) {
		t.Errorf("missing = %v, want %v", got.Missing, want)
	}

	text := readFile(t, file)
	if !strings.Contains(text, "Artist/One.mp3") || !strings.Contains(text, "Artist/Two.mp3") || strings.Contains(text, "Gone") {
		t.Errorf("the playlist holds:\n%s", text)
	}
	if exists(file + ".bak") {
		t.Error("a backup was made of a playlist that was not there before")
	}
	if len(events.named("playlists:saved")) != 1 {
		t.Errorf("the window heard of %d saved playlists", len(events.named("playlists:saved")))
	}
}

// Saved over twice with the backup on, the playlist that was there first is
// still there afterwards.
func TestSavePlaylistsKeepsTheFirstBackup(t *testing.T) {
	app, _, root := openLibrary(t, "One.mp3", "Two.mp3")
	file := filepath.Join(root, "Mix.m3u")
	writeFile(t, file, "the user's own playlist\n")

	save := func(entries ...string) {
		t.Helper()
		list := playlist.Playlist{Name: "Mix", Format: "M3U", Folder: filepath.ToSlash(root)}
		for _, entry := range entries {
			list.Entries = append(list.Entries, playlist.Entry{Location: entry, Duration: -1})
		}
		id := read(t, app, list, "")
		saved, err := app.SavePlaylists(PlaylistSave{
			Items: items(id, "Mix"), Target: playlist.Android, Destination: "library", Backup: true,
		})
		if err != nil || len(saved) != 1 || saved[0].Error != "" {
			t.Fatalf("saved = %+v, err = %v", saved, err)
		}
	}
	save("One.mp3")
	afterFirst := readFile(t, file)
	save("One.mp3", "Two.mp3")

	if got := readFile(t, file+".bak"); got != "the user's own playlist\n" {
		t.Errorf("the first backup now holds %q", got)
	}
	if got := readFile(t, file+".2.bak"); got != afterFirst {
		t.Errorf("the second backup holds %q, want what the first save wrote", got)
	}
	if got := readFile(t, file); !strings.Contains(got, "Two.mp3") {
		t.Errorf("the playlist holds:\n%s", got)
	}
}

func TestSavePlaylistsWritesNothingWhenNoTrackIsFound(t *testing.T) {
	app, _, root := openLibrary(t, "One.mp3")
	id := read(t, app, playlist.Playlist{Name: "Lost", Format: "M3U", Folder: filepath.ToSlash(root), Entries: []playlist.Entry{
		{Location: "Elsewhere/Nope.mp3", Duration: -1},
	}}, "")

	saved, err := app.SavePlaylists(PlaylistSave{
		Items: items(id, "Lost"), Target: playlist.Android, Destination: "library",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].Error == "" {
		t.Errorf("saved = %+v, want an error for the playlist", saved)
	}
	if exists(filepath.Join(root, "Lost.m3u")) {
		t.Error("an empty playlist was written")
	}
}

// Retiring an old playlist with the backup on sets it aside under a free
// name; without, it is removed. Either way the window is told.
func TestSavePlaylistsRetiresOldPlaylists(t *testing.T) {
	app, events, root := openLibrary(t, "One.mp3")
	kept, dropped := filepath.Join(root, "Kept.m3u"), filepath.Join(root, "Dropped.m3u")
	writeFile(t, kept, "One.mp3\n")
	writeFile(t, kept+".bak", "an earlier backup\n")
	writeFile(t, dropped, "One.mp3\n")
	list := playlist.Playlist{Format: "M3U", Folder: filepath.ToSlash(root), Entries: []playlist.Entry{{Location: "One.mp3", Duration: -1}}}
	list.Name = "Kept"
	keptID := read(t, app, list, kept)
	list.Name = "Dropped"
	droppedID := read(t, app, list, dropped)

	if _, err := app.SavePlaylists(PlaylistSave{Target: playlist.Android, Destination: "library", Retire: []string{keptID}, Backup: true}); err != nil {
		t.Fatal(err)
	}
	if exists(kept) {
		t.Error("the retired playlist is still in place")
	}
	if got := readFile(t, kept+".bak"); got != "an earlier backup\n" {
		t.Errorf("the earlier backup now holds %q", got)
	}
	if got := readFile(t, kept+".2.bak"); got != "One.mp3\n" {
		t.Errorf("the retired playlist was kept as %q", got)
	}

	if _, err := app.SavePlaylists(PlaylistSave{Target: playlist.Android, Destination: "library", Retire: []string{droppedID, "no such id"}}); err != nil {
		t.Fatal(err)
	}
	if exists(dropped) || exists(dropped+".bak") {
		t.Errorf("without a backup the folder holds %v", names(t, root))
	}

	told := events.named("playlists:saved")
	if len(told) != 2 {
		t.Fatalf("the window heard of %d retired playlists, want 2", len(told))
	}
	for _, event := range told {
		if result, ok := event.data[0].(PlaylistSaved); !ok || !result.Retired || result.Error != "" {
			t.Errorf("event = %+v", event.data)
		}
	}
}

func TestSavePlaylistsRefusesWhatItCannotDo(t *testing.T) {
	app, _, _ := openLibrary(t, "One.mp3")
	for name, request := range map[string]PlaylistSave{
		"an unknown player":      {Target: "gramophone", Destination: "library"},
		"an unknown destination": {Target: playlist.Android, Destination: "nowhere"},
		"no folder chosen":       {Target: playlist.Android, Destination: "folder"},
	} {
		if _, err := app.SavePlaylists(request); err == nil {
			t.Errorf("%s gave no error", name)
		}
	}
	bare, _ := testApp(t)
	if _, err := bare.SavePlaylists(PlaylistSave{Target: playlist.Android, Destination: "library"}); err == nil {
		t.Error("saving without a library gave no error")
	}
}
