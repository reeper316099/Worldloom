package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/reeper316099/worldloom/internal/jsonstore"
)

const MaxAssetBytes = 10 * 1024 * 1024

var (
	assetFileRe = regexp.MustCompile(`^[a-f0-9]{16,64}\.(png|jpg|gif|webp|svg)$`)
	svgStartRe  = regexp.MustCompile(`(?is)^\s*(<\?xml[^>]*>\s*)?(<!--.*?-->\s*)*<svg[\s>]`)
	// Go's RE2 has no lookahead, so the href/url checks are done by hand in assertSafeSvg.
	svgBadRe  = regexp.MustCompile(`(?i)<\s*(script|foreignObject|iframe|object|embed|image|use|a)\b|\son[a-z]+\s*=|javascript:|data:text|<!ENTITY|<!DOCTYPE|@import`)
	svgHrefRe = regexp.MustCompile(`(?i)(?:xlink:)?href\s*=\s*["']?(.?)`)
	svgURLRe  = regexp.MustCompile(`(?i)url\(\s*["']?(.?)`)
)

func sniff(b []byte) string {
	switch {
	case len(b) > 8 && bytes.Equal(b[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}):
		return "png"
	case len(b) > 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return "jpg"
	case len(b) > 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a"):
		return "gif"
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "webp"
	}
	return ""
}

// assertSafeSvg rejects (never rewrites) SVGs containing anything scriptable or remote.
func assertSafeSvg(text string) error {
	if !svgStartRe.MatchString(text) {
		return badRequest("not an SVG document")
	}
	bad := svgBadRe.MatchString(text)
	for _, re := range []*regexp.Regexp{svgHrefRe, svgURLRe} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if m[1] != "#" {
				bad = true
			}
		}
	}
	if bad {
		return badRequest("SVG contains disallowed content (scripts, external references, or embedded objects)")
	}
	return nil
}

func storeAsset(dir string, data []byte, declared string, codec jsonstore.Codec) (string, int, error) {
	if len(data) == 0 {
		return "", 0, badRequest("empty upload")
	}
	if len(data) > MaxAssetBytes {
		return "", 0, badRequest("file too large (max 10 MB)")
	}
	ext := sniff(data)
	if ext == "" {
		head := data
		if len(head) > 512 {
			head = head[:512]
		}
		if strings.Contains(declared, "svg") || strings.Contains(string(head), "<svg") {
			if err := assertSafeSvg(string(data)); err != nil {
				return "", 0, err
			}
			ext = "svg"
		} else {
			return "", 0, badRequest("unsupported image type (png, jpg, gif, webp, svg)")
		}
	}
	h := sha256.Sum256(data)
	file := hex.EncodeToString(h[:])[:32] + "." + ext
	if err := jsonstore.AtomicWrite(filepath.Join(dir, file), data, codec); err != nil {
		return "", 0, err
	}
	return file, len(data), nil
}

func readAsset(dir, name string, codec jsonstore.Codec) ([]byte, string, error) {
	if !assetFileRe.MatchString(name) {
		return nil, "", notFound("asset")
	}
	full, _ := filepath.Abs(filepath.Join(dir, name))
	absDir, _ := filepath.Abs(dir)
	if filepath.Dir(full) != absDir {
		return nil, "", notFound("asset")
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil, "", notFound("asset")
	}
	data := raw
	if codec != nil {
		if data, err = codec.Decode(raw); err != nil {
			return nil, "", notFound("asset")
		}
	}
	ext := name[strings.LastIndexByte(name, '.')+1:]
	typ := "image/" + ext
	switch ext {
	case "svg":
		typ = "image/svg+xml"
	case "jpg":
		typ = "image/jpeg"
	}
	return data, typ, nil
}
