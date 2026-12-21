package certsvc

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"npm/internal/acme"
	"npm/internal/errs"
	"npm/internal/model"
)

func issue(ctx context.Context, row *model.Certificate, email string) (*acme.Material, error) {
	domains := []string(row.DomainNames)
	if err := validateDomains(domains); err != nil {
		return nil, err
	}
	dns := metaBool(row.Meta, "dns_challenge")
	provider := metaString(row.Meta, "dns_provider")
	creds := metaString(row.Meta, "dns_provider_credentials")
	if dns && !acme.Mapped(provider) {
		if provider == "" {
			provider = row.Provider
		}
		return nil, errs.Validation("Unknown DNS provider '" + provider + "'")
	}
	moved, err := disableConflicting(domains)
	if err != nil {
		return nil, err
	}
	defer func() {
		restoreConflicting(moved)
		if err := reloadNginx(); err != nil {
			slog.Error("nginx reload after certificate request failed", "err", err.Error())
		}
	}()
	if !dns {
		if err := writeTempConfig(row.ID, domains); err != nil {
			return nil, err
		}
		defer removeTempConfig(row.ID)
	}
	if err := reloadNginx(); err != nil {
		return nil, err
	}
	if acme.Client == nil {
		return nil, errs.Internal("acme client is not configured", nil)
	}
	prop, hasProp := metaInt(row.Meta, "propagation_seconds")
	dnsName := ""
	if dns {
		dnsName = provider
	}
	slog.Info("requesting certificate", "id", row.ID, "domains", stringsJoin(domains), "dns", dnsName)
	material, err := acme.Client.Obtain(ctx, acme.ObtainRequest{
		Email:        email,
		Domains:      domains,
		KeyType:      metaString(row.Meta, "key_type"),
		DNSProvider:  dnsName,
		Credentials:  creds,
		Propagation:  prop,
		HasPropagate: hasProp,
		Directory:    acme.Directory(),
		Webroot:      Webroot(),
		AccountDir:   AccountDir(),
	})
	if err != nil {
		return nil, err
	}
	if err := writeLive(row.ID, material.Certificate, material.PrivateKey); err != nil {
		return nil, err
	}
	return material, nil
}

func writeLive(id uint, certPEM, keyPEM []byte) error {
	dir := LiveDir(id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return errs.Internal("Could not write certificate files", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fullchain.pem"), certPEM, 0o600); err != nil {
		return errs.Internal("Could not write certificate files", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "privkey.pem"), keyPEM, 0o600); err != nil {
		return errs.Internal("Could not write certificate files", err)
	}
	return nil
}

func writeCustom(id uint, fullchain, key string) error {
	dir := CustomDir(id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return errs.Internal("Could not write certificate files", err)
	}
	certPath := filepath.Join(dir, "fullchain.pem")
	keyPath := filepath.Join(dir, "privkey.pem")
	if err := os.WriteFile(certPath+".tmp", []byte(fullchain), 0o600); err != nil {
		return errs.Internal("Could not write certificate files", err)
	}
	if err := os.WriteFile(keyPath+".tmp", []byte(key), 0o600); err != nil {
		_ = os.Remove(certPath + ".tmp")
		return errs.Internal("Could not write certificate files", err)
	}
	if err := os.Rename(certPath+".tmp", certPath); err != nil {
		return errs.Internal("Could not write certificate files", err)
	}
	if err := os.Rename(keyPath+".tmp", keyPath); err != nil {
		return errs.Internal("Could not write certificate files", err)
	}
	return nil
}

func removeFiles(id uint, provider string) {
	var paths []string
	name := certName(id)
	if provider == providerLE {
		paths = []string{
			filepath.Join(LetsEncryptRoot, "live", name),
			filepath.Join(LetsEncryptRoot, "archive", name),
			filepath.Join(LetsEncryptRoot, "renewal", name+".conf"),
			filepath.Join(LetsEncryptRoot, "credentials", "credentials-"+strconv.FormatUint(uint64(id), 10)),
		}
	} else {
		paths = []string{CustomDir(id)}
	}
	for _, path := range paths {
		if err := os.RemoveAll(path); err != nil {
			slog.Error("could not remove certificate file", "path", path, "err", err.Error())
		}
	}
}

func stringsJoin(domains []string) string {
	var out strings.Builder
	for i, domain := range domains {
		if i > 0 {
			out.WriteString(", ")
		}
		out.WriteString(domain)
	}
	return out.String()
}
