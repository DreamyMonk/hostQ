// Package remote knows the places outside the server where backups can go, and the
// program (rclone) that brings them there.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type Dest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"` // s3 | r2 | gdrive | onedrive
	Bucket      string `json:"bucket,omitempty"`
	Folder      string `json:"folder,omitempty"`
	Endpoint    string `json:"endpoint,omitempty"` // shown in the UI; not secret
	Created     string `json:"created"`
	LastTest    string `json:"lastTest,omitempty"`
	LastTestOK  bool   `json:"lastTestOk,omitempty"`
	LastTestMsg string `json:"lastTestMsg,omitempty"`
}

// Backup is one off-site copy.
type Backup struct {
	Name    string
	Size    string
	ModTime string
}

var destTypeLabels = map[string]string{
	"s3":       "Amazon S3 / S3-compatible",
	"r2":       "Cloudflare R2",
	"gdrive":   "Google Drive",
	"onedrive": "Microsoft OneDrive",
}

func (d Dest) TypeLabel() string { return destTypeLabels[d.Type] }

// Where shows the destination's base location (no secrets).
func (d Dest) Where() string {
	switch d.Type {
	case "s3", "r2":
		return strings.Trim(d.Bucket+"/"+strings.Trim(d.Folder, "/"), "/")
	}
	if f := strings.Trim(d.Folder, "/"); f != "" {
		return f
	}
	return "/"
}

func Name(id string) string { return "hq_" + id }

// basePath is the rclone path of the destination root, e.g. "hq_ab12:bucket/folder".
func (d Dest) BasePath() string {
	p := strings.Trim(d.Folder, "/")
	if d.Type == "s3" || d.Type == "r2" {
		p = strings.Trim(d.Bucket+"/"+p, "/")
	}
	return Name(d.ID) + ":" + p
}

func (d Dest) SitePath(domain string) string {
	b := d.BasePath()
	if strings.HasSuffix(b, ":") {
		return b + domain
	}
	return b + "/" + domain
}

var reKeyID = regexp.MustCompile(`^[A-Za-z0-9_+/=-]{8,128}$`)

var reBucket = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

var reRegion = regexp.MustCompile(`^[a-z0-9-]{0,32}$`)

var reAccountID = regexp.MustCompile(`^[a-f0-9]{32}$`)

var reFolder = regexp.MustCompile(`^[A-Za-z0-9._ /-]{0,200}$`)

var reEndpoint = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?/?$`)

var reDestName = regexp.MustCompile(`^[\p{L}\p{N} ._()/-]{1,60}$`)

func cleanFolder(f string) (string, error) {
	f = strings.Trim(strings.TrimSpace(f), "/")
	if !reFolder.MatchString(f) {
		return "", errors.New("folder may only use letters, numbers, spaces, . _ - and /")
	}
	for _, part := range strings.Split(f, "/") {
		if part == ".." || part == "." {
			return "", errors.New("folder may not contain . or .. segments")
		}
	}
	return f, nil
}

// cleanOAuthToken accepts the JSON printed by `rclone authorize` (possibly
// wrapped in the "Paste the following into your remote machine --->" banner)
// and returns it compacted onto one line, plus the access token.
func cleanOAuthToken(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "{"); i >= 0 {
		if j := strings.LastIndex(raw, "}"); j > i {
			raw = raw[i : j+1]
		}
	}
	var tok map[string]any
	if err := json.Unmarshal([]byte(raw), &tok); err != nil {
		return "", "", errors.New("the token is not valid JSON — paste the full {…} block rclone authorize printed")
	}
	access, _ := tok["access_token"].(string)
	refresh, _ := tok["refresh_token"].(string)
	if access == "" || refresh == "" {
		return "", "", errors.New("the token must contain access_token and refresh_token")
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(raw)); err != nil {
		return "", "", err
	}
	return buf.String(), access, nil
}

// OneDriveLookup asks Microsoft Graph which drive the token belongs to; rclone
// needs drive_id and drive_type and would otherwise prompt for them.
var OneDriveLookup = func(accessToken string) (id, kind string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://graph.microsoft.com/v1.0/me/drive", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("could not reach Microsoft Graph: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("Microsoft rejected the token (HTTP %d) — run rclone authorize \"onedrive\" again and paste the new token", resp.StatusCode)
	}
	var d struct {
		ID        string `json:"id"`
		DriveType string `json:"driveType"`
	}
	if json.Unmarshal(body, &d) != nil || d.ID == "" {
		return "", "", errors.New("unexpected response from Microsoft Graph")
	}
	return d.ID, d.DriveType, nil
}

// Input is the add-destination form.
type Input struct {
	Name, Type, Folder                 string
	AccessKey, SecretKey, Region       string
	Bucket, Endpoint, AccountID, Token string
}

// Build validates input and returns the stored record plus the rclone
// section for it. Pure apart from the OneDrive drive lookup.
func Build(in Input, id string) (Dest, map[string]string, error) {
	d := Dest{ID: id, Name: strings.TrimSpace(in.Name), Type: in.Type, Created: time.Now().Format(time.RFC3339)}
	if d.Name == "" {
		d.Name = destTypeLabels[in.Type]
	}
	if !reDestName.MatchString(d.Name) {
		return d, nil, errors.New("name may use letters, numbers, spaces and . _ ( ) / -")
	}
	folder, err := cleanFolder(in.Folder)
	if err != nil {
		return d, nil, err
	}
	d.Folder = folder
	kv := map[string]string{}
	trim := strings.TrimSpace
	switch in.Type {
	case "s3", "r2":
		ak, sk, bucket := trim(in.AccessKey), trim(in.SecretKey), trim(in.Bucket)
		if !reKeyID.MatchString(ak) || !reKeyID.MatchString(sk) {
			return d, nil, errors.New("enter a valid access key ID and secret access key")
		}
		if !reBucket.MatchString(bucket) {
			return d, nil, errors.New("enter a valid bucket name (lowercase letters, numbers, dots and dashes)")
		}
		d.Bucket = bucket
		kv["type"] = "s3"
		kv["access_key_id"] = ak
		kv["secret_access_key"] = sk
		if in.Type == "r2" {
			acct := strings.ToLower(trim(in.AccountID))
			if !reAccountID.MatchString(acct) {
				return d, nil, errors.New("enter your Cloudflare account ID (32 hex characters, shown in the R2 dashboard)")
			}
			kv["provider"] = "Cloudflare"
			kv["region"] = "auto"
			kv["endpoint"] = "https://" + acct + ".r2.cloudflarestorage.com"
			kv["no_check_bucket"] = "true" // object-scoped R2 tokens can't create buckets
			d.Endpoint = kv["endpoint"]
		} else {
			region := trim(in.Region)
			if region == "" {
				region = "us-east-1"
			}
			if !reRegion.MatchString(region) {
				return d, nil, errors.New("enter a valid region such as us-east-1")
			}
			kv["region"] = region
			kv["provider"] = "AWS"
			if ep := trim(in.Endpoint); ep != "" {
				if !reEndpoint.MatchString(ep) {
					return d, nil, errors.New("endpoint must look like https://s3.example.com")
				}
				kv["provider"] = "Other"
				kv["endpoint"] = ep
				d.Endpoint = ep
			}
			kv["no_check_bucket"] = "true"
		}
	case "gdrive", "onedrive":
		tok, access, err := cleanOAuthToken(in.Token)
		if err != nil {
			return d, nil, err
		}
		kv["token"] = tok
		if in.Type == "gdrive" {
			kv["type"] = "drive"
			kv["scope"] = "drive"
		} else {
			kv["type"] = "onedrive"
			id, kind, err := OneDriveLookup(access)
			if err != nil {
				return d, nil, err
			}
			kv["drive_id"] = id
			kv["drive_type"] = kind
		}
		if d.Folder == "" {
			d.Folder = "hostq-backups"
		}
	default:
		return d, nil, errors.New("choose a storage type")
	}
	if d.Folder == "" && (in.Type == "s3" || in.Type == "r2") {
		d.Folder = "hostq-backups"
	}
	vals := []string{}
	for _, v := range kv {
		vals = append(vals, v)
	}
	if err := noNewline(vals...); err != nil {
		return d, nil, err
	}
	return d, kv, nil
}

var BackupNameRe = regexp.MustCompile(`^[a-z0-9.-]+-\d{4}-\d{2}-\d{2}-\d{6}\.zip$`)
