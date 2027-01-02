package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/pkg/logger"
)

const (
	maxUploadImageBytes     = 5 << 20 // 5 MiB
	defaultUploadDir        = "./uploads"
	defaultUploadURLPrefix  = "/uploads"
	uploadRequestOverhead   = 1 << 20 // 1 MiB for multipart headers/boundaries
	imageUploadWriteTimeout = 15 * time.Second
)

var allowedImageMIMEExt = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// ImageUploader 定义富文本图片存储策略，便于替换本地存储与对象存储（S3/COS）。
type ImageUploader interface {
	Upload(ctx context.Context, key string, contentType string, data []byte) (string, error)
}

var articleImageUploaders sync.Map // map[*ArticleHandler]ImageUploader

// SetImageUploader 为当前 ArticleHandler 注入自定义图片存储实现；传 nil 则恢复默认解析策略。
func (h *ArticleHandler) SetImageUploader(u ImageUploader) {
	if h == nil {
		return
	}
	if u == nil {
		articleImageUploaders.Delete(h)
		return
	}
	articleImageUploaders.Store(h, u)
}

func (h *ArticleHandler) getImageUploader() ImageUploader {
	if h != nil {
		if v, ok := articleImageUploaders.Load(h); ok {
			if u, ok := v.(ImageUploader); ok && u != nil {
				return u
			}
		}
	}
	return resolveDefaultImageUploader()
}

// ResolveUploadDir 解析本地图片存储根目录：优先环境变量 WEBOOK_UPLOAD_DIR，其次配置 web.upload_dir，默认 ./uploads。
func ResolveUploadDir() string {
	if dir := strings.TrimSpace(os.Getenv("WEBOOK_UPLOAD_DIR")); dir != "" {
		return filepath.Clean(dir)
	}
	if dir := strings.TrimSpace(viper.GetString("web.upload_dir")); dir != "" {
		return filepath.Clean(dir)
	}
	return defaultUploadDir
}

func resolveDefaultImageUploader() ImageUploader {
	if cosUploader, ok := NewCOSImageUploaderFromEnv(); ok {
		return cosUploader
	}
	return NewLocalImageUploader(ResolveUploadDir())
}

// LocalImageUploader 将图片安全写入本地目录并返回 /uploads/... 相对 URL。
type LocalImageUploader struct {
	BaseDir   string
	URLPrefix string
}

func NewLocalImageUploader(baseDir string) *LocalImageUploader {
	dir := strings.TrimSpace(baseDir)
	if dir == "" {
		dir = defaultUploadDir
	}
	return &LocalImageUploader{
		BaseDir:   filepath.Clean(dir),
		URLPrefix: defaultUploadURLPrefix,
	}
}

func (u *LocalImageUploader) Upload(_ context.Context, key string, _ string, data []byte) (string, error) {
	cleanKey, err := sanitizeUploadKey(key)
	if err != nil {
		return "", err
	}
	baseDir := strings.TrimSpace(u.BaseDir)
	if baseDir == "" {
		baseDir = defaultUploadDir
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	targetPath := filepath.Join(absBase, filepath.FromSlash(cleanKey))
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid upload target path")
	}
	if err := os.MkdirAll(filepath.Dir(absTarget), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(absTarget, data, 0o644); err != nil {
		return "", err
	}
	prefix := strings.TrimRight(strings.TrimSpace(u.URLPrefix), "/")
	if prefix == "" {
		prefix = defaultUploadURLPrefix
	}
	return prefix + "/" + cleanKey, nil
}

func sanitizeUploadKey(key string) (string, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(key), "\\", "/")
	clean := path.Clean("/" + normalized)
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." || strings.Contains(clean, "..") {
		return "", fmt.Errorf("invalid upload key: %q", key)
	}
	return clean, nil
}

// COSImageUploader 通过 S3 兼容协议对接腾讯云 COS（或任意 S3 对象存储）。
type COSImageUploader struct {
	client        *s3.S3
	bucket        string
	publicBaseURL string
}

// NewCOSImageUploaderFromEnv 当 COS_SECRET_ID/COS_SECRET_KEY/COS_BUCKET/COS_REGION 全部配置时返回 COS 上传器；
// 任意缺失或初始化失败时静默回退到本地存储，绝不 panic。
func NewCOSImageUploaderFromEnv() (ImageUploader, bool) {
	secretID := strings.TrimSpace(os.Getenv("COS_SECRET_ID"))
	secretKey := strings.TrimSpace(os.Getenv("COS_SECRET_KEY"))
	bucket := strings.TrimSpace(os.Getenv("COS_BUCKET"))
	region := strings.TrimSpace(os.Getenv("COS_REGION"))
	if secretID == "" || secretKey == "" || bucket == "" || region == "" {
		return nil, false
	}

	endpoint := strings.TrimSpace(os.Getenv("COS_ENDPOINT"))
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://cos.%s.myqcloud.com", region)
	}
	publicBase := strings.TrimRight(strings.TrimSpace(os.Getenv("COS_PUBLIC_BASE_URL")), "/")
	if publicBase == "" {
		publicBase = fmt.Sprintf("https://%s.cos.%s.myqcloud.com", bucket, region)
	}

	sess, err := session.NewSession(&aws.Config{
		Region:           aws.String(region),
		Endpoint:         aws.String(endpoint),
		Credentials:      credentials.NewStaticCredentials(secretID, secretKey, ""),
		S3ForcePathStyle: aws.Bool(false),
	})
	if err != nil {
		return nil, false
	}
	return &COSImageUploader{
		client:        s3.New(sess),
		bucket:        bucket,
		publicBaseURL: publicBase,
	}, true
}

func (u *COSImageUploader) Upload(ctx context.Context, key string, contentType string, data []byte) (string, error) {
	cleanKey, err := sanitizeUploadKey(key)
	if err != nil {
		return "", err
	}
	_, err = u.client.PutObjectWithContext(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(u.bucket),
		Key:         aws.String(cleanKey),
		Body:        bytes.NewReader(data),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return "", err
	}
	return u.publicBaseURL + "/" + cleanKey, nil
}

// UploadImage 接收富文本编辑器上传的图片，校验体积与真实 MIME 后落盘/入对象存储并返回可访问 URL。
func (h *ArticleHandler) UploadImage(ctx *gin.Context) {
	if ctx.Request != nil && ctx.Request.Body != nil {
		ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxUploadImageBytes+uploadRequestOverhead)
	}

	fileHeader, err := ctx.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "图片大小不能超过 5MB"})
			return
		}
		fileHeader, err = ctx.FormFile("image")
		if err != nil {
			if errors.As(err, &maxBytesErr) {
				ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "图片大小不能超过 5MB"})
				return
			}
			ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "请选择要上传的图片"})
			return
		}
	}

	if fileHeader.Size > maxUploadImageBytes {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "图片大小不能超过 5MB"})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "读取图片失败"})
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadImageBytes+1))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "图片大小不能超过 5MB"})
			return
		}
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "读取图片失败"})
		return
	}
	if len(data) == 0 {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "图片内容不能为空"})
		return
	}
	if len(data) > maxUploadImageBytes {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "图片大小不能超过 5MB"})
		return
	}

	sniff := data
	if len(sniff) > 512 {
		sniff = sniff[:512]
	}
	contentType := http.DetectContentType(sniff)
	ext, allowed := allowedImageMIMEExt[contentType]
	if !allowed {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "仅支持 PNG、JPEG、GIF、WebP 格式图片"})
		return
	}

	key := path.Join("images", time.Now().Format("200601"), uuid.NewString()+ext)
	baseCtx := context.Background()
	if ctx.Request != nil {
		baseCtx = ctx.Request.Context()
	}
	uploadCtx, cancel := context.WithTimeout(baseCtx, imageUploadWriteTimeout)
	defer cancel()

	url, err := h.getImageUploader().Upload(uploadCtx, key, contentType, data)
	if err != nil {
		if h.l != nil {
			h.l.Error("上传文章图片失败", logger.String("key", key), logger.Error(err))
		}
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "图片上传失败"})
		return
	}

	ctx.JSON(http.StatusOK, Result{
		Code: 0,
		Msg:  "OK",
		Data: map[string]string{
			"url": url,
		},
	})
}
