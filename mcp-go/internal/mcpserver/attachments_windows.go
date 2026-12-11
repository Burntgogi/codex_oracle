package mcpserver

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var convertAttachmentSDDL = syscall.NewLazyDLL("advapi32.dll").
	NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")

func newPrivateAttachmentDir() (string, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	sid, err := user.User.Sid.String()
	if err != nil {
		return "", err
	}

	// Set a protected DACL at creation. Only this user receives access,
	// and new files and directories inherit that access.
	sddl, err := syscall.UTF16PtrFromString("O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		return "", err
	}
	var descriptor syscall.Handle
	ok, _, err := convertAttachmentSDDL.Call(uintptr(unsafe.Pointer(sddl)), 1, uintptr(unsafe.Pointer(&descriptor)), 0)
	if ok == 0 {
		return "", err
	}
	defer syscall.LocalFree(descriptor)

	dir := filepath.Join(os.TempDir(), "codex-oracle-attachment-"+rand.Text())
	path, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return "", err
	}
	attributes := syscall.SecurityAttributes{SecurityDescriptor: uintptr(descriptor)}
	attributes.Length = uint32(unsafe.Sizeof(attributes))
	if err := syscall.CreateDirectory(path, &attributes); err != nil {
		return "", &os.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	return dir, nil
}
