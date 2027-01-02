package web

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/pkg/logger"
)

func makeValidPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func makeValidJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 0, G: 128, B: 255, A: 255})
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, nil))
	return buf.Bytes()
}

func newMultipartUploadRequest(t *testing.T, fieldName, fileName string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(fieldName, fileName)
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, "/articles/upload_image", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func setupUploadTestRouter(t *testing.T, uploadDir string) (*gin.Engine, *ArticleHandler) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewArticleHandler(nil, nil, &logger.NopLogger{}, nil, nil, nil)
	h.SetImageUploader(NewLocalImageUploader(uploadDir))
	t.Cleanup(func() { h.SetImageUploader(nil) })

	r := gin.New()
	h.RegisterRoutes(r)
	return r, h
}

func TestArticleHandler_UploadImage_ValidPNGAndJPEG(t *testing.T) {
	urlPattern := regexp.MustCompile(`^/uploads/images/\d{6}/[0-9a-f-]{36}\.(png|jpg)$`)

	t.Run("valid PNG via file field", func(t *testing.T) {
		tmpDir := t.TempDir()
		r, _ := setupUploadTestRouter(t, tmpDir)
		pngData := makeValidPNG(t)

		req := newMultipartUploadRequest(t, "file", "../../evil.exe", pngData)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		var resp struct {
			Code int               `json:"code"`
			Msg  string            `json:"msg"`
			Data map[string]string `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, 0, resp.Code)
		assert.Equal(t, "OK", resp.Msg)

		gotURL := resp.Data["url"]
		assert.Regexp(t, urlPattern, gotURL)
		assert.True(t, strings.HasSuffix(gotURL, ".png"))

		rel := strings.TrimPrefix(gotURL, "/uploads/")
		savedPath := filepath.Join(tmpDir, filepath.FromSlash(rel))
		savedBytes, err := os.ReadFile(savedPath)
		require.NoError(t, err)
		assert.Equal(t, pngData, savedBytes)
	})

	t.Run("valid JPEG via fallback image field", func(t *testing.T) {
		tmpDir := t.TempDir()
		r, _ := setupUploadTestRouter(t, tmpDir)
		jpgData := makeValidJPEG(t)

		req := newMultipartUploadRequest(t, "image", "photo.jpeg", jpgData)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		var resp struct {
			Code int               `json:"code"`
			Msg  string            `json:"msg"`
			Data map[string]string `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, 0, resp.Code)
		assert.Equal(t, "OK", resp.Msg)

		gotURL := resp.Data["url"]
		assert.Regexp(t, urlPattern, gotURL)
		assert.True(t, strings.HasSuffix(gotURL, ".jpg"))

		rel := strings.TrimPrefix(gotURL, "/uploads/")
		savedBytes, err := os.ReadFile(filepath.Join(tmpDir, filepath.FromSlash(rel)))
		require.NoError(t, err)
		assert.Equal(t, jpgData, savedBytes)
	})
}

func TestArticleHandler_UploadImage_RejectsSpoofedSVGAndHTML(t *testing.T) {
	cases := []struct {
		name     string
		fileName string
		payload  []byte
	}{
		{
			name:     "spoofed png containing SVG script",
			fileName: "avatar.png",
			payload:  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		},
		{
			name:     "spoofed jpg containing HTML",
			fileName: "banner.jpg",
			payload:  []byte(`<!DOCTYPE html><html><body><script>alert('xss')</script></body></html>`),
		},
		{
			name:     "spoofed gif containing plain script",
			fileName: "pic.gif",
			payload:  []byte(`#!/bin/sh` + "\n" + `rm -rf /`),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			r, _ := setupUploadTestRouter(t, tmpDir)

			req := newMultipartUploadRequest(t, "file", tc.fileName, tc.payload)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)
			var resp Result
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
			assert.Equal(t, 4, resp.Code)

			entries, err := os.ReadDir(tmpDir)
			require.NoError(t, err)
			assert.Empty(t, entries, "rejected upload must not write anything to disk")
		})
	}
}

func TestArticleHandler_UploadImage_RejectsOversizedFile(t *testing.T) {
	tmpDir := t.TempDir()
	r, _ := setupUploadTestRouter(t, tmpDir)

	// Start with valid PNG header so size check—not MIME—triggers rejection.
	oversized := append(makeValidPNG(t), make([]byte, maxUploadImageBytes+1024)...)
	req := newMultipartUploadRequest(t, "file", "huge.png", oversized)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var resp Result
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, 4, resp.Code)
	assert.Contains(t, resp.Msg, "5MB")

	entries, err := os.ReadDir(tmpDir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestNewCOSImageUploaderFromEnv_FallsBackCleanlyWhenUnset(t *testing.T) {
	t.Setenv("COS_SECRET_ID", "")
	t.Setenv("COS_SECRET_KEY", "")
	t.Setenv("COS_BUCKET", "")
	t.Setenv("COS_REGION", "")

	assert.NotPanics(t, func() {
		uploader, ok := NewCOSImageUploaderFromEnv()
		assert.False(t, ok)
		assert.Nil(t, uploader)
	})

	tmpDir := t.TempDir()
	t.Setenv("WEBOOK_UPLOAD_DIR", tmpDir)
	resolved := resolveDefaultImageUploader()
	local, ok := resolved.(*LocalImageUploader)
	require.True(t, ok)
	assert.Equal(t, filepath.Clean(tmpDir), local.BaseDir)
}
