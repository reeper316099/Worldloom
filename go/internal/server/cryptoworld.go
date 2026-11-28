package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/crypto/scrypt"
	"golang.org/x/text/unicode/norm"

	"github.com/reeper316099/worldloom/internal/jsonstore"
)

const CryptoFile = "crypto.json"

type KDF struct {
	Name string `json:"name"`
	Salt string `json:"salt"`
	N    int    `json:"N"`
	R    int    `json:"r"`
	P    int    `json:"p"`
}

type Wrapped struct {
	IV  string `json:"iv"`
	Tag string `json:"tag"`
	CT  string `json:"ct"`
}

// CryptoMeta is crypto.json: a passphrase-wrapped random data key.
type CryptoMeta struct {
	Format  string  `json:"format"`
	Version int     `json:"version"`
	Label   string  `json:"label"`
	State   string  `json:"state"` // ready | encrypting | decrypting
	KDF     KDF     `json:"kdf"`
	Wrapped Wrapped `json:"wrapped"`
}

func b64(b []byte) string            { return base64.StdEncoding.EncodeToString(b) }
func unb64(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }

func readCryptoMeta(worldDir string) (*CryptoMeta, error) {
	b, err := os.ReadFile(filepath.Join(worldDir, CryptoFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m CryptoMeta
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func writeCryptoMeta(worldDir string, m CryptoMeta) error {
	var v any
	_ = json.Unmarshal([]byte(jsonCompact(m)), &v)
	b, err := jsonstore.StableStringify(v)
	if err != nil {
		return err
	}
	return jsonstore.AtomicWrite(filepath.Join(worldDir, CryptoFile), b, nil)
}

func deriveKey(pass string, k KDF) ([]byte, error) {
	salt, err := unb64(k.Salt)
	if err != nil {
		return nil, err
	}
	return scrypt.Key([]byte(norm.NFKC.String(pass)), salt, k.N, k.R, k.P, 32)
}

func newKDF(n int) KDF {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	return KDF{Name: "scrypt", Salt: b64(salt), N: n, R: 8, P: 1}
}

// wrapKey wraps a random data key with a passphrase-derived key (changing the passphrase never rewrites world files).
func wrapKey(dataKey []byte, pass string, k KDF) (Wrapped, error) {
	kek, err := deriveKey(pass, k)
	if err != nil {
		return Wrapped{}, err
	}
	block, _ := aes.NewCipher(kek)
	gcm, _ := cipher.NewGCM(block)
	iv := make([]byte, 12)
	_, _ = rand.Read(iv)
	sealed := gcm.Seal(nil, iv, dataKey, nil)
	ct, tag := sealed[:len(sealed)-16], sealed[len(sealed)-16:]
	return Wrapped{IV: b64(iv), Tag: b64(tag), CT: b64(ct)}, nil
}

// unwrapKey returns the data key, or nil when the passphrase is wrong.
func unwrapKey(m *CryptoMeta, pass string) ([]byte, error) {
	kek, err := deriveKey(pass, m.KDF)
	if err != nil {
		return nil, err
	}
	iv, e1 := unb64(m.Wrapped.IV)
	tag, e2 := unb64(m.Wrapped.Tag)
	ct, e3 := unb64(m.Wrapped.CT)
	if e1 != nil || e2 != nil || e3 != nil || len(iv) != 12 {
		return nil, nil
	}
	block, _ := aes.NewCipher(kek)
	gcm, _ := cipher.NewGCM(block)
	key, err := gcm.Open(nil, iv, append(ct, tag...), nil)
	if err != nil {
		return nil, nil
	}
	return key, nil
}

type sealedEnvelope struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	KDF     *KDF   `json:"kdf"`
	Data    string `json:"data"`
}

// sealWithPassphrase is the passphrase-encrypted envelope for portable files (share bundles).
func sealWithPassphrase(plain []byte, pass string) (string, error) {
	k := newKDF(16384)
	kek, err := deriveKey(pass, k)
	if err != nil {
		return "", err
	}
	codec, err := jsonstore.NewAESCodec(kek)
	if err != nil {
		return "", err
	}
	enc, err := codec.Encode(plain)
	if err != nil {
		return "", err
	}
	return jsonCompact(sealedEnvelope{"worldloom-sealed", 1, &k, b64(enc)}), nil
}

func openSealed(raw []byte, pass string) ([]byte, error) {
	var e sealedEnvelope
	if json.Unmarshal(raw, &e) != nil || e.Format != "worldloom-sealed" || e.KDF == nil || e.Data == "" {
		return nil, errors.New("not a sealed Worldloom file")
	}
	kek, err := deriveKey(pass, *e.KDF)
	if err != nil {
		return nil, err
	}
	codec, _ := jsonstore.NewAESCodec(kek)
	data, err := unb64(e.Data)
	if err != nil {
		return nil, errors.New("wrong passphrase or the file was modified")
	}
	out, err := codec.Decode(data)
	if err != nil {
		return nil, errors.New("wrong passphrase or the file was modified")
	}
	return out, nil
}

var convertSkipRe = regexp.MustCompile(`(^|[\\/])(\.lock|crypto\.json)$|\.tmp$|\.corrupt-\d+$`)

// convertTree converts every file under a world folder in place (atomic per file, idempotent, crash-safe).
// to != nil encrypts; to == nil decrypts with from. Page files become <id>.md when encrypted, <slug>.md otherwise.
func convertTree(dir string, to, from jsonstore.Codec) (int, error) {
	n := 0
	inPages := filepath.Join(dir, "pages") + string(filepath.Separator)
	var files []string
	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			files = append(files, p)
		}
		return nil
	}); err != nil {
		return 0, err
	}
	for _, file := range files {
		if convertSkipRe.MatchString(file) {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return n, err
		}
		enc := jsonstore.IsEncrypted(raw)
		isPage := strings.HasPrefix(file, inPages) && strings.HasSuffix(file, ".md")
		if (to != nil) == enc && !isPage {
			continue
		}
		plain := raw
		if enc {
			dec := from
			if dec == nil {
				dec = to
			}
			if plain, err = dec.Decode(raw); err != nil {
				return n, err
			}
		}
		target := file
		if isPage {
			p, err := ParsePageFile(string(plain))
			if err != nil {
				return n, err
			}
			name := p.Slug
			if to != nil {
				name = p.ID
			}
			target = filepath.Join(filepath.Dir(file), name+".md")
		}
		if to != nil && enc && target == file {
			continue
		}
		if to == nil && !enc && target == file {
			continue
		}
		out := plain
		if to != nil {
			if enc {
				out = raw
			} else if out, err = to.Encode(plain); err != nil {
				return n, err
			}
		}
		if err := jsonstore.AtomicWrite(target, out, nil); err != nil {
			return n, err
		}
		if target != file {
			_ = os.Remove(file)
		}
		n++
	}
	return n, nil
}
