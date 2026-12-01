package config

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

const giteeRepository = "https://gitee.com/zhangyehao0422/envpilot"

type stableRelease struct {
	ID         int64  `json:"id"`
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

func envpilotRelease(source string) (stableRelease, error) {
	var r stableRelease
	api := "https://api.github.com/repos/zhangyehao/envpilot/releases/latest"
	if source == "gitee" {
		api = "https://gitee.com/api/v5/repos/zhangyehao0422/envpilot/releases/latest"
	}
	if err := fetchUpdateJSON(api, &r); err != nil {
		if source != "gitee" {
			return stableRelease{}, err
		}
		// Gitee's public latest-release link redirects to the published tag page.
		// Stop at that first response: following it can download a source archive.
		client := maintenanceClient(8 * time.Second)
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		resp, webErr := client.Get(giteeRepository + "/releases/latest")
		if webErr != nil {
			return stableRelease{}, err
		}
		defer resp.Body.Close()
		location, locErr := resp.Location()
		if resp.StatusCode < 300 || resp.StatusCode >= 400 || locErr != nil ||
			location.Scheme != "https" || location.Host != "gitee.com" || location.User != nil ||
			!strings.HasPrefix(location.Path, "/zhangyehao0422/envpilot/releases/tag/") {
			return stableRelease{}, err
		}
		r = stableRelease{Tag: strings.TrimPrefix(location.Path, "/zhangyehao0422/envpilot/releases/tag/")}
	}
	if r.Draft || r.Prerelease || !strings.HasPrefix(r.Tag, "v") || !stableVersion.MatchString(r.Tag) {
		return stableRelease{}, fmt.Errorf("E_UPDATE_RELEASE")
	}
	return r, nil
}
