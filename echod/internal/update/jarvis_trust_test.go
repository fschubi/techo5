package update

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

// echo-jarvis-os: TECHO5's key verifies its add-on catalogs and never a firmware manifest.
func TestJarvisTecho5KeyIsForCatalogsOnly(t *testing.T) {
	if releaseKey == techo5Key {
		t.Fatal("releases are still believed on TECHO5's key")
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	was := techo5Key
	techo5Key = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { techo5Key = was })
	seed := base64.StdEncoding.EncodeToString(priv.Seed())

	body := []byte(`{"version":"v9.9.9"}`)
	v1, err := SignCatalog(body, seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyCatalog(body, []byte(v1)); err != nil {
		t.Errorf("TECHO5's catalog refused: %v", err)
	}
	if err := VerifyCatalog([]byte("changed"), []byte(v1)); err == nil {
		t.Error("a changed catalog was believed")
	}
	v2, err := SignCatalogV2(body, seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyCatalogV2(body, []byte(v2)); err != nil {
		t.Errorf("TECHO5's format 2 catalog refused: %v", err)
	}
	manifest, err := Sign(body, seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := verify(body, []byte(manifest), releaseKey); err == nil {
		t.Error("a manifest signed by TECHO5 was believed")
	}
}
