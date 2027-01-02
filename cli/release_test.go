package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionFlag(t *testing.T) {
	var out, err bytes.Buffer
	if code := Main([]string{"-v"}, &out, &err); code != 0 || strings.TrimSpace(out.String()) != Version || err.Len() != 0 {
		t.Fatalf("code %d out %q err %q", code, out.String(), err.String())
	}
	out.Reset()
	if code := Main([]string{"--version"}, &out, &err); code != 0 || strings.TrimSpace(out.String()) != Version {
		t.Fatalf("code %d out %q", code, out.String())
	}
	if code := Main([]string{"-v", "extra"}, &bytes.Buffer{}, &err); code == 0 {
		t.Fatal("extra argument was accepted")
	}
}

func TestHelpIncludesUpdate(t *testing.T) {
	var out bytes.Buffer
	if code := Main([]string{"-h"}, &out, &bytes.Buffer{}); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "sillo update") || strings.Contains(out.String(), "用发布包替换当前的 sillo。") || !strings.Contains(out.String(), "Replace the current sillo with a release archive.") {
		t.Fatal(out.String())
	}
	out.Reset()
	if code := Main([]string{"update", "-h", "extra"}, &out, &bytes.Buffer{}); code != 0 {
		t.Fatal(code)
	}
	if !strings.Contains(out.String(), "www.sillo.work/download") || strings.Contains(out.String(), "已经是这个版本时不替换。") || !strings.Contains(out.String(), "It does not replace the binary when that version is already installed.") {
		t.Fatal(out.String())
	}
	if code := Main([]string{"update", "extra"}, &bytes.Buffer{}, &bytes.Buffer{}); code == 0 {
		t.Fatal("update accepted an argument")
	}
}

func TestParseLatestRejectsHTML(t *testing.T) {
	if version, ok := parseLatest([]byte("<!doctype html><html>v0.1.1</html>")); ok || version != "" {
		t.Fatalf("html accepted: %q", version)
	}
	version, ok := parseLatest([]byte("\n v0.1.1 \n"))
	if !ok || version != "v0.1.1" {
		t.Fatalf("latest %q %v", version, ok)
	}
	got, ok := parseGitHubLatest([]byte(`{"tag_name":"v0.1.2"}`))
	if !ok || got != "v0.1.2" {
		t.Fatalf("github %q %v", got, ok)
	}
}

func TestReleaseArchiveName(t *testing.T) {
	if releaseArchive("v0.1.1", "linux", "amd64") != "sillo_v0.1.1_linux_amd64.tar.gz" {
		t.Fatal(releaseArchive("v0.1.1", "linux", "amd64"))
	}
	if releaseArchive("v0.1.1", "windows", "arm64") != "sillo_v0.1.1_windows_arm64.zip" {
		t.Fatal(releaseArchive("v0.1.1", "windows", "arm64"))
	}
}

func TestChecksumAndArchive(t *testing.T) {
	body := []byte("abc")
	sum := sha256.Sum256(body)
	line := hex.EncodeToString(sum[:]) + "  sillo_v0.1.1_linux_amd64.tar.gz\n"
	if err := checksumMatches([]byte(line), "sillo_v0.1.1_linux_amd64.tar.gz", body); err != nil {
		t.Fatal(err)
	}
	if err := checksumMatches([]byte("0000000000000000000000000000000000000000000000000000000000000000  sillo_v0.1.1_linux_amd64.tar.gz\n"), "sillo_v0.1.1_linux_amd64.tar.gz", body); err == nil {
		t.Fatal("bad checksum was accepted")
	}
	if err := checksumMatches([]byte("<html></html>"), "sillo_v0.1.1_linux_amd64.tar.gz", body); err != nil {
		t.Fatal(err)
	}
	if err := checksumMatches([]byte("no hashes here\n"), "sillo_v0.1.1_linux_amd64.tar.gz", body); err != nil {
		t.Fatal(err)
	}
	other := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  other.tar.gz\n"
	if err := checksumMatches([]byte(other), "sillo_v0.1.1_linux_amd64.tar.gz", body); err == nil {
		t.Fatal("unlisted archive was accepted")
	}
	if archiveHeaderOK([]byte("<html></html>"), "a.tar.gz") {
		t.Fatal("html looked like an archive")
	}
}

func TestUpdateUsesOwnHostThenGitHub(t *testing.T) {
	name := releaseArchive("v0.1.2", runtime.GOOS, runtime.GOARCH)
	own := archiveWith(t, "own-sillo")
	github := archiveWith(t, "github-sillo")
	var ownHits, githubHits int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download/latest":
			w.Write([]byte("v0.1.2\n"))
		case "/download/" + name:
			ownHits++
			w.Write(own)
		case "/download/SHA256SUMS":
			w.Write([]byte(sumLine(name, own)))
		case "/github/releases/latest":
			w.Write([]byte(`{"tag_name":"v9.9.9"}`))
		case "/github/releases/download/v0.1.2/" + name:
			githubHits++
			w.Write(github)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dest := filepath.Join(t.TempDir(), "bin", "sillo")
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := updateBinary(&out, dest, server.URL+"/download", server.URL+"/github", server.URL+"/github/releases/latest"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "own-sillo" || githubHits != 0 || ownHits != 1 || strings.TrimSpace(out.String()) != "v0.1.2" {
		t.Fatalf("body %q own %d github %d out %q", got, ownHits, githubHits, out.String())
	}
}

func TestUpdateFallsBackWhenOwnHostIsHTML(t *testing.T) {
	name := releaseArchive("v0.1.2", runtime.GOOS, runtime.GOARCH)
	github := archiveWith(t, "github-sillo")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download/latest":
			w.Write([]byte("<!doctype html><html></html>"))
		case "/download/" + name:
			w.Write([]byte("<html>missing</html>"))
		case "/download/SHA256SUMS":
			w.Write([]byte("<html></html>"))
		case "/github/releases/latest":
			w.Write([]byte(`{"tag_name":"v0.1.2"}`))
		case "/github/releases/download/v0.1.2/" + name:
			w.Write(github)
		case "/github/releases/download/v0.1.2/SHA256SUMS":
			w.Write([]byte(sumLine(name, github)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dest := filepath.Join(t.TempDir(), "sillo")
	var out bytes.Buffer
	if err := updateBinary(&out, dest, server.URL+"/download", server.URL+"/github", server.URL+"/github/releases/latest"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "github-sillo" {
		t.Fatalf("body %q", got)
	}
}

func TestUpdateRejectsBadChecksumThenUsesGitHub(t *testing.T) {
	name := releaseArchive("v0.1.2", runtime.GOOS, runtime.GOARCH)
	own := archiveWith(t, "own-sillo")
	github := archiveWith(t, "github-sillo")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download/latest":
			w.Write([]byte("v0.1.2"))
		case "/download/" + name:
			w.Write(own)
		case "/download/SHA256SUMS":
			w.Write([]byte(sumLine(name, github)))
		case "/github/releases/download/v0.1.2/" + name:
			w.Write(github)
		case "/github/releases/download/v0.1.2/SHA256SUMS":
			w.Write([]byte(sumLine(name, github)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dest := filepath.Join(t.TempDir(), "sillo")
	if err := updateBinary(&bytes.Buffer{}, dest, server.URL+"/download", server.URL+"/github", server.URL+"/github/releases/latest"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "github-sillo" {
		t.Fatalf("body %q", got)
	}
}

func TestUpdateSkipsCurrentVersion(t *testing.T) {
	previous := Version
	Version = "v0.1.2"
	t.Cleanup(func() { Version = previous })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/download/latest" {
			t.Errorf("unexpected %s", r.URL.Path)
		}
		w.Write([]byte("v0.1.2\n"))
	}))
	defer server.Close()
	dest := filepath.Join(t.TempDir(), "sillo")
	if err := os.WriteFile(dest, []byte("keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := updateBinary(&out, dest, server.URL+"/download", server.URL+"/github", server.URL+"/github/releases/latest"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "keep" || strings.TrimSpace(out.String()) != "v0.1.2" {
		t.Fatalf("body %q out %q", got, out.String())
	}
}

func TestUntarRejectsSymlink(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "sillo", Mode: 0o777, Typeflag: tar.TypeSymlink, Linkname: "other"}); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := untarBinary(buf.Bytes(), "sillo"); err == nil {
		t.Fatal("symlink was accepted")
	}
}

func TestZipBinary(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	entry, err := zw.Create("sillo.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("win")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := unzipBinary(buf.Bytes(), "sillo.exe")
	if err != nil || string(got) != "win" {
		t.Fatalf("zip %q %v", got, err)
	}
}

func TestInstallBinaryReplacesFile(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "sillo")
	src := filepath.Join(dir, "next")
	if err := os.WriteFile(dest, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installBinary(dest, src); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("body %q", got)
	}
	if _, err := os.Stat(dest + ".new"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestUpdateRejectsEmptyAndUnlistedChecksum(t *testing.T) {
	name := releaseArchive("v0.1.2", runtime.GOOS, runtime.GOARCH)
	empty := archiveWith(t, "")
	own := archiveWith(t, "own-sillo")
	github := archiveWith(t, "github-sillo")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download/latest":
			w.Write([]byte("v0.1.2\n"))
		case "/download/" + name:
			w.Write(empty)
		case "/download/SHA256SUMS":
			w.Write([]byte(sumLine(name, empty)))
		case "/github/releases/download/v0.1.2/" + name:
			w.Write(github)
		case "/github/releases/download/v0.1.2/SHA256SUMS":
			w.Write([]byte(sumLine(name, github)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dest := filepath.Join(t.TempDir(), "sillo")
	if err := updateBinary(&bytes.Buffer{}, dest, server.URL+"/download", server.URL+"/github", server.URL+"/github/releases/latest"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "github-sillo" {
		t.Fatalf("empty archive installed %q", got)
	}

	server2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download/latest":
			w.Write([]byte("v0.1.2\n"))
		case "/download/" + name:
			w.Write(own)
		case "/download/SHA256SUMS":
			w.Write([]byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  other.tar.gz\n"))
		case "/github/releases/download/v0.1.2/" + name:
			w.Write(github)
		case "/github/releases/download/v0.1.2/SHA256SUMS":
			w.Write([]byte(sumLine(name, github)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server2.Close()
	dest = filepath.Join(t.TempDir(), "sillo")
	if err := updateBinary(&bytes.Buffer{}, dest, server2.URL+"/download", server2.URL+"/github", server2.URL+"/github/releases/latest"); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "github-sillo" {
		t.Fatalf("unlisted checksum installed %q", got)
	}
}

func TestZipRejectsSymlinkAndEmpty(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	hdr := &zip.FileHeader{Name: "sillo.exe"}
	hdr.SetMode(os.ModeSymlink | 0o777)
	entry, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("/tmp/x")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := unzipBinary(buf.Bytes(), "sillo.exe"); err == nil {
		t.Fatal("symlink was accepted")
	}
	buf.Reset()
	zw = zip.NewWriter(&buf)
	hdr = &zip.FileHeader{Name: "sillo.exe"}
	hdr.SetMode(os.ModeDir | 0o755)
	if _, err := zw.CreateHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := unzipBinary(buf.Bytes(), "sillo.exe"); err == nil {
		t.Fatal("directory was accepted")
	}
	buf.Reset()
	zw = zip.NewWriter(&buf)
	if _, err := zw.Create("sillo.exe"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := unzipBinary(buf.Bytes(), "sillo.exe"); err == nil {
		t.Fatal("empty zip entry was accepted")
	}
}

func TestInstallScriptFallsBackFromHTML(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for macOS and Linux")
	}
	own := archiveWith(t, "own-sillo")
	github := archiveWith(t, "github-sillo")
	code, body, dest, homeReady := runInstall(t, "html", "tar", own, github)
	if code != 0 || body != "github-sillo" || !strings.HasSuffix(dest, "/sillo") || !homeReady {
		t.Fatalf("code %d body %q dest %q home %v", code, body, dest, homeReady)
	}
	code, body, _, homeReady = runInstall(t, "tar", "fail", own, github)
	if code != 0 || body != "own-sillo" || !homeReady {
		t.Fatalf("own host code %d body %q home %v", code, body, homeReady)
	}
	code, body, dest, _ = runInstall(t, "html", "html", own, github)
	if code == 0 || body != "" || dest != "" {
		t.Fatalf("bad archives code %d body %q dest %q", code, body, dest)
	}
	code, body, _, _ = runInstallSums(t, "tar", "tar", own, github, sumLine(archiveName(t), []byte("nope")), "", "", "")
	if code != 0 || body != "github-sillo" {
		t.Fatalf("bad own checksum code %d body %q", code, body)
	}
	code, body, _, _ = runInstallSums(t, "tar", "fail", own, github, sumLine(archiveName(t), own), "", "", "")
	if code != 0 || body != "own-sillo" {
		t.Fatalf("matching checksum code %d body %q", code, body)
	}
	code, body, _, _ = runInstallSums(t, "tar", "tar", own, github, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  other.tar.gz\n", "", "", "")
	if code != 0 || body != "github-sillo" {
		t.Fatalf("unlisted own checksum code %d body %q", code, body)
	}
	code, body, _, _ = runInstallSums(t, "tar", "tar", truncatedTarGz(t), github, "", "", "", "")
	if code != 0 || body != "github-sillo" {
		t.Fatalf("truncated own archive code %d body %q", code, body)
	}
	code, body, _, _ = runInstallSums(t, "tar", "tar", archiveWith(t, ""), github, "", "", "", "")
	if code != 0 || body != "github-sillo" {
		t.Fatalf("empty own binary code %d body %q", code, body)
	}
}

func TestInstallScriptWindowsZip(t *testing.T) {
	own := zipWith(t, "sillo.exe", "own-sillo")
	github := zipWith(t, "sillo.exe", "github-sillo")
	code, body, dest, homeReady := runInstallSums(t, "html", "tar", own, github, "", "", "MINGW64_NT-10.0", "")
	if code != 0 || body != "github-sillo" || !strings.HasSuffix(dest, ".local/bin/sillo.exe") || !homeReady {
		t.Fatalf("html zip code %d body %q dest %q home %v", code, body, dest, homeReady)
	}
	code, body, dest, homeReady = runInstallSums(t, "tar", "fail", own, github, "", "", "MINGW64_NT-10.0", "")
	if code != 0 || body != "own-sillo" || !strings.HasSuffix(dest, ".local/bin/sillo.exe") || !homeReady {
		t.Fatalf("own zip code %d body %q dest %q home %v", code, body, dest, homeReady)
	}
	winName := "sillo_v9.9.9_windows_amd64.zip"
	code, body, _, _ = runInstallSums(t, "tar", "tar", own, github, sumLine(winName, []byte("nope")), "", "MINGW64_NT-10.0", "")
	if code != 0 || body != "github-sillo" {
		t.Fatalf("bad zip checksum code %d body %q", code, body)
	}
	code, body, _, _ = runInstallSums(t, "tar", "fail", own, github, sumLine(winName, own), "", "MINGW64_NT-10.0", "")
	if code != 0 || body != "own-sillo" {
		t.Fatalf("matching zip checksum code %d body %q", code, body)
	}
	code, body, _, _ = runInstallSums(t, "tar", "tar", zipWith(t, "sillo.exe", ""), github, "", "", "MINGW64_NT-10.0", "")
	if code != 0 || body != "github-sillo" {
		t.Fatalf("empty exe code %d body %q", code, body)
	}
	code, body, _, _ = runInstallSums(t, "tar", "tar", zipSymlink(t), github, "", "", "MINGW64_NT-10.0", "")
	if code != 0 || body != "github-sillo" {
		t.Fatalf("symlink exe code %d body %q", code, body)
	}
	code, body, dest, _ = runInstallSums(t, "tar", "fail", own, github, "", "", "MINGW64_NT-10.0", "old-running")
	if code != 0 || body != "own-sillo" || !strings.HasSuffix(dest, ".local/bin/sillo.exe") {
		t.Fatalf("replace existing code %d body %q dest %q", code, body, dest)
	}
	if _, err := os.Stat(dest + ".old"); !os.IsNotExist(err) {
		t.Fatalf("old exe left behind: %v", err)
	}
}

func runInstall(t *testing.T, ownMode, githubMode string, own, github []byte) (int, string, string, bool) {
	return runInstallSums(t, ownMode, githubMode, own, github, "", "", "", "")
}

func runInstallSums(t *testing.T, ownMode, githubMode string, own, github []byte, ownSums, githubSums, unameOS, existing string) (int, string, string, bool) {
	t.Helper()
	root := t.TempDir()
	ownPath := filepath.Join(root, "own.tar.gz")
	githubPath := filepath.Join(root, "github.tar.gz")
	ownSumsPath := filepath.Join(root, "own.sums")
	githubSumsPath := filepath.Join(root, "github.sums")
	if err := os.WriteFile(ownPath, own, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(githubPath, github, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ownSumsPath, []byte(ownSums), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(githubSumsPath, []byte(githubSums), 0o644); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(root, "installed")
	destRecord := filepath.Join(root, "dest")
	logPath := filepath.Join(root, "curl.log")
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if unameOS != "" {
		script := "#!/bin/sh\ncase \"$1\" in\n  -s) printf '%s\\n' '" + unameOS + "' ;;\n  -m) echo x86_64 ;;\nesac\n"
		if err := os.WriteFile(filepath.Join(bin, "uname"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		mv := "#!/bin/sh\ndst=\nfor arg in \"$@\"; do\n  case \"$arg\" in\n    -*) ;;\n    *) dst=$arg ;;\n  esac\ndone\ncase \"$dst\" in\n  *.old) ;;\n  *)\n    if [ -e \"$dst\" ]; then\n      exit 1\n    fi\n    ;;\nesac\nexec /bin/mv \"$@\"\n"
		if err := os.WriteFile(filepath.Join(bin, "mv"), []byte(mv), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	curl := `#!/bin/sh
out=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out=$2; shift 2 ;;
    -*) shift ;;
    *) url=$1; shift ;;
  esac
done
printf '%s\n' "$url" >> "$CURL_LOG"
case "$url" in
  *SHA256SUMS*)
    case "$url" in
      *www.sillo.work*)
        if [ -s "$OWN_SUMS" ]; then cp "$OWN_SUMS" "$out"; exit 0; fi
        printf '<html></html>' > "$out"; exit 0 ;;
      *github.com*)
        if [ -s "$GITHUB_SUMS" ]; then cp "$GITHUB_SUMS" "$out"; exit 0; fi
        printf '<html></html>' > "$out"; exit 0 ;;
    esac
    ;;
  *www.sillo.work*)
    if [ "$OWN_MODE" = "tar" ]; then cp "$OWN_ARCHIVE" "$out"; exit 0; fi
    printf '<html></html>' > "$out"
    exit 0
    ;;
  *github.com*)
    if [ "$GITHUB_MODE" = "fail" ]; then exit 22; fi
    if [ "$GITHUB_MODE" = "html" ]; then printf '<html></html>' > "$out"; exit 0; fi
    cp "$GITHUB_ARCHIVE" "$out"
    exit 0
    ;;
esac
exit 22
`
	install := `#!/bin/sh
src=""
dest=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "-m" ]; then prev=""; continue; fi
  case "$arg" in
    -*) prev=$arg ;;
    *)
      if [ -z "$src" ]; then src=$arg; else dest=$arg; fi
      ;;
  esac
done
cp "$src" "$INSTALL_RECORD"
printf '%s\n' "$dest" > "$DEST_RECORD"
`
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte(curl), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "install"), []byte(install), 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if existing != "" {
		dir := filepath.Join(home, ".local", "bin")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sillo.exe"), []byte(existing), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script, err := filepath.Abs(filepath.Join("..", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", script)
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"OWN_MODE="+ownMode,
		"GITHUB_MODE="+githubMode,
		"OWN_ARCHIVE="+ownPath,
		"GITHUB_ARCHIVE="+githubPath,
		"OWN_SUMS="+ownSumsPath,
		"GITHUB_SUMS="+githubSumsPath,
		"CURL_LOG="+logPath,
		"INSTALL_RECORD="+record,
		"DEST_RECORD="+destRecord,
		"SILLO_VERSION=v9.9.9",
	)
	raw, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else {
			t.Fatal(err, string(raw))
		}
	}
	body, _ := os.ReadFile(record)
	destText, _ := os.ReadFile(destRecord)
	installed := strings.TrimSpace(string(destText))
	if len(body) == 0 {
		for _, name := range []string{"sillo.exe", "sillo"} {
			candidate := filepath.Join(home, ".local", "bin", name)
			got, err := os.ReadFile(candidate)
			if err != nil || len(got) == 0 {
				continue
			}
			body = got
			if installed == "" {
				installed = candidate
			}
			break
		}
	}
	_, homeErr := os.Stat(filepath.Join(home, ".sillo"))
	return code, string(body), installed, homeErr == nil
}

func archiveName(t *testing.T) string {
	t.Helper()
	return releaseArchive("v9.9.9", runtime.GOOS, runtime.GOARCH)
}

func truncatedTarGz(t *testing.T) []byte {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	body := []byte("truncated-sillo-binary")
	if err := tw.WriteHeader(&tar.Header{Name: "sillo", Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	cut := raw.Bytes()
	if len(cut) < 512 {
		t.Fatalf("tar length %d", len(cut))
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(cut[:512]); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func archiveWith(t *testing.T, payload string) []byte {
	t.Helper()
	if runtime.GOOS == "windows" {
		return zipWith(t, "sillo.exe", payload)
	}
	return tarGz(t, "sillo", payload)
}

func tarGz(t *testing.T, name, payload string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := []byte(payload)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipSymlink(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	hdr := &zip.FileHeader{Name: "sillo.exe"}
	hdr.SetMode(os.ModeSymlink | 0o777)
	entry, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("/tmp/x")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipWith(t *testing.T, name, payload string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	entry, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sumLine(name string, body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]) + "  " + name + "\n"
}
