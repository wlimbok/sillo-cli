package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Version is the release tag baked in with -X. A source build stays dev.
var Version = "dev"

const (
	downloadBase    = "https://www.sillo.work/download"
	githubBase      = "https://github.com/wlimbok/sillo_cli"
	githubLatestURL = "https://api.github.com/repos/wlimbok/sillo_cli/releases/latest"
	releaseLimit    = 64 << 20
)

var releaseTagPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

func executeUpdate(stdout io.Writer) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	return updateBinary(stdout, exe, downloadBase, githubBase, githubLatestURL)
}

func updateBinary(stdout io.Writer, dest, ownBase, gitBase, latestURL string) error {
	version, err := latestRelease(ownBase+"/latest", latestURL)
	if err != nil {
		return err
	}
	if Version != "dev" && Version == version {
		_, err = fmt.Fprintln(stdout, Version)
		return err
	}
	name := releaseArchive(version, runtime.GOOS, runtime.GOARCH)
	binaryName := "sillo"
	if runtime.GOOS == "windows" {
		binaryName = "sillo.exe"
	}
	body, err := releaseBytes(ownBase+"/"+name, ownBase+"/SHA256SUMS", name, binaryName)
	if err != nil {
		body, err = releaseBytes(gitBase+"/releases/download/"+version+"/"+name, gitBase+"/releases/download/"+version+"/SHA256SUMS", name, binaryName)
	}
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "sillo-update-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := installBinary(dest, tmpName); err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, version)
	return err
}

func latestRelease(ownURL, githubURL string) (string, error) {
	if body, err := getBytes(ownURL); err == nil {
		if version, ok := parseLatest(body); ok {
			return version, nil
		}
	}
	body, err := getBytes(githubURL)
	if err != nil {
		return "", fmt.Errorf("latest release is not available")
	}
	version, ok := parseGitHubLatest(body)
	if !ok {
		return "", fmt.Errorf("latest release is not available")
	}
	return version, nil
}

func parseLatest(body []byte) (string, bool) {
	if looksLikeHTML(body) {
		return "", false
	}
	text := strings.TrimSpace(string(body))
	if !releaseTagPattern.MatchString(text) {
		return "", false
	}
	return text, true
}

func parseGitHubLatest(body []byte) (string, bool) {
	if looksLikeHTML(body) {
		return "", false
	}
	var payload struct {
		Tag string `json:"tag_name"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return "", false
	}
	if !releaseTagPattern.MatchString(payload.Tag) {
		return "", false
	}
	return payload.Tag, true
}

func releaseArchive(version, goos, goarch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return "sillo_" + version + "_" + goos + "_" + goarch + ext
}

func releaseBytes(archiveURL, sumsURL, name, binaryName string) ([]byte, error) {
	body, err := getBytes(archiveURL)
	if err != nil {
		return nil, err
	}
	if !archiveHeaderOK(body, name) {
		return nil, fmt.Errorf("release archive is invalid")
	}
	if sums, err := getBytes(sumsURL); err == nil {
		if err := checksumMatches(sums, name, body); err != nil {
			return nil, err
		}
	}
	return extractBinary(body, name, binaryName)
}

func looksLikeHTML(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return false
	}
	head := bytes.ToLower(trimmed)
	if len(head) > 64 {
		head = head[:64]
	}
	return bytes.HasPrefix(head, []byte("<"))
}

func archiveHeaderOK(body []byte, name string) bool {
	if looksLikeHTML(body) || len(body) < 4 {
		return false
	}
	if strings.HasSuffix(name, ".zip") {
		return bytes.HasPrefix(body, []byte("PK"))
	}
	return bytes.HasPrefix(body, []byte{0x1f, 0x8b})
}

func checksumMatches(sums []byte, name string, data []byte) error {
	if looksLikeHTML(sums) {
		return nil
	}
	want := ""
	listed := false
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || len(fields[0]) != 64 {
			continue
		}
		listed = true
		file := strings.TrimPrefix(fields[1], "*")
		if file == name {
			want = fields[0]
		}
	}
	if !listed {
		return nil
	}
	if want == "" {
		return fmt.Errorf("checksum does not match")
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(want, hex.EncodeToString(sum[:])) {
		return fmt.Errorf("checksum does not match")
	}
	return nil
}

func extractBinary(body []byte, archive, binaryName string) ([]byte, error) {
	var file []byte
	var err error
	if strings.HasSuffix(archive, ".zip") {
		file, err = unzipBinary(body, binaryName)
	} else {
		file, err = untarBinary(body, binaryName)
	}
	if err != nil {
		return nil, err
	}
	if len(file) == 0 {
		return nil, fmt.Errorf("release archive is invalid")
	}
	return file, nil
}

func untarBinary(body []byte, binaryName string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("release archive is invalid")
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("release archive is invalid")
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			continue
		}
		if header.Name != binaryName && header.Name != "./"+binaryName {
			continue
		}
		if header.Size < 1 || header.Size > releaseLimit {
			return nil, fmt.Errorf("release archive is invalid")
		}
		file, err := io.ReadAll(io.LimitReader(reader, header.Size))
		if err != nil {
			return nil, err
		}
		return file, nil
	}
	return nil, fmt.Errorf("release archive is invalid")
}

func unzipBinary(body []byte, binaryName string) ([]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, fmt.Errorf("release archive is invalid")
	}
	for _, file := range reader.File {
		if file.Name != binaryName && file.Name != "./"+binaryName {
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 || file.Mode().IsDir() {
			continue
		}
		if file.UncompressedSize64 < 1 || file.UncompressedSize64 > releaseLimit {
			return nil, fmt.Errorf("release archive is invalid")
		}
		rc, err := file.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, int64(file.UncompressedSize64)))
		rc.Close()
		if err != nil {
			return nil, err
		}
		return data, nil
	}
	return nil, fmt.Errorf("release archive is invalid")
}

func getBytes(url string) ([]byte, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "sillo")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, releaseLimit+1))
	if err != nil {
		return nil, err
	}
	if len(body) > releaseLimit {
		return nil, fmt.Errorf("download failed")
	}
	return body, nil
}

func installBinary(dest, src string) error {
	next := dest + ".new"
	input, err := os.Open(src)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(next, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		os.Remove(next)
		return err
	}
	if err := output.Close(); err != nil {
		os.Remove(next)
		return err
	}
	if err := os.Rename(next, dest); err == nil {
		return nil
	}
	old := dest + ".old"
	os.Remove(old)
	if err := os.Rename(dest, old); err != nil {
		os.Remove(next)
		return err
	}
	if err := os.Rename(next, dest); err != nil {
		os.Rename(old, dest)
		return err
	}
	os.Remove(old)
	return nil
}
