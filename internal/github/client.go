package github

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const apiBase = "https://api.github.com"

type Credentials struct {
	Token    string `json:"token"`
	Username string `json:"username,omitempty"`
}

type Client struct {
	Token string
	HTTP  *http.Client
}

type User struct {
	Login string `json:"login"`
}

type Repo struct {
	FullName string `json:"full_name"`
	SSHURL   string `json:"ssh_url"`
	CloneURL string `json:"clone_url"`
	HTMLURL  string `json:"html_url"`
}

type WorkflowRun struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Status       string `json:"status"`
	Conclusion   string `json:"conclusion"`
	DisplayTitle string `json:"display_title"`
	HTMLURL      string `json:"html_url"`
	HeadBranch   string `json:"head_branch"`
	HeadSHA      string `json:"head_sha"`
	CreatedAt    string `json:"created_at"`
}

type Artifact struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	ArchiveDownloadURL string `json:"archive_download_url"`
	Expired            bool   `json:"expired"`
}

type Job struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Conclusion string `json:"conclusion"`
}

func CredentialsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "zerotex", "credentials.json"), nil
}

func SaveToken(token, username string) error {
	path, err := CredentialsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(Credentials{Token: token, Username: username}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func LoadToken() (Credentials, error) {
	if env := strings.TrimSpace(os.Getenv("ZEROTEX_TOKEN")); env != "" {
		return Credentials{Token: env}, nil
	}
	if env := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); env != "" {
		return Credentials{Token: env}, nil
	}
	path, err := CredentialsPath()
	if err == nil {
		if raw, err := os.ReadFile(path); err == nil {
			var creds Credentials
			if json.Unmarshal(raw, &creds) == nil && strings.TrimSpace(creds.Token) != "" {
				return creds, nil
			}
		}
	}
	return Credentials{}, errors.New("not authenticated: run 'zerotex auth login' (or set ZEROTEX_TOKEN)")
}

func TokenFromGHCLI() (string, error) {
	out, err := exec.Command("gh", "auth", "token").Output()
	if err != nil {
		return "", fmt.Errorf("gh auth token failed: %w", err)
	}
	tok := strings.TrimSpace(string(out))
	if tok == "" {
		return "", errors.New("gh returned empty token")
	}
	return tok, nil
}

func NewClient(token string) *Client {
	return &Client{
		Token: token,
		HTTP:  &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *Client) doJSON(method, endpoint string, body any, out any) error {
	var reqBody io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, apiBase+endpoint, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("GitHub API %s %s -> %d: %s", method, endpoint, resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}

func (c *Client) GetUser() (User, error) {
	var u User
	err := c.doJSON("GET", "/user", nil, &u)
	return u, err
}

func (c *Client) CreateRepo(name string, private bool, description string) (Repo, error) {
	payload := map[string]any{
		"name":        name,
		"private":     private,
		"description": description,
		"auto_init":   false,
	}
	var r Repo
	err := c.doJSON("POST", "/user/repos", payload, &r)
	return r, err
}

func (c *Client) ListRuns(owner, repo, branch, workflowFile string, perPage int) ([]WorkflowRun, error) {
	if perPage <= 0 {
		perPage = 10
	}
	q := url.Values{}
	q.Set("per_page", fmt.Sprintf("%d", perPage))
	if branch != "" {
		q.Set("branch", branch)
	}

	var endpoint string
	if workflowFile != "" {
		wfName := filepath.Base(workflowFile)
		endpoint = fmt.Sprintf("/repos/%s/%s/actions/workflows/%s/runs?%s", owner, repo, url.PathEscape(wfName), q.Encode())
	} else {
		endpoint = fmt.Sprintf("/repos/%s/%s/actions/runs?%s", owner, repo, q.Encode())
	}

	var res struct {
		WorkflowRuns []WorkflowRun `json:"workflow_runs"`
	}
	if err := c.doJSON("GET", endpoint, nil, &res); err != nil {
		return nil, err
	}
	return res.WorkflowRuns, nil
}

func (c *Client) DownloadArtifact(owner, repo string, runID int64, artifactName, outDir, localSrcDir string, rewriteSyncTeX bool) ([]string, error) {
	endpoint := fmt.Sprintf("/repos/%s/%s/actions/runs/%d/artifacts", owner, repo, runID)
	var res struct {
		Artifacts []Artifact `json:"artifacts"`
	}
	if err := c.doJSON("GET", endpoint, nil, &res); err != nil {
		return nil, err
	}

	var target *Artifact
	for i := range res.Artifacts {
		if res.Artifacts[i].Name == artifactName && !res.Artifacts[i].Expired {
			target = &res.Artifacts[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("artifact %q not found on run #%d", artifactName, runID)
	}

	req, err := http.NewRequest("GET", target.ArchiveDownloadURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("download artifact zip -> %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	zipBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("open artifact zip: %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}

	var written []string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		cleanRel := filepath.Clean(f.Name)
		if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			continue
		}
		dst := filepath.Join(outDir, cleanRel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}

		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}

		if rewriteSyncTeX && strings.HasSuffix(dst, ".synctex.gz") && localSrcDir != "" {
			if updated, err := rewriteSyncTeXGzip(content, localSrcDir); err == nil {
				content = updated
			}
		}

		if err := os.WriteFile(dst, content, 0o644); err != nil {
			return nil, err
		}
		written = append(written, dst)
	}
	if len(written) == 0 {
		return nil, fmt.Errorf("artifact %q was empty", artifactName)
	}
	return written, nil
}

func rewriteSyncTeXGzip(gzBytes []byte, localSrcDir string) ([]byte, error) {
	gr, err := gzip.NewReader(bytes.NewReader(gzBytes))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(gr)
	gr.Close()
	if err != nil {
		return nil, err
	}

	absLocal, err := filepath.Abs(localSrcDir)
	if err != nil {
		absLocal = localSrcDir
	}
	localSlash := filepath.ToSlash(absLocal)
	srcBase := regexp.QuoteMeta(filepath.Base(absLocal))
	re := regexp.MustCompile(`/home/runner/work/[^/]+/[^/]+/` + srcBase)
	updated := re.ReplaceAll(raw, []byte(localSlash))
	if bytes.Equal(updated, raw) {
		return gzBytes, nil
	}

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	if _, err := gw.Write(updated); err != nil {
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (c *Client) GetFailedJobLogs(owner, repo string, runID int64, tailLines int) (string, error) {
	endpoint := fmt.Sprintf("/repos/%s/%s/actions/runs/%d/jobs", owner, repo, runID)
	var res struct {
		Jobs []Job `json:"jobs"`
	}
	if err := c.doJSON("GET", endpoint, nil, &res); err != nil {
		return "", err
	}

	var jobID int64
	for _, j := range res.Jobs {
		if j.Conclusion == "failure" {
			jobID = j.ID
			break
		}
	}
	if jobID == 0 && len(res.Jobs) > 0 {
		jobID = res.Jobs[0].ID
	}
	if jobID == 0 {
		return "", fmt.Errorf("no jobs found for run #%d", runID)
	}

	logURL := fmt.Sprintf("%s/repos/%s/%s/actions/jobs/%d/logs", apiBase, owner, repo, jobID)
	req, err := http.NewRequest("GET", logURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("fetch job logs -> %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	lines := strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n")
	if tailLines > 0 && len(lines) > tailLines {
		lines = lines[len(lines)-tailLines:]
	}
	return strings.Join(lines, "\n"), nil
}

// DeviceFlowLogin performs GitHub OAuth 2.0 Device Flow authentication.
func DeviceFlowLogin(clientID string) (string, error) {
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("scope", "repo workflow")

	req, _ := http.NewRequest("POST", "https://github.com/login/device/code", strings.NewReader(form.Encode()))
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	httpClient := &http.Client{Timeout: 30 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var dc struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
		Error           string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dc); err != nil {
		return "", err
	}
	if dc.Error != "" {
		return "", fmt.Errorf("device flow error: %s", dc.Error)
	}
	if dc.Interval <= 0 {
		dc.Interval = 5
	}

	fmt.Printf("Open %s and enter code: %s\n", dc.VerificationURI, dc.UserCode)
	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(time.Duration(dc.Interval) * time.Second)
		pollForm := url.Values{}
		pollForm.Set("client_id", clientID)
		pollForm.Set("device_code", dc.DeviceCode)
		pollForm.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")

		preq, _ := http.NewRequest("POST", "https://github.com/login/oauth/access_token", strings.NewReader(pollForm.Encode()))
		preq.Header.Set("Accept", "application/json")
		preq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		presp, err := httpClient.Do(preq)
		if err != nil {
			continue
		}
		var tok struct {
			AccessToken string `json:"access_token"`
			Error       string `json:"error"`
		}
		_ = json.NewDecoder(presp.Body).Decode(&tok)
		presp.Body.Close()

		if tok.AccessToken != "" {
			return tok.AccessToken, nil
		}
		switch tok.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			dc.Interval += 5
		case "":
			continue
		default:
			return "", fmt.Errorf("oauth failed: %s", tok.Error)
		}
	}
	return "", errors.New("device flow timed out")
}
