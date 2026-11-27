package redmine

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
)

// DownloadAttachment streams one attachment to w and reports its stored name and byte count.
func (c *Client) DownloadAttachment(ctx context.Context, id int, w io.Writer) (string, int64, error) {
	// attachments#download looks the record up by id; the trailing filename is cosmetic.
	target := c.base + "/attachments/download/" + strconv.Itoa(id) + "/attachment"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", 0, fmt.Errorf("redmine: building request: %w", err)
	}
	req.Header.Set("X-Redmine-API-Key", c.key)
	req.Header.Set("Accept", "*/*")

	resp, err := c.hc.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("redmine: downloading attachment %d: %w", id, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		return "", 0, parseError(resp.StatusCode, body)
	}

	name := "attachment-" + strconv.Itoa(id) + ".bin"
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		name = params["filename"]
	}

	n, err := io.Copy(w, io.LimitReader(resp.Body, c.maxUpload+1))
	if err != nil {
		return name, n, fmt.Errorf("redmine: saving attachment %d: %w", id, err)
	}
	if n > c.maxUpload {
		return name, n, fmt.Errorf("redmine: attachment %d is above the %d byte limit", id, c.maxUpload)
	}
	return name, n, nil
}
