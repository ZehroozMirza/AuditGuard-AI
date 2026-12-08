// Package integrations contains the server-side n8n transport. It never logs
// webhook URLs, secrets, documents or untrusted workflow responses.
package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strings"
	"time"
)

const maxResponse = 4 << 20

var ErrUnconfigured = errors.New("webhook is not configured")
var ErrUnavailable = errors.New("webhook is unavailable")
var ErrBadResponse = errors.New("invalid webhook response")

type Client struct {
	client    *http.Client
	secret    string
	urls      map[string]string
	allowHTTP bool
}
type Config struct {
	Timeout   time.Duration
	Secret    string
	URLs      map[string]string
	AllowHTTP bool
}

func New(c Config) *Client {
	if c.Timeout <= 0 {
		c.Timeout = 300 * time.Second
	}
	urls := make(map[string]string, len(c.URLs))
	for k, v := range c.URLs {
		urls[k] = v
	}
	return &Client{client: &http.Client{Timeout: c.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, secret: c.Secret, urls: urls, allowHTTP: c.AllowHTTP}
}
func (c *Client) Configured(name string) bool { return c.urls[name] != "" }
func (c *Client) endpoint(name string) (string, error) {
	value := c.urls[name]
	if value == "" {
		return "", ErrUnconfigured
	}
	u, e := url.Parse(value)
	if e != nil || u.Host == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && !(c.allowHTTP && u.Scheme == "http")) {
		return "", ErrUnconfigured
	}
	return u.String(), nil
}
func (c *Client) post(ctx context.Context, name, contentType string, body io.Reader, out any) error {
	u, e := c.endpoint(name)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, u, body)
	if e != nil {
		return ErrUnavailable
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	if c.secret != "" {
		req.Header.Set("X-Webhook-Secret", c.secret)
	}
	res, e := c.client.Do(req)
	if e != nil {
		return ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return ErrUnavailable
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if e != nil || len(b) > maxResponse {
		return ErrBadResponse
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e = d.Decode(out); e != nil {
		return ErrBadResponse
	}
	var extra any
	if e = d.Decode(&extra); e != io.EOF {
		return ErrBadResponse
	}
	return nil
}

// JSON sends an explicit server-constructed payload and decodes exactly one bounded JSON response.
func (c *Client) JSON(ctx context.Context, name string, payload, out any) error {
	b, e := json.Marshal(payload)
	if e != nil {
		return fmt.Errorf("encode request: %w", e)
	}
	return c.post(ctx, name, "application/json", bytes.NewReader(b), out)
}

// Invoice sends the actual document and server-derived identity as multipart data.
// A workflow token is conveyed separately from the webhook authentication secret.
func (c *Client) Invoice(ctx context.Context, name, filename string, file []byte, fields map[string]string, out any) error {
	if len(file) == 0 {
		return errors.New("empty document")
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	filename = filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	contentType := http.DetectContentType(file)
	extensions := map[string]string{"image/webp": ".webp", "image/png": ".png", "image/jpeg": ".jpg", "application/pdf": ".pdf"}
	if ext := extensions[contentType]; ext != "" && !strings.EqualFold(filepath.Ext(filename), ext) && !(contentType == "image/jpeg" && strings.EqualFold(filepath.Ext(filename), ".jpeg")) {
		filename = strings.TrimSuffix(filename, filepath.Ext(filename)) + ext
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": filename}))
	header.Set("Content-Type", contentType)
	f, e := w.CreatePart(header)
	if e != nil {
		return e
	}
	if _, e = f.Write(file); e != nil {
		return e
	}
	for _, k := range []string{"request_id", "user_id", "business_id", "source", "purchase_order_id", "workflow_token", "ticket_id", "title", "description"} {
		if v := fields[k]; v != "" {
			if e = w.WriteField(k, v); e != nil {
				return e
			}
		}
	}
	if e = w.Close(); e != nil {
		return e
	}
	return c.post(ctx, name, w.FormDataContentType(), &b, out)
}
