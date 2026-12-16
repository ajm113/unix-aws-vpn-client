package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"
)

type (
	openVPNConfig struct {
		Filename  string
		Host      string
		Protocol  string
		Port      int
		Formatted bool
	}
)

func parseAndFormatOpenVPNConfig(inFilename, outDir string) (config *openVPNConfig, err error) {
	fileBytes, err := os.ReadFile(inFilename) //nolint:gosec // the .ovpn file the user passed with -c

	if err != nil {
		return
	}

	config, err = parseOpenVPNConfig(fileBytes)
	if err != nil {
		return
	}

	if outDir != "" {
		config.Formatted = true
		err = formatAndSaveOpenVPNConfig(fileBytes, outDir, config)
	} else {
		config.Filename = inFilename
	}

	return
}

func parseOpenVPNConfig(fileBytes []byte) (config *openVPNConfig, err error) {
	sliceData := strings.Split(string(fileBytes), "\n")

	if len(sliceData) == 0 {
		return nil, fmt.Errorf("empty file")
	}

	config = &openVPNConfig{}

	for _, line := range sliceData {
		tokens := strings.Split(line, " ")

		if len(tokens) == 0 {
			continue
		}

		if strings.HasPrefix(tokens[0], "#") || strings.HasPrefix(tokens[0], ";") {
			continue
		}

		switch tokens[0] {
		case "remote":
			if len(tokens) != 3 {
				log.Fatal().Msg("Unexpected number of arguments for remote")
			}

			config.Host = tokens[1]

			p, err := strconv.ParseInt(tokens[2], 10, 64)

			if err != nil {
				log.Error().Err(err).Msg("Failed parsing port of remote! Defaulting to 443." + errorSuffix)
				p = 443
			}

			config.Port = int(p)

		case "proto":
			if len(tokens) != 2 {
				log.Fatal().Msg("Unexpected number of arguments for proto")
			}

			config.Protocol = tokens[1]
		}
	}

	return
}

func formatAndSaveOpenVPNConfig(fileBytes []byte, outDir string, config *openVPNConfig) (err error) {
	sliceData := strings.Split(string(fileBytes), "\n")

	if len(sliceData) == 0 {
		return fmt.Errorf("empty file")
	}

	f, err := os.CreateTemp(outDir, "*.openvpn")
	if err != nil {
		return
	}

	config.Filename = f.Name()

	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()

	for _, line := range sliceData {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "auth-user-pass") ||
			strings.HasPrefix(line, "auth-federate") ||
			strings.HasPrefix(line, "auth-retry interact") ||
			strings.HasPrefix(line, "remote ") ||
			strings.HasPrefix(line, "verb") ||
			strings.HasPrefix(line, "remote-random-hostname") {
			continue
		}

		_, err = f.WriteString(line + "\n")

		if err != nil {
			return
		}
	}

	return
}

func saveOpenVPNAuthConfig(outDir, password string) (filename string, err error) {
	authFile, err := os.CreateTemp(outDir, "*.auth.openvpn")

	if err != nil {
		return
	}

	filename = authFile.Name()
	_, err = authFile.WriteString("N/A\n" + password + "\n")
	if closeErr := authFile.Close(); err == nil {
		err = closeErr
	}

	// Don't hand OpenVPN (or leave behind) a partial credentials file.
	if err != nil {
		_ = os.Remove(filename)
		filename = ""
	}

	return
}
