//go:build windows

package JettyNat

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWhitelistCooperativeReaderReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "白名单-whitelist")
	key := strings.Repeat("b", 64)
	if err := SaveWhitelist(path, map[string]string{key: "before"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wide, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(wide, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := SaveWhitelist(path, map[string]string{key: "after"}); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, len(before)+1)
	var count uint32
	if err := windows.ReadFile(h, buffer, &count, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, buffer[:count]) {
		t.Fatal("existing reader lost its original snapshot")
	}
	saved, err := LoadWhitelist(path)
	if err != nil || saved[key] != "after" {
		t.Fatalf("replacement not published: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("replacement leaked owned files: %v", err)
	}
}

func TestWhitelistBlockingReaderPreservesOriginal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "whitelist")
	key := strings.Repeat("c", 64)
	if err := SaveWhitelist(path, map[string]string{key: "original"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := SaveWhitelist(path, map[string]string{key: "denied"}); err == nil {
		t.Fatal("delete-sharing blocker was ignored")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed replacement changed original")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("denied replacement leaked temporary files: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if err := SaveWhitelist(path, map[string]string{key: "released"}); err != nil {
		t.Fatal(err)
	}
}

func TestWhitelistReplacementPreservesRestrictedDACL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "whitelist")
	key := strings.Repeat("e", 64)
	if err := SaveWhitelist(path, map[string]string{key: "before"}); err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")(A;;FA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	before, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveWhitelist(path, map[string]string{key: "after"}); err != nil {
		t.Fatal(err)
	}
	after, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if before.String() != after.String() {
		t.Fatal("replacement changed the restricted DACL")
	}
}

func TestWhitelistReadOnlyDestinationIsNotBypassed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "whitelist")
	key := strings.Repeat("f", 64)
	if err := SaveWhitelist(path, map[string]string{key: "original"}); err != nil {
		t.Fatal(err)
	}
	wide, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	attributes, err := windows.GetFileAttributes(wide)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(wide, attributes|windows.FILE_ATTRIBUTE_READONLY); err != nil {
		t.Fatal(err)
	}
	defer windows.SetFileAttributes(wide, attributes)
	if err := SaveWhitelist(path, map[string]string{key: "must fail"}); err == nil {
		t.Fatal("read-only destination was bypassed")
	}
	saved, err := LoadWhitelist(path)
	if err != nil || saved[key] != "original" {
		t.Fatal("read-only failure changed original")
	}
}

func TestWhitelistCommittedRecoveryCleanupRetainsBlockedBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "owned-recovery")
	if err := os.WriteFile(path, []byte("recovery evidence"), 0600); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	cleanupWhitelistRecovery(path)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "recovery evidence" {
		t.Fatal("blocked recovery evidence lost")
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	cleanupWhitelistRecovery(path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("released owned recovery file was not cleaned")
	}
}
