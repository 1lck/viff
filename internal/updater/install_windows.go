//go:build windows

package updater

import (
	"archive/zip"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// installWindows replaces the running viff.exe from the portable ZIP. The
// installer and registry entries stay untouched; a rename of the running
// executable is enough for the detached helper to swap in the new binary.
func (c *Client) installWindows(u *Update, downloaded, exe string) (*InstallResult, error) {
	if !strings.HasSuffix(strings.ToLower(downloaded), ".zip") {
		return nil, fmt.Errorf("%w: Windows updates use the portable ZIP", ErrUnsupported)
	}
	if err := requireWritableDir(filepath.Dir(exe), exe, downloaded,
		"the installation folder is not writable; extract the downloaded ZIP manually"); err != nil {
		return nil, err
	}
	dir, err := c.ensureCacheDir()
	if err != nil {
		return nil, err
	}
	staged := filepath.Join(dir, fmt.Sprintf("viff-new-%d.exe", time.Now().UnixNano()))
	if err := extractWindowsExecutable(downloaded, staged); err != nil {
		return nil, err
	}
	// A ZIP can contain any bytes; refuse to schedule a helper for something
	// that is not a Windows executable.
	header := make([]byte, 2)
	file, err := os.Open(staged)
	if err != nil {
		return nil, fmt.Errorf("updater: open staged executable: %w", err)
	}
	_, readErr := io.ReadFull(file, header)
	_ = file.Close()
	if readErr != nil || header[0] != 'M' || header[1] != 'Z' {
		_ = os.Remove(staged)
		return nil, fmt.Errorf("updater: download is not a Windows executable")
	}
	if err := verifyWindowsExecutableSignature(exe, staged); err != nil {
		_ = os.Remove(staged)
		return nil, err
	}

	script := filepath.Join(dir, c.helperName("bat"))
	if err := os.WriteFile(script, []byte(windowsHelperScript), 0o600); err != nil {
		_ = os.Remove(staged)
		return nil, fmt.Errorf("updater: write install helper: %w", err)
	}
	cmd := exec.Command("cmd", windowsHelperArgs(script, exe, staged, currentPID(), os.Args[1:])...)
	if err := startDetached(cmd); err != nil {
		return nil, fmt.Errorf("updater: start install helper: %w", err)
	}
	return &InstallResult{Target: exe}, nil
}

// extractWindowsExecutable writes the viff.exe member of a portable ZIP to
// dst. Only the base name is matched, so no archive path can escape dst.
func extractWindowsExecutable(archivePath, dst string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("updater: open update ZIP: %w", err)
	}
	defer reader.Close()
	for _, file := range reader.File {
		if file.FileInfo().IsDir() || !strings.EqualFold(filepath.Base(file.Name), "viff.exe") {
			continue
		}
		src, err := file.Open()
		if err != nil {
			return fmt.Errorf("updater: open viff.exe in ZIP: %w", err)
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
		if err != nil {
			_ = src.Close()
			return fmt.Errorf("updater: create staged executable: %w", err)
		}
		if _, err := io.Copy(out, src); err != nil {
			_ = src.Close()
			_ = out.Close()
			_ = os.Remove(dst)
			return fmt.Errorf("updater: extract viff.exe: %w", err)
		}
		_ = src.Close()
		if err := out.Close(); err != nil {
			_ = os.Remove(dst)
			return fmt.Errorf("updater: close staged executable: %w", err)
		}
		return nil
	}
	return fmt.Errorf("updater: update ZIP has no viff.exe")
}

var (
	modWintrust          = windows.NewLazySystemDLL("wintrust.dll")
	procWinVerifyTrust   = modWintrust.NewProc("WinVerifyTrust")
	modCrypt32           = windows.NewLazySystemDLL("crypt32.dll")
	procCryptQueryObject = modCrypt32.NewProc("CryptQueryObject")
	procCryptMsgGetParam = modCrypt32.NewProc("CryptMsgGetParam")
	procCryptMsgClose    = modCrypt32.NewProc("CryptMsgClose")
	wintrustVerifyV2     = windows.GUID{Data1: 0x00aac56b, Data2: 0xcd44, Data3: 0x11d0, Data4: [8]byte{0x8c, 0xc2, 0x00, 0xc0, 0x4f, 0xc2, 0x95, 0xee}}
)

type winTrustFileInfo struct {
	cbStruct       uint32
	pcwszFilePath  *uint16
	hFile          windows.Handle
	pgKnownSubject *windows.GUID
}

type winTrustData struct {
	cbStruct            uint32
	pPolicyCallbackData uintptr
	pSIPClientData      uintptr
	dwUIChoice          uint32
	fdwRevocationChecks uint32
	dwUnionChoice       uint32
	pFile               *winTrustFileInfo
	dwStateAction       uint32
	hWVTStateData       windows.Handle
	pwszURLReference    *uint16
	dwProvFlags         uint32
	dwUIContext         uint32
	pSignatureSettings  uintptr
}

// verifyWindowsExecutableSignature enforces that an Authenticode-signed
// running executable is never replaced by an unsigned, untrusted, or
// foreign-publisher update binary (ADR 0063). Unsigned portable builds
// continue updating without requiring Authenticode.
func verifyWindowsExecutableSignature(currentExe, stagedExe string) error {
	return checkWindowsSignaturePolicy(currentExe, stagedExe, authenticodeSignerSubject)
}

func checkWindowsSignaturePolicy(currentExe, stagedExe string, signer func(string) (string, bool)) error {
	if currentExe == "" {
		return nil
	}
	curSubj, ok := signer(currentExe)
	if !ok || curSubj == "" {
		return nil
	}
	stagedSubj, stagedOK := signer(stagedExe)
	if !stagedOK || stagedSubj == "" {
		return fmt.Errorf("updater: downloaded executable does not carry a trusted Authenticode signature")
	}
	if stagedSubj != curSubj {
		return fmt.Errorf("updater: downloaded executable signer does not match the installed publisher")
	}
	return nil
}

// authenticodeSignerSubject verifies path with WinVerifyTrust and returns the
// hex-encoded ASN.1 DER Subject DN of the primary Authenticode leaf signer.
func authenticodeSignerSubject(path string) (string, bool) {
	for _, proc := range []*windows.LazyProc{
		procWinVerifyTrust,
		procCryptQueryObject,
		procCryptMsgGetParam,
		procCryptMsgClose,
	} {
		if proc.Find() != nil {
			return "", false
		}
	}
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", false
	}
	const (
		wtdUINone                = 2
		wtdRevokeNone            = 0
		wtdChoiceFile            = 1
		wtdStateActionVerify     = 1
		wtdStateActionClose      = 2
		wtdCacheOnlyURLRetrieval = 0x00001000
	)
	fileInfo := winTrustFileInfo{
		cbStruct:      uint32(unsafe.Sizeof(winTrustFileInfo{})),
		pcwszFilePath: p16,
	}
	data := winTrustData{
		cbStruct:            uint32(unsafe.Sizeof(winTrustData{})),
		dwUIChoice:          wtdUINone,
		fdwRevocationChecks: wtdRevokeNone,
		dwUnionChoice:       wtdChoiceFile,
		pFile:               &fileInfo,
		dwStateAction:       wtdStateActionVerify,
		dwProvFlags:         wtdCacheOnlyURLRetrieval,
	}
	r1, _, _ := procWinVerifyTrust.Call(
		uintptr(windows.InvalidHandle),
		uintptr(unsafe.Pointer(&wintrustVerifyV2)),
		uintptr(unsafe.Pointer(&data)),
	)
	data.dwStateAction = wtdStateActionClose
	_, _, _ = procWinVerifyTrust.Call(
		uintptr(windows.InvalidHandle),
		uintptr(unsafe.Pointer(&wintrustVerifyV2)),
		uintptr(unsafe.Pointer(&data)),
	)
	if r1 != 0 {
		return "", false
	}

	const (
		certQueryObjectFile                  = 1
		certQueryContentFlagPKCS7SignedEmbed = 1 << 10
		certQueryFormatFlagBinary            = 1 << 1
		cmsgSignerCertInfoParam              = 7
		certFindSubjectCert                  = 0x000B0000
		encodingX509AndPKCS7                 = windows.X509_ASN_ENCODING | windows.PKCS_7_ASN_ENCODING
	)
	var encoding, contentType, formatType uint32
	var store, msg windows.Handle
	ok, _, _ := procCryptQueryObject.Call(
		certQueryObjectFile,
		uintptr(unsafe.Pointer(p16)),
		certQueryContentFlagPKCS7SignedEmbed,
		certQueryFormatFlagBinary,
		0,
		uintptr(unsafe.Pointer(&encoding)),
		uintptr(unsafe.Pointer(&contentType)),
		uintptr(unsafe.Pointer(&formatType)),
		uintptr(unsafe.Pointer(&store)),
		uintptr(unsafe.Pointer(&msg)),
		0,
	)
	if ok == 0 {
		return "", false
	}
	defer func() {
		if msg != 0 {
			_, _, _ = procCryptMsgClose.Call(uintptr(msg))
		}
		if store != 0 {
			_ = windows.CertCloseStore(store, 0)
		}
	}()

	var cb uint32
	ok, _, _ = procCryptMsgGetParam.Call(uintptr(msg), cmsgSignerCertInfoParam, 0, 0, uintptr(unsafe.Pointer(&cb)))
	if ok == 0 || cb == 0 || cb > 1<<20 {
		return "", false
	}
	certInfoBuf := make([]byte, cb)
	ok, _, _ = procCryptMsgGetParam.Call(
		uintptr(msg),
		cmsgSignerCertInfoParam,
		0,
		uintptr(unsafe.Pointer(&certInfoBuf[0])),
		uintptr(unsafe.Pointer(&cb)),
	)
	if ok == 0 {
		return "", false
	}
	certCtx, err := windows.CertFindCertificateInStore(
		store,
		encodingX509AndPKCS7,
		0,
		certFindSubjectCert,
		unsafe.Pointer(&certInfoBuf[0]),
		nil,
	)
	if err != nil || certCtx == nil {
		return "", false
	}
	defer func() { _ = windows.CertFreeCertificateContext(certCtx) }()
	if certCtx.EncodedCert == nil || certCtx.Length == 0 || certCtx.Length > 1<<20 {
		return "", false
	}
	der := unsafe.Slice(certCtx.EncodedCert, certCtx.Length)
	parsed, err := x509.ParseCertificate(der)
	if err != nil || len(parsed.RawSubject) == 0 {
		return "", false
	}
	return hex.EncodeToString(parsed.RawSubject), true
}

// installPlatform calls installWindows.
func (c *Client) installPlatform(u *Update, downloaded, exe string) (*InstallResult, error) {
	return c.installWindows(u, downloaded, exe)
}
