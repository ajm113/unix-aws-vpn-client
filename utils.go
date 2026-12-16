package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// copyFile copies source to dest and sets dest's permissions to perm.
func copyFile(source, dest string, perm os.FileMode) error {
	srcFile, err := os.Open(source) //nolint:gosec // source is the binary we just built
	if err != nil {
		return err
	}
	defer func() { _ = srcFile.Close() }()

	destFile, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm) //nolint:gosec // dest is the user-chosen output path
	if err != nil {
		return err
	}

	_, err = io.Copy(destFile, srcFile)

	// OpenFile only applies perm to new files; also fix an existing file so it
	// is never left group/world-writable.
	if err == nil {
		err = destFile.Chmod(perm)
	}
	if err == nil {
		err = destFile.Sync()
	}
	if closeErr := destFile.Close(); err == nil {
		err = closeErr
	}

	return err
}

// shellQuote quotes s for a POSIX shell so it is passed as a single literal word.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// shellJoin quotes each argument and joins them into one shell command line.
func shellJoin(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = shellQuote(a)
	}
	return strings.Join(quoted, " ")
}

func isRoot() bool {
	return syscall.Geteuid() == 0
}

func openDefaultBrowser(defaultUser, url string) (err error) {
	switch runtime.GOOS {
	case "linux":
		err = commandAndStartAsNonRoot(defaultUser, "xdg-open", url)
	case "darwin":
		err = commandAndStartAsNonRoot(defaultUser, "open", url)
	default:
		err = fmt.Errorf("unsupported platform %s", runtime.GOOS)
	}

	return
}

func commandExists(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

func fileExists(filename string) bool {
	if _, err := os.Stat(filename); err == nil {
		return true
	}

	return false
}

func getHomeDirConfigPath() (foldername string, err error) {
	home, err := os.UserHomeDir()

	if err != nil {
		return
	}

	configFolder := ".config"

	if runtime.GOOS == "windows" {
		configFolder = "AppData\\Local"
	}

	foldername = path.Join(home, configFolder, defaultConfigDirectoryName)

	return
}

func searchConfigFilename() (string, error) {

	wd, wdErr := os.Getwd()

	if wdErr != nil {
		return "", wdErr
	}

	configAtwd := path.Join(wd, defaultConfigFilename)

	home, _ := getHomeDirConfigPath()
	configAtHome := path.Join(home, defaultConfigFilename)

	if fileExists(configAtwd) {
		return configAtwd, nil
	} else if fileExists(configAtHome) {
		return configAtHome, nil
	}

	return "", os.ErrNotExist
}

// lookupIP resolves hostname to its first IPv4 address. The result is used as
// an IPv4 --remote, so IPv6 answers are skipped.
func lookupIP(hostname string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", hostname)
	if err != nil {
		return "", err
	}
	if len(ips) == 0 {
		return "", fmt.Errorf("no IPv4 address found for %s", hostname)
	}

	return ips[0].String(), nil
}

func generateRandomToken(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

func extractSIDFromOpenVPN(output string) (SID string, err error) {
	tokens := strings.Split(output, ":")

	for _, t := range tokens {
		if strings.HasPrefix(t, "instance-") {
			SID = t
			break
		}
	}

	if SID == "" {
		err = fmt.Errorf("sid not found")
	}

	return
}

// shorthand for exec.Command(command, args...).Start() except it does SysProcAttr and Env injection
// to ensure web browsers can safely startup.
//
// - defaultUser Should only be filled if for some reason the SUDO_USER env variable wont exist.
// - command Binary we want to execute.
func commandAndStartAsNonRoot(defaultUser string, command string, args ...string) error {

	// If we aren't running as root. We just run exec.Command normally.
	// command is a fixed opener (xdg-open/open) and args an https URL.
	if !isRoot() {
		return exec.Command(command, args...).Start() //nolint:gosec,noctx // fixed opener; the child must outlive this call
	}

	userName := os.Getenv("SUDO_USER")
	if userName == "" {
		userName = defaultUser
	}

	// Get the user information for the non-root user (e.g., the user running the app initially)
	nonRootUser, err := user.Lookup(userName) // Replace "your_username" with the actual user
	if err != nil {
		return fmt.Errorf("failed to lookup user: %w", err)
	}

	// Parse the UID and GID of the non-root user. ParseUint with bitSize 32
	// rejects values that would overflow uint32, so the casts below are exact.
	uid, err := strconv.ParseUint(nonRootUser.Uid, 10, 32)
	if err != nil {
		return fmt.Errorf("failed to parse UID: %w", err)
	}
	gid, err := strconv.ParseUint(nonRootUser.Gid, 10, 32)
	if err != nil {
		return fmt.Errorf("failed to parse GID: %w", err)
	}

	// Prepare the command to execute
	cmd := exec.Command(command, args...) //nolint:gosec,noctx // fixed opener; the child must outlive this call
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{
			Uid: uint32(uid),
			Gid: uint32(gid),
		},
	}

	cmd.Env = append(os.Environ(),
		"HOME="+nonRootUser.HomeDir,
		"USER="+nonRootUser.Username,
		"LOGNAME="+nonRootUser.Username,
		"DISPLAY="+os.Getenv("DISPLAY"),
		"XDG_RUNTIME_DIR=/run/user/"+nonRootUser.Uid,
	)

	// Start the command as the non-root user
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start command: %w", err)
	}

	return nil
}
