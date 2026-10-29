package host

import (
	"context"
	"errors"
	"os/exec"
	"os/user"
	"runtime"
	"strings"
	"time"

	"github.com/danieljoos/wincred"
	"github.com/go-macos/keychain"
)

const secretCommandTimeout = 10 * time.Second

func AddSecret(name string, secret string) error {
	switch runtime.GOOS {
	case "darwin":
		return addDarwinSecret(name, secret)
	case "aix", "freebsd", "linux", "openbsd":
		return addLinuxSecret(name, secret)
	case "windows":
		return addWindowsSecret(name, secret)
	default:
		return errors.New("OS secret storage unavailable")
	}
}
func DeleteSecret(name string) {
	switch runtime.GOOS {
	case "darwin":
		_ = deleteDarwinSecret(name)
	case "aix", "freebsd", "linux", "openbsd":
		_ = deleteLinuxSecret(name)
	case "windows":
		_ = deleteWindowsSecret(name)
	}
}
func GetSecret(name string) string {
	var secret string
	var err error
	switch runtime.GOOS {
	case "darwin":
		secret, err = getDarwinSecret(name)
	case "aix", "freebsd", "linux", "openbsd":
		secret, err = getLinuxSecret(name)
	case "windows":
		secret, err = getWindowsSecret(name)
	default:
		err = errors.New("OS secret storage unavailable")
	}
	if err != nil {
		return ""
	}
	return secret
}

func addDarwinSecret(name string, secret string) error {
	account, err := secretAccount()
	if err != nil {
		return err
	}
	value := []byte(secret)
	defer clear(value)
	return keychain.Set(name, account, value)
}
func addLinuxSecret(name string, secret string) error {
	ctx, cancel := context.WithTimeout(context.Background(), secretCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "secret-tool", "store", "--label="+name, "application", "YourPlace", "name", name)
	cmd.Stdin = strings.NewReader(secret)
	if err := cmd.Run(); err != nil {
		return errors.New("OS secret storage unavailable or locked; secret-tool and an unlocked Secret Service are required")
	}
	return nil
}
func addWindowsSecret(name string, secret string) error {
	credential := wincred.NewGenericCredential(name)
	credential.CredentialBlob = []byte(secret)
	defer clear(credential.CredentialBlob)
	if err := credential.Write(); err != nil {
		return errors.New("OS secret storage unavailable")
	}
	return nil
}
func deleteDarwinSecret(name string) error {
	account, err := secretAccount()
	if err != nil {
		return err
	}
	return keychain.Delete(name, account)
}
func deleteLinuxSecret(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), secretCommandTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "secret-tool", "clear", "application", "YourPlace", "name", name).Run()
}
func deleteWindowsSecret(name string) error {
	credential, err := wincred.GetGenericCredential(name)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return credential.Delete()
}
func getDarwinSecret(name string) (string, error) {
	account, err := secretAccount()
	if err != nil {
		return "", err
	}
	value, err := keychain.Get(name, account)
	if err != nil {
		return "", err
	}
	defer clear(value)
	return string(value), nil
}
func getLinuxSecret(name string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), secretCommandTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, "secret-tool", "lookup", "application", "YourPlace", "name", name).Output()
	if err != nil {
		return "", err
	}
	defer clear(output)
	return strings.TrimSpace(string(output)), nil
}
func getWindowsSecret(name string) (string, error) {
	credential, err := wincred.GetGenericCredential(name)
	if err != nil {
		return "", err
	}
	defer clear(credential.CredentialBlob)
	return string(credential.CredentialBlob), nil
}
func secretAccount() (string, error) {
	currentUser, err := user.Current()
	if err != nil {
		return "", errors.New("OS secret storage unavailable")
	}
	return currentUser.Username, nil
}
