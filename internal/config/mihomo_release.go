package config

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var errMihomoDigest = errors.New("E_MIHOMO_ASSET: missing or invalid release asset / 发行包或 SHA-256 缺失、无效")

func validSHA256(sum string) bool {
	b, err := hex.DecodeString(sum)
	return err == nil && len(b) == 32
}

// Reject CPU-specific and pre-release builds. Construct the URL from the
// validated tag and exact asset name; never use a redirect URL as metadata.
func MihomoRelease(platform, arch string) (string, error) {
	if platform == "windows-unix" {
		platform = "windows"
	}
	if (platform != "windows" && platform != "linux" && platform != "darwin") || (arch != "amd64" && arch != "arm64") {
		return "", errMihomoDigest
	}
	var data struct {
		Tag               string `json:"tag_name"`
		Draft, Prerelease bool
		Assets            []struct{ Name, Digest string }
	}
	if err := fetchUpdateJSON("https://api.github.com/repos/MetaCubeX/mihomo/releases/latest", &data); err != nil {
		return "", err
	}
	if data.Draft || data.Prerelease || !strings.HasPrefix(data.Tag, "v") || !stableVersion.MatchString(data.Tag) {
		return "", errMihomoDigest
	}
	suffix := ".gz"
	if platform == "windows" {
		suffix = ".zip"
	}
	if arch == "amd64" {
		arch += "-compatible"
	}
	name := "mihomo-" + platform + "-" + arch + "-" + data.Tag + suffix
	for _, a := range data.Assets {
		sum, ok := strings.CutPrefix(a.Digest, "sha256:")
		if a.Name == name && ok && validSHA256(sum) {
			return "https://github.com/MetaCubeX/mihomo/releases/download/" + data.Tag + "/" + name + " " + strings.ToLower(sum), nil
		}
	}
	return "", errMihomoDigest
}

func MihomoCachedDigest(root, file string) (string, error) {
	b, err := os.ReadFile(filepath.Join(root, "downloads", "mihomo-cache.json"))
	var cache struct {
		Files map[string]struct{ SHA256 string }
	}
	if err != nil || json.Unmarshal(b, &cache) != nil {
		return "", errMihomoDigest
	}
	sum := cache.Files[filepath.Base(file)].SHA256
	if !validSHA256(sum) {
		return "", errMihomoDigest
	}
	return strings.ToLower(sum), nil
}
