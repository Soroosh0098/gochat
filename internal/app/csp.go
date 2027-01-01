package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"io/fs"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

// Hash only the inline JavaScript embedded by the trusted, local Next.js build.
// A static export does not require allowing arbitrary inline scripts.
func inlineScriptHashes(assets fs.FS) string {
	if assets == nil {
		return ""
	}
	hashes := map[string]bool{}
	_ = fs.WalkDir(assets, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(name, ".html") {
			return nil
		}
		b, err := fs.ReadFile(assets, name)
		if err != nil {
			return err
		}
		z := html.NewTokenizer(bytes.NewReader(b))
		inScript := false
		var content bytes.Buffer
		for {
			kind := z.Next()
			if kind == html.ErrorToken {
				if z.Err() == io.EOF {
					return nil
				}
				return z.Err()
			}
			switch kind {
			case html.StartTagToken:
				token := z.Token()
				if token.Data != "script" {
					continue
				}
				inScript = true
				for _, a := range token.Attr {
					if a.Key == "src" {
						inScript = false
						break
					}
				}
				content.Reset()
			case html.TextToken:
				if inScript {
					content.Write(z.Raw())
				}
			case html.EndTagToken:
				if inScript && z.Token().Data == "script" {
					h := sha256.Sum256(content.Bytes())
					hashes["'sha256-"+base64.StdEncoding.EncodeToString(h[:])+"'"] = true
					inScript = false
					content.Reset()
				}
			}
		}
	})
	values := make([]string, 0, len(hashes))
	for h := range hashes {
		values = append(values, h)
	}
	sort.Strings(values)
	if len(values) == 0 {
		return ""
	}
	return " " + strings.Join(values, " ")
}
