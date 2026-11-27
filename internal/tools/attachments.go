package tools

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"redmine-mcp/internal/format"
)

type readAttachmentIn struct {
	ID       int    `json:"attachment_id" jsonschema:"attachment id shown by get_issue"`
	Filename string `json:"filename" jsonschema:"attachment filename exactly as get_issue shows it; Redmine rejects a mismatch with 404"`
}

// inlineMax is how much of a text attachment is inlined; the bytes are always saved either way.
const inlineMax = 256 << 10

func (d *Deps) readAttachment(ctx context.Context, in readAttachmentIn) (string, error) {
	if in.ID <= 0 {
		return "", fmt.Errorf("attachment_id is required")
	}
	if in.Filename == "" {
		return "", fmt.Errorf("filename is required (copy it from get_issue)")
	}
	dir, err := attachmentDir(d)
	if err != nil {
		return "", err
	}

	tmp, err := os.CreateTemp(dir, ".att-*")
	if err != nil {
		return "", fmt.Errorf("staging attachment %d: %w", in.ID, err)
	}
	name, n, err := d.C.DownloadAttachment(ctx, in.ID, in.Filename, tmp)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return "", err
	}

	saved := filepath.Join(dir, strconv.Itoa(in.ID)+"-"+filepath.Base(name))
	if err := os.Rename(tmp.Name(), saved); err != nil {
		_ = os.Remove(tmp.Name())
		return "", fmt.Errorf("staging attachment %d: %w", in.ID, err)
	}

	ctype := sniffType(saved)
	var b strings.Builder
	fmt.Fprintf(&b, "name: %s\n", name)
	fmt.Fprintf(&b, "size: %s\n", format.Size(n))
	fmt.Fprintf(&b, "saved: %s\n", saved)
	fmt.Fprintf(&b, "type: %s\n", ctype)

	if n <= inlineMax && isText(name, ctype) {
		body, err := os.ReadFile(saved)
		if err != nil {
			return "", fmt.Errorf("reading attachment %d: %w", in.ID, err)
		}
		b.WriteString("---\n")
		b.Write(body)
	}
	return b.String(), nil
}

// attachmentDir is the staging directory: under the HTTP upload dir when staging exists, a
// throwaway dir on stdio. Never a bare /tmp path: the service has a private /tmp namespace.
func attachmentDir(d *Deps) (string, error) {
	dir := ""
	if d.Upload.Dir() != "" {
		dir = filepath.Join(d.Upload.Dir(), "dl")
	} else {
		var err error
		if dir, err = os.MkdirTemp("", "redmine-att-"); err != nil {
			return "", fmt.Errorf("staging attachment: %w", err)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("staging directory %s: %w", dir, err)
	}
	return dir, nil
}

func sniffType(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "application/octet-stream"
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	return http.DetectContentType(head[:n])
}

var textExt = map[string]bool{
	".txt": true, ".log": true, ".md": true, ".csv": true, ".json": true, ".xml": true,
	".conf": true, ".ini": true, ".diff": true, ".patch": true, ".yaml": true, ".yml": true,
	".sh": true,
}

// isText decides whether the body goes inline: the sniffed type or a known plain-text extension.
func isText(name, ctype string) bool {
	mt, _, _ := mime.ParseMediaType(ctype)
	return strings.HasPrefix(mt, "text/") || textExt[strings.ToLower(filepath.Ext(name))]
}
