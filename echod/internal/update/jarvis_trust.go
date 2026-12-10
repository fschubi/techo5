package update

// echo-jarvis-os: firmware manifests are believed only when our own key signed them (releaseKey), so a
// TECHO5 release never installs over our build. The add-on catalog is still TECHO5's and is fetched from
// its releases, so for a catalog, and nothing else, TECHO5's key is believed as well.

// techo5Key is the public half of TECHO5's release key.
var techo5Key = "KVUuQUbhyKwPBbIneqFEvXYSI+3Hkfu/heCTy5YNVMk="

// jarvisVerifyCatalog checks a catalog, its domain already ahead of it, against our key or TECHO5's.
func jarvisVerifyCatalog(signed, sig []byte) error {
	err := verify(signed, sig, releaseKey)
	if err == nil || verify(signed, sig, techo5Key) == nil {
		return nil
	}
	return err
}
