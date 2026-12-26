// Package webapp serves a web app's export from memory.
package webapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/aghchan/simplegoapp/pkg/http/apierror"
	"github.com/aghchan/simplegoapp/pkg/logger"
)

const (
	maxBytes = 32 << 20
	maxFiles = 10_000

	indexName = "index.html"
)

// contentTypes maps a lower-cased extension to its type. The system's table is
// never read, so every host answers alike.
var contentTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json",
	".map":   "application/json",
	".txt":   "text/plain; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".gif":   "image/gif",
	".webp":  "image/webp",
	".ico":   "image/x-icon",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".wasm":  "application/wasm",
}

// asset is one file of the export.
type asset struct {
	body        []byte
	contentType string
	etag        string
}

type handler struct {
	assets map[string]asset // by path within the export; empty without an export
	policy string
}

// New reads the export in dist into memory and returns the handler that serves
// it: a file by its path, index.html for a path that names none, and the 404
// problem when that path's last segment holds a dot. It panics on an export
// over 32 MiB or 10,000 files. A dist without index.html panics in production;
// elsewhere nothing in it is served and every answer is a 503.
func New(dist fs.FS, production bool, log logger.Logger) http.Handler {
	if !hasIndex(dist) {
		if production {
			panic("app.WebApp: index.html missing from the web export")
		}
		log.Warn("app.WebApp: no web export")
		return &handler{policy: policyFor(nil)}
	}

	assets, total := load(dist)
	log.Info("app.WebApp: web export loaded", "files", len(assets), "bytes", total)
	return &handler{assets: assets, policy: policyFor(inlineScripts(assets[indexName].body))}
}

// hasIndex reports whether dist holds index.html as a regular file. A dist
// that cannot be listed holds none.
func hasIndex(dist fs.FS) bool {
	entries, _ := fs.ReadDir(dist, ".")
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return e.Name() == indexName && e.Type().IsRegular()
	})
}

// load reads every regular file of dist that is not under a dot-named segment,
// and returns them with their bytes added up.
func load(dist fs.FS) (map[string]asset, int64) {
	assets := map[string]asset{}
	var total int64
	err := fs.WalkDir(dist, ".", func(name string, entry fs.DirEntry, err error) error {
		// The root's own name is a dot.
		if name != "." && strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}
		if total += info.Size(); total > maxBytes {
			panic("app.WebApp: the web export is over 32 MiB")
		}
		if len(assets) == maxFiles {
			panic("app.WebApp: the web export is over 10,000 files")
		}
		body, err := fs.ReadFile(dist, name)
		if err != nil {
			return err
		}
		assets[name] = newAsset(name, body)
		return nil
	})
	if err != nil {
		panic(fmt.Sprintf("app.WebApp: reading the web export: %v", err))
	}
	return assets, total
}

func newAsset(name string, body []byte) asset {
	contentType, ok := contentTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		contentType = "application/octet-stream"
	}
	sum := sha256.Sum256(body)
	return asset{body: body, contentType: contentType, etag: `"` + hex.EncodeToString(sum[:16]) + `"`}
}

// inlineScripts returns the policy source of each script element of index with
// no src, in document order.
func inlineScripts(index []byte) []string {
	doc, err := html.Parse(bytes.NewReader(index))
	if err != nil {
		panic(fmt.Sprintf("app.WebApp: index.html does not parse: %v", err))
	}

	var sources []string
	for node := range doc.Descendants() {
		if node.Type != html.ElementNode || node.DataAtom != atom.Script {
			continue
		}
		if slices.ContainsFunc(node.Attr, func(a html.Attribute) bool { return a.Key == "src" }) {
			continue
		}
		text := sha256.New()
		for child := range node.ChildNodes() {
			if child.Type == html.TextNode {
				text.Write([]byte(child.Data))
			}
		}
		sources = append(sources, "'sha256-"+base64.StdEncoding.EncodeToString(text.Sum(nil))+"'")
	}
	return sources
}

// policyFor is the content security policy that lets the export's own files
// and the given inline scripts run, and nothing else.
func policyFor(scripts []string) string {
	scriptSrc := strings.Join(append([]string{"script-src 'self'"}, scripts...), " ")
	return "default-src 'self'; " + scriptSrc + "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
}

func (this *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", this.policy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-cache")

	if len(this.assets) == 0 {
		apierror.Write(w, r, apierror.Unavailable("web app not built"))
		return
	}

	name := strings.TrimPrefix(r.URL.Path, "/")
	file, ok := this.assets[name]
	if !ok {
		if last := name[strings.LastIndex(name, "/")+1:]; strings.Contains(last, ".") {
			apierror.Write(w, r, apierror.NotFound("no such route"))
			return
		}
		file = this.assets[indexName]
	}

	// A range nothing overlaps would make ServeContent write its own plain text
	// 416, without Cache-Control; a server may always ignore Range.
	if r.Header.Get("Range") != "" {
		r = r.Clone(r.Context())
		r.Header.Del("Range")
	}
	h.Set("Content-Type", file.contentType)
	h.Set("ETag", file.etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file.body))
}
