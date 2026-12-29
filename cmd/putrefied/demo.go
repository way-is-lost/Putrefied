package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"

	"putrefied/internal/collector"
	"putrefied/internal/crypto"
	"putrefied/internal/storage"
)

// seedDemo registers the bundled simulated routers the first time a demo instance starts.
func seedDemo(ctx context.Context, store *storage.Store, ring *crypto.KeyRing) error {
	existing, err := store.ListCredentials(ctx)
	if err != nil {
		return fmt.Errorf("list credentials: %w", err)
	}
	if len(existing) > 0 {
		return nil
	}
	user, pass, enable := os.Getenv("MOCK_USER"), os.Getenv("MOCK_PASS"), os.Getenv("MOCK_ENABLE_PASS")
	if user == "" || pass == "" || enable == "" {
		return errors.New("PUTREFIED_DEMO requires MOCK_USER, MOCK_PASS and MOCK_ENABLE_PASS")
	}

	cred := storage.CredentialProfile{
		ID: uuid.New(), Name: "Lab routers", Username: user,
		AuthType: collector.AuthTypePassword, KeyVersion: ring.ActiveVersion(),
	}
	if _, cred.EncryptedSecret, err = ring.Encrypt(crypto.CredentialAAD(cred.ID, "secret", cred.KeyVersion), []byte(pass)); err != nil {
		return fmt.Errorf("encrypt demo secret: %w", err)
	}
	if _, cred.EncryptedEnableSecret, err = ring.Encrypt(crypto.CredentialAAD(cred.ID, "enable_secret", cred.KeyVersion), []byte(enable)); err != nil {
		return fmt.Errorf("encrypt demo enable secret: %w", err)
	}
	if _, err := store.CreateCredential(ctx, cred); err != nil {
		return fmt.Errorf("create demo credential: %w", err)
	}

	for _, d := range []storage.Device{
		{Name: "edge-cisco", Port: 2201, Vendor: collector.VendorCiscoIOS, Enabled: true},
		{Name: "core-arista", Port: 2202, Vendor: collector.VendorAristaEOS, Enabled: true},
		{Name: "wan-juniper", Port: 2203, Vendor: collector.VendorJuniperJunos, Enabled: true},
		// Accepts SSH but never answers "show running-config"; disabled so it only fails on request.
		{Name: "faulty-router", Port: 2204, Vendor: collector.VendorCiscoIOS},
	} {
		d.ID, d.Host, d.CredentialProfileID, d.PollIntervalSeconds = uuid.New(), "127.0.0.1", cred.ID, 3600
		if _, err := store.CreateDevice(ctx, d); err != nil {
			return fmt.Errorf("create demo device %s: %w", d.Name, err)
		}
	}
	return nil
}
