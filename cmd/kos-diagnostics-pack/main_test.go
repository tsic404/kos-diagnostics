package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tsic404/kos-sdk/packaging"
)

// readEntries opens the package archive the packer wrote and returns the
// manifest, the digest text and the asset entries, so a case can assert the
// exact structure the install path consumes (SDK-C-4).
func readEntries(t *testing.T, path string) (manifest, digest string, assets []packaging.Asset) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open the package: %v", err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		t.Fatalf("the package is not a gzip archive: %v", err)
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	var manifestEntries, digestEntries int
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read the package entries: %v", err)
		}
		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("read entry %q: %v", header.Name, err)
		}
		switch header.Name {
		case packaging.ManifestEntry:
			manifestEntries++
			if manifestEntries > 1 {
				t.Fatalf("package carries %d manifest entries, want exactly one", manifestEntries)
			}
			manifest = string(content)
		case packaging.DigestEntry:
			digestEntries++
			if digestEntries > 1 {
				t.Fatalf("package carries %d digest entries, want exactly one", digestEntries)
			}
			digest = string(content)
		default:
			if strings.HasPrefix(header.Name, packaging.AssetPrefix) {
				assets = append(assets, packaging.Asset{Path: header.Name, Content: content})
			} else {
				t.Fatalf("package carries undeclared entry %q", header.Name)
			}
		}
	}
	if manifestEntries != 1 {
		t.Fatalf("package carries %d manifest entries, want exactly one", manifestEntries)
	}
	if digestEntries != 1 {
		t.Fatalf("package carries %d digest entries, want exactly one", digestEntries)
	}
	return manifest, digest, assets
}

// TestRunWithoutAssets__WritesArchiveAndDigest checks that a product declaring
// no UI asset still produces the two-entry package and its digest through the
// command entry point, and that the digest covers the manifest and the empty
// asset set (KOSD-C-17, SDK-C-4).
func TestRunWithoutAssets__WritesArchiveAndDigest(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "kos-diagnostics.tar")
	digestPath := filepath.Join(dir, "digest")
	if err := run(filepath.Join(dir, "missing-assets"), out, digestPath); err != nil {
		t.Fatalf("run without assets: %v", err)
	}
	manifest, digest, assets := readEntries(t, out)
	if len(assets) != 0 {
		t.Fatalf("package carries %d assets, want none", len(assets))
	}
	if !strings.Contains(manifest, `"identifier":"kos-diagnostics"`) {
		t.Fatalf("manifest = %s, want the diagnostics identifier", manifest)
	}
	written, err := os.ReadFile(digestPath)
	if err != nil {
		t.Fatalf("read the digest: %v", err)
	}
	if got, want := strings.TrimSpace(string(written)), strings.TrimSpace(digest); got != want {
		t.Fatalf("digest file = %q, want the package's own digest %q", got, want)
	}
	if !strings.HasPrefix(strings.TrimSpace(digest), "sha256:") {
		t.Fatalf("digest = %q, want a sha256 digest", digest)
	}
	// The digest must verify against the archive the same run wrote, so a
	// mismatch between what the tool claims and what it shipped is caught here.
	if _, err := packaging.Verify(readArchive(t, out), packaging.Digest(strings.TrimSpace(digest))); err != nil {
		t.Fatalf("the package does not verify against its own digest: %v", err)
	}
}

// readArchive returns the raw archive bytes for the verifier.
func readArchive(t *testing.T, path string) []byte {
	t.Helper()
	archive, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the package: %v", err)
	}
	return archive
}

// TestRunWithAssets__IncludesEachFile checks that files under the assets
// directory are read as one package asset per file, with the asset prefix and
// a slash-joined relative path, and that the entry carries the file's bytes so
// a content-misread cannot pass on the path alone (SDK-C-4).
func TestRunWithAssets__IncludesEachFile(t *testing.T) {
	dir := t.TempDir()
	assetsDir := filepath.Join(dir, "assets", "js")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("create the assets directory: %v", err)
	}
	// Two files at distinct relative paths with distinct bytes: one file cannot
	// tell a dropped second read from a real per-file entry, and a content
	// misread cannot pass on the path alone (SDK-C-4).
	files := map[string][]byte{
		"diagnostics.js": []byte("function render() { return 'v1'; }\n"),
		"style.css":      []byte("body { color: red; }\n"),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(assetsDir, name), content, 0o644); err != nil {
			t.Fatalf("write the asset %s: %v", name, err)
		}
	}
	out := filepath.Join(dir, "kos-diagnostics.tar")
	digestPath := filepath.Join(dir, "digest")
	if err := run(filepath.Join(dir, "assets"), out, digestPath); err != nil {
		t.Fatalf("run with assets: %v", err)
	}
	_, digest, assets := readEntries(t, out)
	if len(assets) != len(files) {
		t.Fatalf("package carries %d assets, want one per file (%d)", len(assets), len(files))
	}
	for name := range files {
		wantPath := "assets/js/" + name
		index := slices.IndexFunc(assets, func(entry packaging.Asset) bool { return entry.Path == wantPath })
		if index < 0 {
			t.Fatalf("package carries no asset %q", wantPath)
		}
		// The oracle is the file read back from disk, independent of the map:
		// a content misread or a dropped byte cannot pass on the path alone.
		want, err := os.ReadFile(filepath.Join(assetsDir, name))
		if err != nil {
			t.Fatalf("read back the asset %s: %v", name, err)
		}
		if !bytes.Equal(assets[index].Content, want) {
			t.Errorf("asset %q content = %q, want the file's bytes %q", wantPath, assets[index].Content, want)
		}
	}
	if _, err := packaging.Verify(readArchive(t, out), packaging.Digest(strings.TrimSpace(digest))); err != nil {
		t.Fatalf("the package does not verify against its own digest: %v", err)
	}
}

// TestReadAssetsOfMissingDirectory__IsAnEmptySet checks that a missing assets
// directory is not an error but an empty asset set (KOSD-C-17).
func TestReadAssetsOfMissingDirectory__IsAnEmptySet(t *testing.T) {
	found, err := readAssets(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("readAssets of a missing directory: %v", err)
	}
	if len(found) != 0 {
		t.Fatalf("assets = %+v, want none", found)
	}
}

// TestReadAssetsOfFile__ReportsNotADirectory checks that an assets path that is
// a regular file is rejected instead of silently read as empty (SDK-C-4).
func TestReadAssetsOfFile__ReportsNotADirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "assets")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("write the file: %v", err)
	}
	if _, err := readAssets(file); err == nil {
		t.Fatal("readAssets of a regular file did not fail")
	}
}

// TestReadAssetsOfTwoFiles__ReturnsEachPathWithItsBytes pins that readAssets
// returns one entry per file with the asset prefix, a slash-joined relative
// path and the file's own bytes, so a dropped file or a misread cannot pass on
// the count alone (SDK-C-4).
func TestReadAssetsOfTwoFiles__ReturnsEachPathWithItsBytes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "assets", "js")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create the assets directory: %v", err)
	}
	// Independent literals: the oracle is what we wrote, not a round trip.
	want := map[string][]byte{
		"a.js":  []byte("export const a = 1;\n"),
		"b.css": []byte("body { color: red; }\n"),
	}
	for name, content := range want {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	assets, err := readAssets(filepath.Dir(dir))
	if err != nil {
		t.Fatalf("read assets: %v", err)
	}
	if len(assets) != len(want) {
		t.Fatalf("readAssets returned %d entries, want %d", len(assets), len(want))
	}
	for name, content := range want {
		path := "assets/js/" + name
		index := slices.IndexFunc(assets, func(entry packaging.Asset) bool { return entry.Path == path })
		if index < 0 {
			t.Errorf("readAssets returned no entry %q", path)
			continue
		}
		if !bytes.Equal(assets[index].Content, content) {
			t.Errorf("entry %q content = %q, want %q", path, assets[index].Content, content)
		}
	}
}
