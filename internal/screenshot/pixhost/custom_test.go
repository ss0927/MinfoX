package pixhost

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestPNG(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shot.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	file.Close()
	return path
}

func TestCustomHostCheveretoStyle(t *testing.T) {
	var gotField, gotKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		gotKey = r.FormValue("key")
		if _, _, err := r.FormFile("source"); err == nil {
			gotField = "source"
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status_code":200,"image":{"url":"https://img.example.com/a.png","thumb":{"url":"https://img.example.com/a.thumb.png"}}}`)
	}))
	defer server.Close()

	result, err := UploadImagesWithOptions(context.Background(), []string{writeTestPNG(t)}, nil, 0, UploadOptions{
		Provider: ProviderCustom,
		Custom:   CustomHostConfig{APIURL: server.URL, Key: "secret-key", FileField: "source", KeyMode: "form"},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotField != "source" || gotKey != "secret-key" {
		t.Fatalf("field=%q key=%q", gotField, gotKey)
	}
	if len(result.Items) != 1 || result.Items[0].URL != "https://img.example.com/a.png" || result.Items[0].ThumbnailURL != "https://img.example.com/a.thumb.png" {
		t.Fatalf("items=%+v", result.Items)
	}
	if strings.Contains(result.Logs, "secret-key") {
		t.Fatal("key leaked into logs")
	}
}

func TestCustomHostLskyStyleBearer(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		fmt.Fprint(w, `{"status":true,"data":{"links":{"url":"https://cdn.example.com/b.jpg","thumbnail_url":"https://cdn.example.com/b.thumb.jpg"}}}`)
	}))
	defer server.Close()

	result, err := UploadImagesWithOptions(context.Background(), []string{writeTestPNG(t)}, nil, 0, UploadOptions{
		Provider: ProviderCustom,
		Custom:   CustomHostConfig{APIURL: server.URL, Key: "tok123", KeyMode: "bearer"},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer tok123" {
		t.Fatalf("auth=%q", gotAuth)
	}
	if result.Output != "https://cdn.example.com/b.jpg" {
		t.Fatalf("output=%q", result.Output)
	}
}

func TestCustomHostEasyImagesStyle(t *testing.T) {
	var gotField, gotToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		gotToken = r.FormValue("token")
		if _, _, err := r.FormFile("image"); err == nil {
			gotField = "image"
		}
		fmt.Fprint(w, `{"result":"success","url":"https://img.example.com/d.png","thumb":"https://img.example.com/d.thumb.png"}`)
	}))
	defer server.Close()

	result, err := UploadImagesWithOptions(context.Background(), []string{writeTestPNG(t)}, nil, 0, UploadOptions{
		Provider: ProviderCustom,
		Custom:   CustomHostConfig{APIURL: server.URL, Key: "tok-easy", FileField: "image", KeyMode: "form", KeyField: "token", URLPath: "url"},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotField != "image" || gotToken != "tok-easy" {
		t.Fatalf("field=%q token=%q", gotField, gotToken)
	}
	if len(result.Items) != 1 || result.Items[0].URL != "https://img.example.com/d.png" || result.Items[0].ThumbnailURL != "https://img.example.com/d.thumb.png" {
		t.Fatalf("items=%+v", result.Items)
	}
}

func TestCustomHostExplicitURLPathAndArrayIndex(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"link":"https://x.example.com/c.png"}]}`)
	}))
	defer server.Close()
	result, err := UploadImagesWithOptions(context.Background(), []string{writeTestPNG(t)}, nil, 0, UploadOptions{
		Provider: ProviderCustom,
		Custom:   CustomHostConfig{APIURL: server.URL, URLPath: "data.0.link"},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "https://x.example.com/c.png" {
		t.Fatalf("output=%q", result.Output)
	}
}

func TestCustomHostErrorRedactsKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"bad key secret-key"}`)
	}))
	defer server.Close()
	result, err := UploadImagesWithOptions(context.Background(), []string{writeTestPNG(t)}, nil, 0, UploadOptions{
		Provider: ProviderCustom,
		Custom:   CustomHostConfig{APIURL: server.URL, Key: "secret-key"},
	}, nil, nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(result.Logs, "secret-key") {
		t.Fatalf("key leaked: %s", result.Logs)
	}
	if !strings.Contains(result.Logs, "HTTP 401") {
		t.Fatalf("logs missing status: %s", result.Logs)
	}
}

func TestNormalizeUploadOptionsValidation(t *testing.T) {
	if _, err := NormalizeUploadOptions(UploadOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := NormalizeUploadOptions(UploadOptions{Provider: "custom"}); err == nil {
		t.Fatal("expected missing API URL error")
	}
	if _, err := NormalizeUploadOptions(UploadOptions{Provider: "custom", Custom: CustomHostConfig{APIURL: "ftp://x"}}); err == nil {
		t.Fatal("expected scheme error")
	}
	options, err := NormalizeUploadOptions(UploadOptions{Provider: "custom", Custom: CustomHostConfig{APIURL: "https://img.example.com/api/upload"}})
	if err != nil {
		t.Fatal(err)
	}
	if options.Custom.FileField != "file" || options.Custom.KeyMode != "form" || options.Custom.KeyField != "key" {
		t.Fatalf("defaults=%+v", options.Custom)
	}
}
