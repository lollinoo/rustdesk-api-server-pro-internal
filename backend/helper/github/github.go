package github

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"rustdesk-api-server-pro/util"
)

func ReleaseTagURL(repo, tag string) string {
	return fmt.Sprintf("https://api.github.com/repos/%s/releases/tags/%s", repo, tag)
}

type Release struct {
	ID              int     `json:"id"`
	NodeID          string  `json:"node_id"`
	TagName         string  `json:"tag_name"`
	TargetCommitish string  `json:"target_commitish"`
	Name            string  `json:"name"`
	Draft           bool    `json:"draft"`
	Prerelease      bool    `json:"prerelease"`
	CreatedAt       string  `json:"created_at"`
	PublishedAt     string  `json:"published_at"`
	Assets          []Asset `json:"assets"`
}

type Asset struct {
	Digest             string `json:"digest"`
	ID                 int    `json:"id"`
	Name               string `json:"name"`
	Label              string `json:"label"`
	ContentType        string `json:"content_type"`
	State              string `json:"state"`
	Size               int    `json:"size"`
	DownloadCount      int    `json:"download_count"`
	CreatedAt          string `json:"created_at"`
	UpdatedAt          string `json:"updated_at"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func load(client *http.Client, endpoint string, dest any) error {
	r, err := util.GetReleaseResponse(client, endpoint)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(dest)
}

func GetReleases(client *http.Client, repo string) ([]Release, error) {
	var list []Release
	err := load(client, "https://api.github.com/repos/"+repo+"/releases", &list)
	return list, err
}

func ReleaseURL(repo, tag string) string {
	endpoint := ReleaseTagURL(repo, url.PathEscape(tag))
	if tag == "latest" {
		endpoint = "https://api.github.com/repos/" + repo + "/releases/latest"
	}
	return endpoint
}

func GetRelease(client *http.Client, endpoint string) (Release, error) {
	var r Release
	err := load(client, endpoint, &r)
	return r, err
}
