package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/MellowYAK/YakRelay/internal/pilot"
)

func createAdapterCertificate(dir string) (string, error) {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return "", e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return "", e
	}
	now := time.Now()
	cert := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "YakRelay pilot adapter"}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(90 * 24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, e := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if e != nil {
		return "", e
	}
	pk, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		return "", e
	}
	if e = os.Mkdir(dir, 0700); e != nil {
		return "", e
	}
	// Never overwrite existing keys. The enclosing directory must be owner-only;
	// on Windows the operator must ensure the ACL is private.
	if e = os.WriteFile(filepath.Join(dir, "adapter.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(dir, "adapter.key"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk}), 0600); e != nil {
		return "", e
	}
	return fmt.Sprintf("%x", sha256.Sum256(der)), nil
}
func adapterAddress(raw string) (string, error) {
	host, port, e := net.SplitHostPort(raw)
	if e != nil || host != "127.0.0.1" {
		return "", fmt.Errorf("adapter must bind to 127.0.0.1")
	}
	p, e := strconv.ParseUint(port, 10, 16)
	if e != nil || p == 0 {
		return "", fmt.Errorf("invalid adapter port")
	}
	return net.JoinHostPort(host, strconv.FormatUint(p, 10)), nil
}
func runPilot(args []string, out, errOut io.Writer) int {
	fail := func(e error) int { fmt.Fprintln(errOut, e); return 2 }
	if len(args) == 2 && args[0] == "cert" {
		pin, e := createAdapterCertificate(args[1])
		if e != nil {
			return fail(e)
		}
		fmt.Fprintln(out, pin)
		return 0
	}
	if len(args) == 6 && args[0] == "adapter" || len(args) == 7 && args[0] == "managed-adapter" {
		addr, e := adapterAddress(args[1])
		if e != nil {
			return fail(e)
		}
		// Only a digest, never the native plaintext token, is read from this file.
		f, e := os.Open(args[3])
		if e != nil {
			return fail(e)
		}
		b, e := io.ReadAll(io.LimitReader(f, 129))
		f.Close()
		if e != nil || len(b) > 128 {
			return fail(fmt.Errorf("invalid digest file"))
		}
		var h http.Handler
		if args[0] == "managed-adapter" {
			native, e2 := os.Open(args[6])
			if e2 != nil {
				return fail(fmt.Errorf("native credential unavailable"))
			}
			secret, e2 := io.ReadAll(io.LimitReader(native, 1025))
			native.Close()
			if e2 != nil || len(secret) > 1024 {
				return fail(fmt.Errorf("invalid native credential"))
			}
			h, e = pilot.ManagedAdapter(args[2], strings.TrimSpace(string(b)), strings.TrimSpace(string(secret)))
		} else {
			h, e = pilot.Adapter(args[2], strings.TrimSpace(string(b)))
		}
		if e != nil {
			return fail(e)
		}
		cert, e := tls.LoadX509KeyPair(args[4], args[5])
		if e != nil {
			return fail(fmt.Errorf("invalid adapter certificate/key"))
		}
		ln, e := net.Listen("tcp", addr)
		if e != nil {
			return fail(e)
		}
		defer ln.Close()
		srv := &http.Server{Handler: h, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		done := make(chan error, 1)
		go func() { done <- srv.ServeTLS(ln, "", "") }()
		fmt.Fprintln(out, "Pilot adapter on", ln.Addr())
		select {
		case e = <-done:
			if e != http.ErrServerClosed {
				return fail(e)
			}
		case <-ctx.Done():
			c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if e = srv.Shutdown(c); e != nil {
				srv.Close()
				return fail(e)
			}
			if e = <-done; e != http.ErrServerClosed {
				return fail(e)
			}
		}
		return 0
	}
	if len(args) == 5 && args[0] == "managed-frp-config" {
		cfg, e := pilot.LoadClientConfig(args[1])
		if e != nil {
			return fail(e)
		}
		f, e := os.Open(args[3])
		if e != nil {
			return fail(fmt.Errorf("device proof unavailable"))
		}
		b, e := io.ReadAll(io.LimitReader(f, 1025))
		f.Close()
		if e != nil || len(b) > 1024 {
			return fail(fmt.Errorf("invalid device proof"))
		}
		// Never print the generated device proof to stdout. Operator must restrict
		// the enclosing directory ACL; create a new file only.
		target, e := os.OpenFile(args[4], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return fail(fmt.Errorf("private FRP config unavailable"))
		}
		e = pilot.WriteManagedClientFRP(target, cfg, args[2], strings.TrimSpace(string(b)))
		closeErr := target.Close()
		if e != nil || closeErr != nil {
			os.Remove(args[4])
			return fail(fmt.Errorf("managed FRP config failed"))
		}
		fmt.Fprintln(out, "Private managed FRP client configuration written")
		return 0
	}
	if len(args) == 2 && args[0] == "frp-config" {
		cfg, e := pilot.LoadClientConfig(args[1])
		if e != nil {
			return fail(e)
		}
		if e = pilot.WriteClientFRP(out, cfg); e != nil {
			return fail(e)
		}
		return 0
	}
	return fail(fmt.Errorf("usage: yakrelay pilot cert <new-private-dir> | adapter <127.0.0.1:port> <origin-url> <digest-file> <cert> <key> | frp-config <approved-client-json>"))
}
