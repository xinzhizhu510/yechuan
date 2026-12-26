// Package cosstore 封装腾讯云标准 COS 私有桶对象的读写。
package cosstore

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/tencentyun/cos-go-sdk-v5"
)

const maxObjectSize = 32 << 20 // 单个对象最大为一份原始导入包。

var (
	bucketName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?-[0-9]+$`)
	regionName = regexp.MustCompile(`^[a-z]{2}(-[a-z0-9]+)+$`)
	credential = regexp.MustCompile(`^[!-~]+$`)
	errObject  = errors.New("COS 对象路径或大小无效")
	errRequest = errors.New("COS 对象请求失败")
)

type Client struct {
	sdk *cos.Client
}

func New(bucket, region, secretID, secretKey, sessionToken string) (*Client, error) {
	return newClient(bucket, region, secretID, secretKey, sessionToken, http.DefaultTransport)
}

func newClient(bucket, region, secretID, secretKey, sessionToken string, transport http.RoundTripper) (*Client, error) {
	if len(bucket) > 63 || !bucketName.MatchString(bucket) {
		return nil, errors.New("COS 存储桶名称应包含数字 APPID")
	}
	if len(region) > 63 || !regionName.MatchString(region) {
		return nil, errors.New("COS 地域格式无效")
	}
	if !credential.MatchString(secretID) || !credential.MatchString(secretKey) || sessionToken != "" && !credential.MatchString(sessionToken) {
		return nil, errors.New("COS 访问密钥或临时令牌配置无效")
	}
	endpoint := &url.URL{Scheme: "https", Host: bucket + ".cos." + region + ".myqcloud.com"}
	sdk := cos.NewClient(&cos.BaseURL{BucketURL: endpoint}, &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &cos.AuthorizationTransport{
			SecretID: secretID, SecretKey: secretKey, SessionToken: sessionToken,
			Transport: responseTransport{transport},
		},
	})
	// 限制单次事务中的网络等待，保留 SDK 的上传 CRC64 校验。
	sdk.Conf.RetryOpt = cos.RetryOptions{Count: 1}
	return &Client{sdk: sdk}, nil
}

type responseTransport struct{ http.RoundTripper }

func (t responseTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := t.RoundTripper.RoundTrip(r)
	// SDK 会完整读取并解析错误正文。这里只需要状态码，避免大响应和私密信息进入错误。
	if err == nil && resp.StatusCode/100 != 2 {
		resp.Body.Close()
		resp.Body = http.NoBody
	}
	return resp, err
}

func validKey(key string) bool {
	return key != "." && len(key) <= 1024 && fs.ValidPath(key) && !strings.ContainsAny(key, "\\\x00")
}

// SDK 原始错误可能包含完整请求地址或响应头，禁止透传到业务层。
func requestError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errRequest
}

func (c *Client) Put(ctx context.Context, key string, data []byte) error {
	if !validKey(key) || len(data) > maxObjectSize {
		return errObject
	}
	_, err := c.sdk.Object.Put(ctx, key, bytes.NewReader(data), &cos.ObjectPutOptions{
		ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{ContentType: "application/octet-stream"},
	})
	return requestError(ctx, err)
}

func (c *Client) Get(ctx context.Context, key string, size int64) ([]byte, error) {
	if !validKey(key) || size < 0 || size > maxObjectSize {
		return nil, errObject
	}
	resp, err := c.sdk.Object.Get(ctx, key, nil)
	if err != nil {
		return nil, requestError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.ContentLength >= 0 && resp.ContentLength != size {
		return nil, errRequest
	}
	// 即使分块传输没有 Content-Length，也最多按元数据大小读完后再检查一个字节。
	data := make([]byte, size)
	if _, err := io.ReadFull(resp.Body, data); err != nil {
		return nil, requestError(ctx, err)
	}
	var extra [1]byte
	if _, err := io.ReadFull(resp.Body, extra[:]); err != io.EOF {
		return nil, requestError(ctx, errRequest)
	}
	return data, nil
}

func (c *Client) Remove(ctx context.Context, key string) error {
	if !validKey(key) {
		return errObject
	}
	_, err := c.sdk.Object.Delete(ctx, key)
	return requestError(ctx, err)
}
