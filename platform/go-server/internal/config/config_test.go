package config

import "testing"

func TestDrawingStorageConfig(t *testing.T) {
	t.Setenv("DRAWING_STORAGE_DIR", "")
	if got := Load().DrawingStorageDir; got != ExecutableDrawings {
		t.Fatalf("unexpected drawing default: %q", got)
	}
	want := t.TempDir()
	t.Setenv("DRAWING_STORAGE_DIR", want)
	if got := Load().DrawingStorageDir; got != want {
		t.Fatalf("configured directory ignored: %q", got)
	}
}
