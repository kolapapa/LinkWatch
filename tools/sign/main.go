// Command sign produces a MyGo update manifest for an Apple Silicon release.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	if len(os.Args) != 2 || !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(os.Args[1]) {
		log.Fatal("usage: sign vX.Y.Z")
	}
	version := os.Args[1][1:]
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("MYGO_UPDATER_PRIVATE_KEY")))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		log.Fatal("missing or invalid update signing key")
	}
	key := ed25519.NewKeyFromSeed(raw[:ed25519.SeedSize])
	pub, err := os.ReadFile("assets/update.pub")
	if err != nil || base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)) != strings.TrimSpace(string(pub)) {
		log.Fatal("signing key does not match assets/update.pub")
	}
	name := "LinkWatch-" + version + "-macos-arm64.tar.gz"
	data, err := os.ReadFile(filepath.Join("dist", name))
	if err != nil {
		log.Fatal(err)
	}
	hash := sha256.Sum256(data)
	// MyGo v1.0.0-beta.14 internal/update.File.Statement binds the digest to this app, platform and version.
	statement := fmt.Appendf(nil, "mygo-update-file-2\napp local.linkwatch.macos\nkind archive\ntarget darwin-arm64\nversion %s\nfrom \nsha256 %x\n", version, hash)
	sign := func(msg []byte) string { return base64.StdEncoding.EncodeToString(ed25519.Sign(key, msg)) }
	manifest, err := json.MarshalIndent(map[string]any{"version": version, "url": "https://github.com/kolapapa/LinkWatch/releases/download/v" + version + "/" + name, "size": len(data), "signature": sign(hash[:]), "signature2": sign(statement)}, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("dist/update-darwin-arm64.json", append(manifest, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}
