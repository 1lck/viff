//go:build windows

package updater

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractWindowsExecutable(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "update.zip")
	archive, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(archive)
	entry, err := writer.Create("viff-v0.1.1-windows-amd64/viff.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("MZ-new-viff")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	staged := filepath.Join(t.TempDir(), "viff-new.exe")
	if err := extractWindowsExecutable(archivePath, staged); err != nil {
		t.Fatalf("extractWindowsExecutable: %v", err)
	}
	got, err := os.ReadFile(staged)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "MZ-new-viff" {
		t.Fatalf("staged executable = %q", got)
	}
}

func TestExtractWindowsExecutableRejectsArchiveWithoutBinary(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "update.zip")
	archive, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(archive)
	if _, err := writer.Create("viff-v0.1.1-windows-amd64/README.md"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := extractWindowsExecutable(archivePath, filepath.Join(t.TempDir(), "viff-new.exe")); err == nil {
		t.Fatal("extractWindowsExecutable accepted an archive without viff.exe")
	}
}

func TestCheckWindowsSignaturePolicy(t *testing.T) {
	signers := map[string]string{
		"C:/Program Files/Viff/viff.exe": "30153113301106035504030c0a56696666204f776e6572",
		"C:/Temp/good.exe":               "30153113301106035504030c0a56696666204f776e6572",
		"C:/Temp/foreign.exe":            "30173115301306035504030c0c4f746865722056656e646f72",
	}
	signer := func(p string) (string, bool) {
		s, ok := signers[p]
		return s, ok
	}
	if err := checkWindowsSignaturePolicy("C:/Portable/viff.exe", "C:/Temp/unsigned.exe", signer); err != nil {
		t.Fatalf("unsigned install rejected unsigned update: %v", err)
	}
	if err := checkWindowsSignaturePolicy("C:/Program Files/Viff/viff.exe", "C:/Temp/good.exe", signer); err != nil {
		t.Fatalf("signed install rejected matching-publisher signed update: %v", err)
	}
	if err := checkWindowsSignaturePolicy("C:/Program Files/Viff/viff.exe", "C:/Temp/unsigned.exe", signer); err == nil {
		t.Fatal("signed install allowed downgrade to unsigned update")
	}
	if err := checkWindowsSignaturePolicy("C:/Program Files/Viff/viff.exe", "C:/Temp/foreign.exe", signer); err == nil {
		t.Fatal("signed install allowed replacement by a different publisher certificate")
	}
}
