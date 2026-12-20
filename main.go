package main

// Launcher: materializes embedded assets, fetches the two upstream
// binaries (hash-verified), starts core + refresher, then serves edge.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed assets
var assets embed.FS

const (
	coreURL = "https://github.com/MetaCubeX/mihomo/releases/download/v1.19.33/mihomo-linux-amd64-compatible-v1.19.33.gz"
	coreSHA = "386508bfb1c72c43b6a0eda73708ecdce82546581b0ebcb16366c53757c622b6"
	edgeURL = "https://github.com/caddyserver/caddy/releases/download/v2.11.9/caddy_2.11.9_linux_amd64.tar.gz"
	edgeSHA = "5b8cb7faf8726a2028ad96a66e54e6e81e8f361bc6175e5d22bbd997cc5177fb"
)

func fetchVerified(url, sha string) ([]byte, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != sha {
		return nil, fmt.Errorf("%s: hash mismatch", url)
	}
	return b, nil
}

func installCore(dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	b, err := fetchVerified(coreURL, coreSHA)
	if err != nil {
		return err
	}
	gz, err := gzip.NewReader(strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, gz)
	return err
}

func installEdge(dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	b, err := fetchVerified(edgeURL, edgeSHA)
	if err != nil {
		return err
	}
	gz, err := gzip.NewReader(strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("caddy binary not in archive")
		}
		if err != nil {
			return err
		}
		if filepath.Base(hdr.Name) == "caddy" {
			out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
			if err != nil {
				return err
			}
			defer out.Close()
			_, err = io.Copy(out, tr)
			return err
		}
	}
}

func materialize() error {
	return fs.WalkDir(assets, "assets", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := assets.ReadFile(path)
		if err != nil {
			return err
		}
		dst := filepath.Join("/tmp/app", strings.TrimPrefix(path, "assets/"))
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0644)
	})
}

func renderFile(src, dst string, pairs ...string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	s := string(b)
	for i := 0; i+1 < len(pairs); i += 2 {
		s = strings.ReplaceAll(s, pairs[i], pairs[i+1])
	}
	return os.WriteFile(dst, []byte(s), 0644)
}

func run(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd
}

func main() {
	log.SetFlags(log.Ltime)
	for _, d := range []string{"/tmp/app", "/tmp/bin", "/tmp/lists", "/tmp/feed"} {
		os.MkdirAll(d, 0755)
	}
	if err := materialize(); err != nil {
		log.Fatal("assets: ", err)
	}
	if err := installCore("/tmp/bin/core"); err != nil {
		log.Fatal("core install: ", err)
	}
	if err := installEdge("/tmp/bin/edge"); err != nil {
		log.Fatal("edge install: ", err)
	}
	port := env("PORT", "8080")
	if err := renderFile("/tmp/app/core.yaml", "/tmp/core.yaml",
		"__APP_UUID__", os.Getenv("APP_UUID")); err != nil {
		log.Fatal("core config: ", err)
	}
	if err := renderFile("/tmp/app/edge.conf", "/tmp/edge.conf",
		"__FEED_TOKEN__", os.Getenv("FEED_TOKEN"),
		"__PORT_LINE__", ":"+port); err != nil {
		log.Fatal("edge config: ", err)
	}
	core := run("/tmp/bin/core", "-d", "/tmp", "-f", "/tmp/core.yaml")
	if err := core.Start(); err != nil {
		log.Fatal("core start: ", err)
	}
	go func() {
		err := core.Wait()
		log.Fatalf("core exited: %v", err)
	}()
	go refreshMain()
	edge := run("/tmp/bin/edge", "run", "--config", "/tmp/edge.conf", "--adapter", "caddyfile")
	if err := edge.Run(); err != nil {
		log.Fatal("edge exited: ", err)
	}
}
