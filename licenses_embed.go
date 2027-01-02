package gochat

import (
	"embed"
	"strings"
)

//go:embed LICENSE NOTICE licenses/*.txt
var files embed.FS

func LicenseText() string {
	paths := []string{"LICENSE", "NOTICE", "licenses/Inter-OFL.txt", "licenses/Vazirmatn-OFL.txt", "licenses/Noble-hashes-MIT.txt"}
	var b strings.Builder
	for _, p := range paths {
		v, _ := files.ReadFile(p)
		b.WriteString("\n--- " + p + " ---\n")
		b.Write(v)
	}
	return b.String()
}
