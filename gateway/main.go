// SPDX-License-Identifier: AGPL-3.0-only
package main

import (
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	ftp "github.com/fclairamb/ftpserverlib"
)

type config struct {
	base, cert, key, explicit, implicit, publicIP, spool string
	first, last                                          int
	maxUpload                                            int64
	maxClients                                           int
}

func (c *config) validate() error {
	c.base = strings.TrimRight(c.base, "/")
	u, err := url.Parse(c.base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("invalid Nextcloud base URL")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()) {
		return errors.New("Nextcloud must use HTTPS (HTTP allowed only on a loopback IP)")
	}
	if c.explicit == c.implicit || c.first < 1 || c.first > c.last || c.last > 65535 || c.maxUpload <= 0 || c.maxClients < 1 {
		return errors.New("check FTPS addresses, passive ports and resource limits")
	}
	for _, addr := range []string{c.explicit, c.implicit} {
		if addr == "" {
			continue
		}
		_, port, err := net.SplitHostPort(addr)
		n, e := strconv.Atoi(port)
		if err != nil || e != nil || n < 1 || n > 65535 || (n >= c.first && n <= c.last) {
			return fmt.Errorf("invalid or overlapping listen address %q", addr)
		}
	}
	return nil
}

type gateway struct {
	*config
	client            *http.Client
	tlsConfig         *tls.Config
	protocol, address string
	slots             chan struct{}
}

func (g *gateway) GetSettings() (*ftp.Settings, error) {
	requirement := ftp.MandatoryEncryption
	if g.protocol == "implicit" {
		requirement = ftp.ImplicitEncryption
	}
	return &ftp.Settings{
		ListenAddr: g.address, PublicHost: g.publicIP, TLSRequired: requirement,
		PassiveTransferPortRange: ftp.PortRange{Start: g.first, End: g.last},
		PasvConnectionsCheck:     ftp.IPMatchRequired, ConnectionTimeout: 30, IdleTimeout: 300,
		DisableActiveMode: true, DisableSite: true, DisableMFMT: true, DisableSTAT: true,
		DisableASCIIConversion: true, Banner: "Nextcloud FTP Bridge",
	}, nil
}
func (g *gateway) GetTLSConfig() (*tls.Config, error) { return g.tlsConfig, nil }

func (g *gateway) ClientConnected(cc ftp.ClientContext) (string, error) {
	select {
	case g.slots <- struct{}{}:
		cc.SetExtra(true)
		return "Nextcloud FTP Bridge", nil
	default:
		return "Too many connections", errors.New("connection limit")
	}
}

func (g *gateway) ClientDisconnected(cc ftp.ClientContext) {
	if cc.Extra() == true {
		<-g.slots
	}
}

func (g *gateway) AuthUser(cc ftp.ClientContext, user, pass string) (ftp.ClientDriver, error) {
	if !cc.HasTLSForControl() || user == "" || pass == "" || strings.Contains(user, ":") {
		return nil, os.ErrPermission
	}
	fs := &cloudFS{gateway: g, user: user, password: pass}
	uid, err := fs.access(false)
	if err != nil {
		return nil, os.ErrPermission
	}
	fs.uid = uid
	cc.SetPath("/")
	return fs, nil
}

func run(c *config) error {
	if err := c.validate(); err != nil {
		return err
	}
	keyPair, err := tls.LoadX509KeyPair(c.cert, c.key)
	if err != nil {
		return err
	}
	tc := &tls.Config{Certificates: []tls.Certificate{keyPair}, MinVersion: tls.VersionTLS12}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 90 * time.Second
	transport.DisableCompression = true
	client := &http.Client{Transport: transport, Timeout: 2 * time.Hour,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	stopped := make(chan os.Signal, 1)
	signal.Notify(stopped, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(stopped)
	done := make(chan error, 2)
	slots := make(chan struct{}, c.maxClients)
	for protocol, addr := range map[string]string{"explicit": c.explicit, "implicit": c.implicit} {
		if addr == "" {
			continue
		}
		g := &gateway{config: c, client: client, tlsConfig: tc, protocol: protocol, address: addr, slots: slots}
		server := ftp.NewFtpServer(g)
		if err := server.Listen(); err != nil {
			return err
		}
		defer server.Stop()
		log.Printf("FTPS %s on %s", protocol, addr)
		go func() { done <- server.Serve() }()
	}
	select {
	case err := <-done:
		return err
	case <-stopped:
		return nil
	}
}

func main() {
	var c config
	flag.StringVar(&c.base, "url", "", "Nextcloud URL including any subdirectory")
	flag.StringVar(&c.explicit, "explicit", ":2121", "AUTH TLS address (empty disables)")
	flag.StringVar(&c.implicit, "implicit", ":2990", "implicit TLS address (empty disables)")
	flag.StringVar(&c.cert, "cert", "", "PEM certificate chain")
	flag.StringVar(&c.key, "key", "", "PEM private key")
	flag.IntVar(&c.first, "pasv-min", 50050, "first passive port")
	flag.IntVar(&c.last, "pasv-max", 50149, "last passive port")
	flag.StringVar(&c.publicIP, "public-ip", "", "public IPv4 for PASV behind NAT")
	flag.StringVar(&c.spool, "spool", "", "private temporary upload directory (default OS temp directory)")
	flag.Int64Var(&c.maxUpload, "max-upload", 10<<30, "maximum bytes per upload")
	flag.IntVar(&c.maxClients, "max-clients", 64, "maximum concurrent control sessions across both listeners")
	flag.Parse()
	if err := run(&c); err != nil {
		log.Fatal(err)
	}
}
