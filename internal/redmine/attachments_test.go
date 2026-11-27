package redmine

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDownloadAttachment(t *testing.T) {
	var (
		gotPath   string
		gotKey    string
		gotAccept string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("X-Redmine-API-Key")
		gotAccept = r.Header.Get("Accept")
		w.Header().Set("Content-Disposition", `attachment; filename="notes.txt"`)
		w.Write([]byte("line one\nline two\n"))
	}))
	defer srv.Close()

	c, err := New(srv.URL+"/redmine", "secret", time.Second, false, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	name, n, err := c.DownloadAttachment(context.Background(), 77, "notes.txt", &buf)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/redmine/attachments/download/77/notes.txt" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotKey != "secret" || gotAccept != "*/*" {
		t.Fatalf("headers: key=%q accept=%q", gotKey, gotAccept)
	}
	if name != "notes.txt" {
		t.Fatalf("name = %q", name)
	}
	if want := "line one\nline two\n"; buf.String() != want || n != int64(len(want)) {
		t.Fatalf("body = %q (%d bytes)", buf.String(), n)
	}
}

func TestDownloadAttachmentError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"not here"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "secret", time.Second, false, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = c.DownloadAttachment(context.Background(), 404, "gone.txt", &bytes.Buffer{})
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.HasPrefix(err.Error(), "redmine: 404") || !strings.Contains(err.Error(), "not here") {
		t.Fatalf("error = %q", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("error leaks the key: %q", err)
	}
}

func TestDownloadAttachmentAboveLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, 8))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "k", time.Second, false, 4)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, _, err := c.DownloadAttachment(context.Background(), 9, "big.bin", &buf); err == nil || !strings.Contains(err.Error(), "above the 4 byte limit") {
		t.Fatalf("error = %v", err)
	}
}
