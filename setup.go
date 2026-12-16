package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v2"
)

const (
	OpenVPNSourceFolderName = "openvpn-2.5.1"
	OpenVPNTarName          = "openvpn-2.5.1.tar.xz"
	OpenVPNSource           = "https://swupdate.openvpn.org/community/releases/openvpn-2.5.1.tar.xz"
	// OpenVPNSourceSHA256 is the SHA-256 of OpenVPNSource. Taken from a copy whose
	// GPG signature (openvpn-2.5.1.tar.xz.asc) verified against the OpenVPN
	// security mailing list key F554 A368 7412 CFFE BDEF  E0A3 12F5 F7B4 2F2B 01E7.
	// Update both together when changing the OpenVPN version.
	OpenVPNSourceSHA256 = "40930489c837c05f6153f38e1ebaec244431ef1a034e4846ff732d71d59ff194"

	openVPNDownloadTimeout = 5 * time.Minute
	// Generous upper bound for the source tarball (~1.1 MB) so a misbehaving
	// server can't fill the disk.
	openVPNMaxDownloadSize = 64 << 20
)

var (
	OpenVPNPatchScript      = path.Join("scripts", "openvpn-v2.5.1-aws.patch")
	OpenVPNConfigureOptions = []string{
		"--disable-debug",
		"--disable-dependency-tracking",
		"--disable-silent-rules",
		"--with-crypto-library=openssl",
		// This maybe a Apple specific thing you want to enable.
		// Tested this on Arch and Debian with no issues...
		// "--enable-pkcs11",
	}
)

// setupAction Compiles and builds patched version of openvpn and verify we have everything we need before doing so.
// TODO: Download and patch and compile via Golang?
func setupAction(c *cli.Context) error {
	ctx := c.Context
	patchFile := c.String("patch")
	outputDir := c.String("out")
	sourceDir := c.String("source")

	// TODO: Remove me when Windows has been fully supported and tested.
	if runtime.GOOS == "windows" {
		log.Fatal().Msg("Detected windows environment! This operation is not properly developed to execute for Windows. Please manually build openvpn using the provided ruby script." + errorSuffix)
	}

	// Make sure all required commands are installed on the system.
	// TODO: Add more commands to check?
	var quit bool

	for _, command := range []string{"make", "patch", "tar"} {
		if !commandExists(command) {
			log.Error().Msgf("'%s' not found! Please install build-essentials or development tools to continue. %s", command, errorSuffix)
			quit = true
		}
	}

	if quit {
		return fmt.Errorf("one or more commands not found")
	}

	if patchFile == "" {
		patchFile = OpenVPNPatchScript
	}

	if !fileExists(patchFile) {
		log.Error().Msgf("Patch file '%s' not found! Please use -p to define a patch file! "+errorSuffix, patchFile)
		return fmt.Errorf("patch file '%s' not found", patchFile)
	}

	if sourceDir == "" {
		log.Info().Msgf("Downloading and extracing %s...", OpenVPNSourceFolderName)
		// Use a fresh private directory rather than a fixed path in the shared
		// temp dir, where another local user could plant their own source tree.
		tempDir, err := os.MkdirTemp("", "openvpn-aws-build-*")
		if err != nil {
			return fmt.Errorf("failed creating build directory: %w", err)
		}
		log.Info().Msgf("Building in %s (safe to delete afterwards)", tempDir)

		err = downloadOpenVPN(ctx, tempDir)

		if err != nil {
			return fmt.Errorf("failed downloading OpenVPN: %w", err)
		}

		tarFilename := path.Join(tempDir, OpenVPNTarName)
		err = extractTarFile(ctx, tarFilename, tempDir)

		if err != nil {
			return fmt.Errorf("failed extracting OpenVPN")
		}

		sourceDir = path.Join(tempDir, OpenVPNSourceFolderName)
	}

	log.Info().Msgf("Applying patch %s...", sourceDir)
	err := patchOpenVPN(ctx, sourceDir, patchFile)
	if err != nil {
		return fmt.Errorf("failed patching OpenVPN source code")
	}

	log.Info().Msgf("Compiling OpenVPN...")
	err = compileOpenVPN(ctx, sourceDir, outputDir)
	if err != nil {
		return fmt.Errorf("failed compiling OpenVPN")
	}

	return nil
}

// downloadOpenVPN downloads the OpenVPN source tarball into dir and checks it
// against OpenVPNSourceSHA256. The file is only kept if the hash matches.
func downloadOpenVPN(ctx context.Context, dir string) error {
	log.Debug().Str("url", OpenVPNSource).Str("dir", dir).Msg("Downloading OpenVPN...")

	ctx, cancel := context.WithTimeout(ctx, openVPNDownloadTimeout)
	defer cancel()

	err := downloadVerified(ctx, OpenVPNSource, path.Join(dir, OpenVPNTarName), OpenVPNSourceSHA256)
	if err != nil {
		return err
	}

	log.Info().Str("sha256", OpenVPNSourceSHA256).Msg("Verified OpenVPN source checksum.")
	return nil
}

// downloadVerified downloads url to dest (which must not exist yet) and
// checks its SHA-256 against wantSHA256. On any failure dest is removed.
func downloadVerified(ctx context.Context, url, dest, wantSHA256 string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Error().Err(err).Msg("Failed downloading OpenVPN " + errorSuffix)
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		log.Error().Int("status", resp.StatusCode).Msg("Failed downloading OpenVPN " + errorSuffix)
		return fmt.Errorf("unexpected HTTP status %s", resp.Status)
	}

	// O_EXCL: never write through a file or symlink someone else planted.
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // dest is a path we chose inside our own temp dir
	if err != nil {
		return err
	}

	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, openVPNMaxDownloadSize+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil && n > openVPNMaxDownloadSize {
		err = fmt.Errorf("download larger than %d bytes", openVPNMaxDownloadSize)
	}
	if err == nil {
		if got := hex.EncodeToString(hash.Sum(nil)); got != wantSHA256 {
			log.Error().Str("expected", wantSHA256).Str("got", got).Msg("OpenVPN source checksum mismatch! The download may have been tampered with. " + errorSuffix)
			err = fmt.Errorf("checksum mismatch for %s", path.Base(dest))
		}
	}
	if err != nil {
		_ = os.Remove(dest)
		return err
	}

	return nil
}

func extractTarFile(ctx context.Context, filename, dir string) error {
	log.Debug().Str("filename", filename).Str("dir", dir).Msg("Extracting tar...")
	out, err := exec.CommandContext(ctx, "tar", "-xvf", filename, "-C", dir).CombinedOutput() //nolint:gosec // fixed binary, no shell; paths are our own temp dir

	if err != nil {
		log.Error().Err(err).Bytes("out", out).Msg("Failed extracting OpenVPN " + errorSuffix)
		return err
	}

	return nil
}

func patchOpenVPN(ctx context.Context, source, patchFilename string) error {
	// patch resolves -i relative to -d, so the patch path must be absolute.
	patchFilename, err := filepath.Abs(patchFilename)
	if err != nil {
		return err
	}

	log.Debug().Msgf("Running 'patch -p 1 -d %s -i %s'", source, patchFilename)
	// Pass paths as arguments rather than through a shell, so paths with spaces
	// or shell characters can't break out of the command.
	out, err := exec.CommandContext(ctx, "patch", "-p", "1", "-d", source, "-i", patchFilename).CombinedOutput() //nolint:gosec // fixed binary, no shell; paths come from the user's own flags

	if err != nil {
		log.Error().Err(err).Bytes("out", out).Msg("Failed patching OpenVPN source code! " + errorSuffix)
		return err
	}

	return nil
}

func compileOpenVPN(ctx context.Context, source, outputDir string) error {
	log.Debug().Strs("args", OpenVPNConfigureOptions).Msg("running configure...")
	configureCmd := exec.CommandContext(ctx, "./configure", OpenVPNConfigureOptions...)
	configureCmd.Stdout = os.Stdout
	configureCmd.Stderr = os.Stderr
	configureCmd.Stdin = os.Stdin
	configureCmd.Dir = source

	err := configureCmd.Start()
	if err != nil {
		log.Error().Err(err).Msg("Failed compiling OpenVPN! " + errorSuffix)
		return err
	}

	err = configureCmd.Wait()

	if err != nil {
		log.Error().Err(err).Msg("Failed compiling OpenVPN! " + errorSuffix)
		return err
	}

	log.Debug().Msg("running make...")
	makeCmd := exec.CommandContext(ctx, "make")
	makeCmd.Stdout = os.Stdout
	makeCmd.Stderr = os.Stderr
	makeCmd.Stdin = os.Stdin
	makeCmd.Dir = path.Join(source, "src")

	err = makeCmd.Start()
	if err != nil {
		log.Error().Err(err).Msg("Failed compiling OpenVPN! " + errorSuffix)
		return err
	}

	err = makeCmd.Wait()

	if err != nil {
		log.Error().Err(err).Msg("Failed compiling OpenVPN! " + errorSuffix)
		return err
	}

	binaryFilename := path.Join(source, "src", "openvpn", "openvpn")
	distFilename := path.Join(outputDir, "openvpn_aws")
	if !fileExists(binaryFilename) {
		log.Error().Err(err).Msg("Failed compiling OpenVPN! " + errorSuffix)
		return fmt.Errorf("binary '%s' failed to compile", binaryFilename)
	}

	err = copyFile(binaryFilename, distFilename, 0o755)
	if err != nil {
		log.Error().Err(err).Str("bin", binaryFilename).Str("dist", distFilename).Msg("Failed copying dist binary " + errorSuffix)
		return fmt.Errorf("failed copy")
	}

	log.Info().Msgf("Finished compiling binary: %s", distFilename)
	log.Info().Msg("Make sure to move this binary to a safe spot and make sure to setup your awsvpnclient.yml vpn.openvpn field to this executable!")

	return nil
}
