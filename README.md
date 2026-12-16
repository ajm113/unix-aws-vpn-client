# Unix AWS VPN Client

*Connects to AWS Client VPN with OSS OpenVPN using SAML authentication for Unix environments. Linx, Mac, BSD. Forked from @samm-git's aws-vpn-client.*

See [samm-git's blog post](https://smallhacks.wordpress.com/2020/07/08/aws-client-vpn-internals/) for the implementation details.

[AWS released Linux desktop client](https://aws.amazon.com/about-aws/whats-new/2021/06/aws-client-vpn-launches-desktop-client-for-linux/), however, it's extremely buggy and
doesn't provide useful logging. Supposedly works on Ubuntu...

## Install

*Please make sure you have Go 1.17+ installed on your system*

### Building Client

1. `$ git clone https://github.com/ajm113/unix-aws-vpn-client.git`
2. `$ cd unix-aws-vpn-client`
3. `go build .`
4. `cp ./unix-aws-vpn-client {TO a DIR that's listed in your $PATH or whatever your personal preference is}`

### Setting Up

1. Inside the root directory run `./unix-aws-vpn-client setup`.
2. Let it run until it spits out `openvpn_aws` executable. -- You may need to install required dependencies that compiler prints out if it stops.
3. Move `openvpn_aws` to a directory of your choosing.
4. Copy/paste this template into your `awsvpnclient.yml` inside `~/.config/awsvpnclient/` folder:

```yml

debug: false                            # Prints useful debugging information
browser: false                          # Opens the web browser for auth step. Works a little wonky on some distros.
vpn:
  openvpn: {path to your openvpn_aws}   # Path to openvpn_aws binary.                        
  sudo: /bin/sudo                       # Sudo command to run when establishing a tunnel to AWS.    (default is fine for most distros)
  shell: /bin/sh                        # bash/shell command when establishing a tunnel to AWS.     (default is fine for most distros)
  shellargs:                            # bash/shell commands to add when executing shell commands. (default is fine for sh)
    - "-c"
server:
  addr: "127.0.0.1:35001"              # SAML Server listen address after auth redirect. (default is fine for most setups)
dns:
  disabled: false                       # Skip applying DNS servers pushed by the VPN.
  domains:                              # Domains to resolve through the VPN. Default "~." sends all queries, like the native client.
    - "~."                              # e.g. "~example.internal" to only route that zone.

```

#### DNS

AWS Client VPN pushes DNS servers (usually your VPC resolver) to the client. Stock OpenVPN ignores them, so hostnames in
Route 53 private hosted zones won't resolve (or resolve to public IPs). This client applies them to `systemd-resolved` with
`resolvectl` when the tunnel comes up; `systemd-resolved` drops them on its own when the tunnel goes down. If you use the
non-root setup below, `resolvectl` runs as your user and asks for your password once per call (2-3 prompts per connect)
unless you install the polkit rule described there. Or set `dns.disabled: true` to skip DNS entirely.

#### How to Run OpenVPN as Non-Root (optional, but prefered!)

If you prefer to NOT give the compiled patched openvpn binary full root privilages, but still lock the executable down at a user level. 
You can easily run these shell commands:

```sh
chmod 750 /path/to/openvpn
chown root:youruser /path/to/openvpn
sudo setcap cap_net_admin+ep /path/to/openvpn_aws
```

The first to commands will lock the patched openvpn binary to your user/group.
The last command will give `CAP_NET_ADMIN` and `CAP_NET_BIND_SERVICE` minimal privileges to the patched compiled executable.
You may change the the `awsvpnclient.yaml` to have a empty string for `vpn.sudo` to avoid `sudo` login.

```yml
...
vpn:
    sudo: # leave blank
...
```

Now you can run `unix-aws-vpn-client start` without ever needing to sudo login into the patched openvpn executable!

To also skip the password prompts when the VPN's DNS settings are applied, install the included polkit rule. It lets your
user set DNS servers, domains and the default route on network links through `systemd-resolved`, without a password:

```sh
sed "s/youruser/$USER/" scripts/50-aws-vpn-client-dns.rules | sudo tee /etc/polkit-1/rules.d/50-aws-vpn-client-dns.rules > /dev/null
```

polkit picks the rule up right away; no restart is needed.

### Running Tunnel

After everything is compiled and setup. All you have to do now is run:

```bash
$ unix-aws-vpn-client start --config myvpnfile.ovpn
```

After you successfully authenticated (and sudo login) you should now have a tunnel to AWS.

## Todos

* Add unit testing to code.
* Graceful shutdown support.
* General code improvements (typo fixes welcomed!).
* Improved config documentation w/ improved defaults!
* Add memes?... idk
