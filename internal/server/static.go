package server

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"net/http"
	"strings"
)

// The browser loads the script as one file.
//go:generate go tool esbuild browser/app.ts --bundle --log-level=warning --outfile=static/js/app.js

// staticFiles holds the files in the static folder. They are part of the binary. The script has its own pattern, so a
// build without it fails.
//
//go:embed static static/js/app.js
var staticFiles embed.FS

// staticHashes holds the content hash of each file in staticFiles, by its path, such as "static/css/app.css".
var staticHashes = hashFiles(staticFiles)

// blockDirsFS wraps a file system and hides its directories. A file server on top of it cannot list files.
type blockDirsFS struct {
	fs.FS
}

// Open opens the named file. Returns fs.ErrNotExist if the name is a directory, or the error of the wrapped file
// system.
func (fsys blockDirsFS) Open(name string) (fs.File, error) {
	f, err := fsys.FS.Open(name)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		_ = f.Close()
		return nil, fs.ErrNotExist
	}
	return f, nil
}

// staticHandler returns the handler that serves the files in the static folder under /static/. The browser keeps a file
// for a year when the query value v is its content hash, see staticURL, and for an hour otherwise. It answers 404 for
// directories.
func (server *Server) staticHandler() http.Handler {
	subFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		// The path is constant, so fs.Sub cannot fail.
		panic(err)
	}

	staticServer := http.StripPrefix("/static/", http.FileServerFS(blockDirsFS{FS: subFS}))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cacheControl := "public, max-age=3600"
		hash := staticHashes[strings.TrimPrefix(r.URL.Path, "/")]
		if r.URL.Query().Get("v") == hash {
			cacheControl = "public, max-age=31536000, immutable"
		}
		w.Header().Set("Cache-Control", cacheControl)
		staticServer.ServeHTTP(w, r)
	})
}

// staticURL returns the URL of the file name in the static folder, such as "css/app.css", with its content hash as the
// query value v. A changed file gets a new URL, so the browser does not use an old copy. The file must exist.
func staticURL(name string) string {
	path := "static/" + name
	return "/" + path + "?v=" + staticHashes[path]
}

// hashFiles returns the content hash of each file in fsys, by path. The hash is the first 16 hexadecimal digits of the
// SHA-256 sum of the content. It panics if a file cannot be read, because the files are part of the binary.
func hashFiles(fsys fs.FS) map[string]string {
	hashes := make(map[string]string)
	err := fs.WalkDir(fsys, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}

		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}

		sum := sha256.Sum256(data)
		hashes[path] = hex.EncodeToString(sum[:8])
		return nil
	})
	if err != nil {
		panic(err)
	}
	return hashes
}
