// Command webbuild builds the React UI (apps/web) without Node or npm.
//
// It reads package-lock.json, downloads exactly the locked versions of the packages the UI needs
// (production dependencies only) straight from their "resolved" URLs, checks every tarball against the
// lockfile's integrity hash, unpacks them into a vendor tree and bundles the app with esbuild's Go API.
// Tarballs are cached by hash, so later builds work offline.
//
//	go run ./cmd/webbuild                 # build into internal/ui/dist
//	go run ./cmd/webbuild -dev            # unminified, with source maps
package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"hash"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/evanw/esbuild/pkg/api"
)

type lockPkg struct {
	Version              string            `json:"version"`
	Resolved             string            `json:"resolved"`
	Integrity            string            `json:"integrity"`
	Link                 bool              `json:"link"`
	Dependencies         map[string]string `json:"dependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	PeerDependenciesMeta map[string]struct {
		Optional bool `json:"optional"`
	} `json:"peerDependenciesMeta"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
}

type lockfile struct {
	LockfileVersion int                `json:"lockfileVersion"`
	Packages        map[string]lockPkg `json:"packages"`
}

var (
	repo   = flag.String("repo", "..", "repository root (holds package-lock.json and apps/web)")
	app    = flag.String("app", "apps/web", "web app folder, relative to -repo")
	out    = flag.String("out", "internal/ui/dist", "output folder")
	vendor = flag.String("vendor", ".webvendor", "where packages are unpacked")
	dev    = flag.Bool("dev", false, "development build (no minify, source maps)")
)

func cacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "worldloom-webbuild")
}

// closure walks dependencies with Node's resolution rules over the lockfile's install tree.
func closure(lock lockfile, appDir string) []string {
	seen := map[string]bool{}
	var order []string
	var visit func(from, name string, optional bool)
	resolve := func(from, name string) string {
		for dir := from; ; dir = path.Dir(dir) {
			cand := path.Join(dir, "node_modules", name)
			if dir == "." || dir == "" {
				cand = path.Join("node_modules", name)
			}
			if _, ok := lock.Packages[cand]; ok {
				return cand
			}
			if dir == "." || dir == "" || dir == "/" {
				return ""
			}
		}
	}
	visit = func(from, name string, optional bool) {
		key := resolve(from, name)
		if key == "" {
			if !optional {
				log.Printf("warning: %s (needed by %s) is not in package-lock.json", name, from)
			}
			return
		}
		if seen[key] {
			return
		}
		seen[key] = true
		order = append(order, key)
		p := lock.Packages[key]
		for d := range p.Dependencies {
			visit(key, d, false)
		}
		for d := range p.OptionalDependencies {
			visit(key, d, true)
		}
		for d := range p.PeerDependencies {
			visit(key, d, p.PeerDependenciesMeta[d].Optional)
		}
	}
	root := lock.Packages[appDir]
	for d := range root.Dependencies {
		visit(appDir, d, false)
	}
	sort.Strings(order)
	return order
}

func checkIntegrity(data []byte, integrity string) error {
	for _, spec := range strings.Fields(integrity) {
		algo, want, ok := strings.Cut(spec, "-")
		if !ok {
			continue
		}
		var h hash.Hash
		switch algo {
		case "sha512":
			h = sha512.New()
		case "sha1":
			h = sha1.New()
		default:
			continue
		}
		h.Write(data)
		if base64.StdEncoding.EncodeToString(h.Sum(nil)) == want {
			return nil
		}
		return fmt.Errorf("integrity mismatch (%s)", algo)
	}
	return fmt.Errorf("no supported integrity hash in %q", integrity)
}

var client = &http.Client{Timeout: 2 * time.Minute}

func fetch(p lockPkg) ([]byte, error) {
	sum := sha1.Sum([]byte(p.Integrity))
	cached := filepath.Join(cacheDir(), hex.EncodeToString(sum[:])+".tgz")
	if b, err := os.ReadFile(cached); err == nil && checkIntegrity(b, p.Integrity) == nil {
		return b, nil
	}
	if !strings.HasPrefix(p.Resolved, "https://") {
		return nil, fmt.Errorf("refusing non-https tarball URL %q", p.Resolved)
	}
	res, err := client.Get(p.Resolved)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GET %s: %s", p.Resolved, res.Status)
	}
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if err := checkIntegrity(b, p.Integrity); err != nil {
		return nil, fmt.Errorf("%s: %w", p.Resolved, err)
	}
	_ = os.MkdirAll(filepath.Dir(cached), 0o755)
	_ = os.WriteFile(cached, b, 0o644)
	return b, nil
}

// unpack extracts an npm tarball (entries live under one top folder, usually "package/") into dest.
func unpack(tgz []byte, dest string) error {
	zr, err := gzip.NewReader(strings.NewReader(string(tgz)))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA {
			continue // npm tarballs hold plain files; links and devices are ignored
		}
		_, rel, ok := strings.Cut(h.Name, "/")
		if !ok {
			continue
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(filepath.Separator)) {
			return fmt.Errorf("unsafe path in tarball: %s", h.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		f, err := os.Create(target)
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, io.LimitReader(tr, 200<<20)); err != nil {
			f.Close()
			return err
		}
		f.Close()
	}
}

func vendorAll(lock lockfile, keys []string, root string) error {
	stamp := filepath.Join(root, ".stamp")
	var want strings.Builder
	for _, k := range keys {
		want.WriteString(k + " " + lock.Packages[k].Integrity + "\n")
	}
	if b, err := os.ReadFile(stamp); err == nil && string(b) == want.String() {
		return nil // already unpacked from exactly this lockfile
	}
	if err := os.RemoveAll(root); err != nil {
		return err
	}
	var mu sync.Mutex
	var firstErr error
	sem := make(chan struct{}, 12)
	var wg sync.WaitGroup
	for _, k := range keys {
		p := lock.Packages[k]
		if p.Link || p.Resolved == "" {
			return fmt.Errorf("%s is a workspace link or has no tarball; the UI must only use registry packages", k)
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(k string, p lockPkg) {
			defer wg.Done()
			defer func() { <-sem }()
			b, err := fetch(p)
			if err == nil {
				err = unpack(b, filepath.Join(root, filepath.FromSlash(k)))
			}
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", k, err)
				}
				mu.Unlock()
			}
		}(k, p)
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	return os.WriteFile(stamp, []byte(want.String()), 0o644)
}

const indexHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>Worldloom</title>
    <link rel="stylesheet" href="./assets/MAIN_CSS" />
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="./assets/MAIN_JS"></script>
  </body>
</html>
`

func main() {
	flag.Parse()
	start := time.Now()
	repoAbs, _ := filepath.Abs(*repo)
	raw, err := os.ReadFile(filepath.Join(repoAbs, "package-lock.json"))
	if err != nil {
		log.Fatal(err)
	}
	var lock lockfile
	if err := json.Unmarshal(raw, &lock); err != nil {
		log.Fatal(err)
	}
	if lock.LockfileVersion < 2 {
		log.Fatal("package-lock.json must be lockfileVersion 2 or 3")
	}
	if _, ok := lock.Packages[*app]; !ok {
		log.Fatalf("%s is not a workspace in package-lock.json", *app)
	}
	keys := closure(lock, *app)
	vroot, _ := filepath.Abs(*vendor)
	if err := vendorAll(lock, keys, vroot); err != nil {
		log.Fatal(err)
	}
	fetched := time.Since(start)
	log.Printf("vendor: %d packages ready in %v", len(keys), fetched.Round(time.Millisecond))

	outAbs, _ := filepath.Abs(*out)
	_ = os.RemoveAll(outAbs)
	appAbs := filepath.Join(repoAbs, *app)
	mode := "production"
	if *dev {
		mode = "development"
	}
	res := api.Build(api.BuildOptions{
		EntryPoints:       []string{filepath.Join(appAbs, "src", "main.tsx")},
		Outdir:            filepath.Join(outAbs, "assets"),
		EntryNames:        "[name]-[hash]", // hashed: assets/ is served with an immutable cache header
		AssetNames:        "[name]-[hash]",
		Bundle:            true,
		Write:             true,
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2020,
		JSX:               api.JSXAutomatic,
		MinifySyntax:      !*dev,
		MinifyWhitespace:  !*dev,
		MinifyIdentifiers: !*dev,
		Sourcemap:         map[bool]api.SourceMap{true: api.SourceMapLinked, false: api.SourceMapNone}[*dev],
		NodePaths:         []string{filepath.Join(vroot, "node_modules")},
		AbsWorkingDir:     appAbs,
		Define:            map[string]string{"process.env.NODE_ENV": `"` + mode + `"`, "import.meta.env.DEV": fmt.Sprint(*dev), "import.meta.env.PROD": fmt.Sprint(!*dev)},
		Loader:            map[string]api.Loader{".woff2": api.LoaderFile, ".woff": api.LoaderFile, ".ttf": api.LoaderFile, ".svg": api.LoaderFile, ".png": api.LoaderFile},
		LogLevel:          api.LogLevelWarning,
		Metafile:          true,
		Plugins: []api.Plugin{{
			// bare imports from the app's own sources resolve from the vendor tree only, never from a
			// node_modules folder that happens to exist higher up (e.g. a Node install in the repo)
			Name: "vendor-only",
			Setup: func(b api.PluginBuild) {
				b.OnResolve(api.OnResolveOptions{Filter: `^[^./]`}, func(a api.OnResolveArgs) (api.OnResolveResult, error) {
					if a.PluginData == "vendor" || !strings.HasPrefix(a.Importer, appAbs) {
						return api.OnResolveResult{}, nil
					}
					r := b.Resolve(a.Path, api.ResolveOptions{ResolveDir: vroot, Kind: a.Kind, Importer: a.Importer, PluginData: "vendor"})
					if len(r.Errors) > 0 {
						return api.OnResolveResult{Errors: r.Errors}, nil
					}
					return api.OnResolveResult{Path: r.Path, External: r.External, Namespace: r.Namespace}, nil
				})
			},
		}},
		Charset:       api.CharsetUTF8,
		LegalComments: api.LegalCommentsEndOfFile,
	})
	if len(res.Errors) > 0 {
		os.Exit(1)
	}
	// prove the bundle used only verified packages: every input is app source or under the vendor tree
	var meta struct {
		Inputs map[string]any `json:"inputs"`
	}
	_ = json.Unmarshal([]byte(res.Metafile), &meta)
	for in := range meta.Inputs {
		abs := in
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(appAbs, in)
		}
		if strings.Contains(abs, "node_modules") && !strings.HasPrefix(abs, vroot+string(filepath.Separator)) {
			log.Fatalf("bundle input outside the verified vendor tree: %s", in)
		}
	}
	var mainJS, mainCSS string
	for _, f := range res.OutputFiles {
		name := filepath.Base(f.Path)
		if strings.HasPrefix(name, "main-") && strings.HasSuffix(name, ".js") {
			mainJS = name
		}
		if strings.HasPrefix(name, "main-") && strings.HasSuffix(name, ".css") {
			mainCSS = name
		}
	}
	if mainJS == "" || mainCSS == "" {
		log.Fatal("build produced no main bundle")
	}
	html := strings.NewReplacer("MAIN_JS", mainJS, "MAIN_CSS", mainCSS).Replace(indexHTML)
	if err := os.WriteFile(filepath.Join(outAbs, "index.html"), []byte(html), 0o644); err != nil {
		log.Fatal(err)
	}
	// go:embed needs at least one tracked file in the folder, even in a fresh clone that never ran webbuild
	_ = os.WriteFile(filepath.Join(outAbs, ".gitkeep"), nil, 0o644)
	var total int64
	_ = filepath.Walk(outAbs, func(_ string, fi os.FileInfo, _ error) error {
		if fi != nil && !fi.IsDir() {
			total += fi.Size()
		}
		return nil
	})
	fmt.Printf("webbuild: %d packages (fetch/unpack %v), bundle %.1f MB in %v total\n", len(keys), fetched.Round(time.Millisecond), float64(total)/1e6, time.Since(start).Round(time.Millisecond))
}
