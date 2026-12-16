package main

import (
	"os"

	"gopkg.in/yaml.v2"
)

type (
	vpn struct {
		OpenVPN   string
		Sudo      string
		Shell     string
		ShellArgs []string
		User      string
	}

	server struct {
		Addr string
	}

	dns struct {
		// Disabled skips applying DNS servers pushed by the VPN.
		Disabled bool
		// Domains to send to the VPN's DNS servers, systemd-resolved style
		// (e.g. "~example.com"). Defaults to "~." (all queries).
		Domains []string
	}

	config struct {
		Debug   bool
		Browser bool
		Vpn     vpn
		Server  server
		Dns     dns
	}
)

func loadConfig(filename string) (c *config, err error) {
	fileBytes, err := os.ReadFile(filename) //nolint:gosec // the user's own config file

	if err != nil {
		return
	}

	c = &config{}
	err = yaml.Unmarshal(fileBytes, c)

	return
}
