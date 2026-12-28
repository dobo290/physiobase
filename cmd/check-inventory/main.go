// Command check-inventory checks release evidence without reading any secrets.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

func read(path string, dst any) {
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		log.Fatal(err)
	}
}

func main() {
	// CI always runs from the project root and supplies fixed artifact paths.
	var bom struct {
		BOMFormat  string
		Components []struct{ Name, Version, PURL string }
	}
	read("sbom.cdx.json", &bom)
	var alpine, goModules int
	for _, c := range bom.Components {
		if c.Name == "" || c.Version == "" {
			continue
		}
		switch {
		case strings.HasPrefix(c.PURL, "pkg:apk/alpine/"):
			alpine++
		case strings.HasPrefix(c.PURL, "pkg:golang/"):
			goModules++
		}
	}
	if bom.BOMFormat != "CycloneDX" || alpine == 0 || goModules == 0 {
		log.Fatal("expected CycloneDX with versioned Alpine and Go components")
	}
	var inv struct {
		Reviewed string
		Assets   []struct{ ID, Algorithm, Storage, Owner, Rotation, Evidence string }
	}
	read("docs/crypto-inventory.json", &inv)
	reviewed, err := time.Parse("02.01.2006", inv.Reviewed)
	if err != nil || reviewed.After(time.Now().Add(24*time.Hour)) || time.Now().After(reviewed.AddDate(1, 0, 0)) {
		log.Fatal("cryptographic inventory requires annual review")
	}
	seen := map[string]bool{}
	for _, a := range inv.Assets {
		if seen[a.ID] || a.ID == "" || a.Algorithm == "" || a.Owner == "" || a.Storage == "" || a.Rotation == "" || a.Evidence == "" {
			log.Fatalf("incomplete or duplicate asset %q", a.ID)
		}
		if _, err := os.Stat(a.Evidence); err != nil {
			log.Fatal(err)
		}
		seen[a.ID] = true
	}
	for _, id := range []string{"session", "password", "totp", "recovery", "passkeys", "bootstrap", "tls", "smtp", "checksums", "links"} {
		if !seen[id] {
			log.Fatal("missing asset: ", id)
		}
	}
	fmt.Printf("CycloneDX: %d Alpine packages, %d Go components; %d crypto assets\n", alpine, goModules, len(seen))
}
