package app

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestTimelineServiceReadAudioData(t *testing.T) {
	c := NewConsole()
	svc := NewTimelineService(c)

	dir := t.TempDir()
	wavPath := filepath.Join(dir, "click.wav")
	want := []byte("RIFF\x24\x00\x00\x00WAVEfmt ")
	if err := os.WriteFile(wavPath, want, 0o644); err != nil {
		t.Fatalf("write temp wav: %v", err)
	}

	got, err := svc.ReadAudioData(wavPath)
	if err != nil {
		t.Fatalf("ReadAudioData(%s): %v", wavPath, err)
	}
	if got.MIME != "audio/wav" {
		t.Fatalf("MIME = %q, want audio/wav", got.MIME)
	}
	if got.Name != "click.wav" {
		t.Fatalf("Name = %q, want click.wav", got.Name)
	}
	if got.Size != int64(len(want)) {
		t.Fatalf("Size = %d, want %d", got.Size, len(want))
	}
	decoded, err := base64.StdEncoding.DecodeString(got.Data)
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	if string(decoded) != string(want) {
		t.Fatalf("decoded bytes mismatch")
	}

	// Unsupported extension must be rejected.
	txtPath := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(txtPath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write temp txt: %v", err)
	}
	if _, err := svc.ReadAudioData(txtPath); err == nil {
		t.Fatal("expected error for unsupported extension")
	}

	// Missing file must be rejected.
	if _, err := svc.ReadAudioData(filepath.Join(dir, "missing.mp3")); err == nil {
		t.Fatal("expected error for missing file")
	}
}
