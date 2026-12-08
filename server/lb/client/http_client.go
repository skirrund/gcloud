package client

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"maps"

	"github.com/skirrund/gcloud/logger"
	gCookie "github.com/skirrund/gcloud/server/http/cookie"
	"github.com/skirrund/gcloud/server/request"
	gResp "github.com/skirrund/gcloud/server/response"
	"github.com/skirrund/gcloud/tracer"
)

const (
	default_timeout   = 30 * time.Second
	ConnectionTimeout = "server.http.client.timeout"
)

var defaultTransport *http.Transport

// var h2cTransport *http2.Transport
var transporth2c *http.Transport

type NetHttpClient struct {
}

type clientMap struct {
	Clients map[time.Duration]*http.Client
	Mu      sync.Mutex
}

// var clients clientMap

func init() {
	// clients = clientMap{Clients: make(map[time.Duration]*http.Client)}
	defaultTransport = &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //不校验服务端证书
		DialContext: (&net.Dialer{
			Timeout:   3 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          400,
		IdleConnTimeout:       20 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		MaxConnsPerHost:       0,
		MaxIdleConnsPerHost:   32,
	}

	// 配置 Transport，禁用 TLS，启用 h2c
	transporth2c = &http.Transport{
		// 1. 核心：自定义拨号函数（明文 TCP）
		DialContext: (&net.Dialer{
			Timeout:   3 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		// 2. 控制长连接数量（和之前 HTTP/2 客户端一致）
		MaxConnsPerHost:     100,
		MaxIdleConns:        400,
		MaxIdleConnsPerHost: 32,
		IdleConnTimeout:     20 * time.Second,
		// 3. 禁用 TLS（h2c 是明文）
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		// 4. 强制尝试 HTTP/2
		ForceAttemptHTTP2: true,
		// 6. 其他基础配置
		// ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DialTLSContext: (&net.Dialer{
			Timeout:   3 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}
	protos := new(http.Protocols)
	//protos.SetHTTP1(true)
	//protos.SetHTTP2(true)
	protos.SetUnencryptedHTTP2(true)
	transporth2c.Protocols = protos
	transporth2c.HTTP2 = &http.HTTP2Config{
		SendPingTimeout: 5 * time.Second,
	}
	// h2cTransport, _ := http2.ConfigureTransports(transporth2c)
	// h2cTransport.ReadIdleTimeout = 5 * time.Second
	// h2cTransport.IdleConnTimeout = 20 * time.Second
	// h2cTransport.AllowHTTP = true
	// h2cTransport = &http2.Transport{
	// 	TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	// 	ReadIdleTimeout: 5 * time.Second,
	// 	IdleConnTimeout: 15 * time.Second,
	// 	AllowHTTP:       true,
	// 	DialTLSContext: func(ctx context.Context, network, addr string, cfg *tls.Config) (net.Conn, error) {
	// 		return net.Dial(network, addr)
	// 	},
	// }
	// GetClient(default_timeout)
}

// func GetClient(timeout time.Duration) *http.Client {
// 	if c, ok := clients.Clients[timeout]; ok {
// 		return c
// 	}
// 	if timeout <= 0 {
// 		cfgTimeout := env.GetInstance().GetInt64(ConnectionTimeout)
// 		if cfgTimeout > 0 {
// 			timeout = time.Duration(cfgTimeout) * time.Second
// 		}
// 	}
// 	clients.Mu.Lock()
// 	defer clients.Mu.Unlock()
// 	if c, ok := clients.Clients[timeout]; ok {
// 		return c
// 	}
// 	hc := &http.Client{
// 		Timeout:   timeout,
// 		Transport: defaultTransport,
// 	}
// 	clients.Clients[timeout] = hc
// 	return hc
// }

func (NetHttpClient) Exec(req *request.Request) (r *gResp.Response, err error) {
	loggerCtx := req.Context
	if loggerCtx == nil {
		loggerCtx = tracer.NewTraceIDContext()
	} else {
		loggerCtx = tracer.WithTraceID(loggerCtx)
	}
	var doRequest *http.Request
	var response *http.Response
	reqUrl := req.Url
	r = &gResp.Response{
		Cookies: make(map[string]*gCookie.Cookie),
		Headers: make(map[string][]string),
	}
	if len(reqUrl) == 0 {
		return r, errors.New("[lb-http] request url  is empty")
	}
	params := bytes.NewReader(req.Params)
	headers := req.Headers
	isJson := req.IsJson
	defer func() {
		if err := recover(); err != nil {
			logger.ErrorContext(loggerCtx, "[lb-http] recover :", err)
		}
	}()
	if req.Method == "POST" {
		if params == nil {
			logger.WarnContext(loggerCtx, "[lb-http] NewRequest with body nil")
		}
		doRequest, err = http.NewRequest(http.MethodPost, reqUrl, params)
		if err != nil {
			logger.ErrorContext(loggerCtx, "[lb-http] NewRequest error:", err, ",", reqUrl)
			return r, err
		}
		if isJson {
			doRequest.Header.Set("Content-Type", "application/json;charset=utf-8")
		} else if req.HasFile {

		} else {
			doRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=utf-8")
		}

	} else {
		doRequest, err = http.NewRequest(http.MethodGet, reqUrl, nil)
	}
	if err != nil {
		logger.ErrorContext(loggerCtx, "[http] NewRequest error:", err, ",", reqUrl)
		return r, err
	}
	setHeader(doRequest.Header, headers)
	timeOut := req.TimeOut
	if timeOut == 0 {
		timeOut = default_timeout
	}
	httpC := &http.Client{Timeout: timeOut, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	if req.H2C {
		httpC.Transport = transporth2c
		r.Protocol = "h2c"
	} else {
		httpC.Transport = defaultTransport
		r.Protocol = "h11"
	}
	response, err = httpC.Do(doRequest)
	if err != nil {
		logger.ErrorContext(loggerCtx, "[lb-http] client.Do error:", err.Error(), ",", reqUrl, ",")
		return r, err
	}
	defer response.Body.Close()
	sc := response.StatusCode
	r.StatusCode = sc
	ct := response.Header.Get("Content-Type")
	r.ContentType = ct
	proto := response.Proto
	b, err := io.ReadAll(response.Body)
	logger.InfoContext(loggerCtx, "[lb-http] reqUrl:", reqUrl, "=> response statusCode:", sc, " content-type:", ct, " proto:", proto)
	r.Body = b
	if err != nil {
		logger.ErrorContext(loggerCtx, "[lb-http] response body read error:", reqUrl)
		return r, err
	}
	cks := response.Cookies()
	for _, c := range cks {
		val, _ := url.QueryUnescape(c.Value)
		r.Cookies[c.Name] = &gCookie.Cookie{
			Key:      c.Name,
			Value:    val,
			Expire:   c.Expires,
			MaxAge:   c.MaxAge,
			Domain:   c.Domain,
			Path:     c.Path,
			HttpOnly: c.HttpOnly,
			Secure:   c.Secure,
			SameSite: getSameSite(c.SameSite),
		}
	}
	respHeaders := response.Header
	maps.Copy(r.Headers, respHeaders)
	if sc != http.StatusOK {
		logger.ErrorContext(loggerCtx, "[lb-http] StatusCode error:", sc, ",", reqUrl, ",", string(b))
		if req.IsProxy && sc >= http.StatusMultipleChoices && sc <= http.StatusPermanentRedirect {
			return r, nil
		}
		return r, errors.New("lb-http code error:" + strconv.FormatInt(int64(sc), 10))
	}
	return r, nil
}

func getSameSite(sameSite http.SameSite) (s gCookie.CookieSameSite) {
	switch sameSite {
	case http.SameSiteDefaultMode:
		return
	case http.SameSiteLaxMode:
		s = gCookie.CookieSameSiteLaxMode
	case http.SameSiteStrictMode:
		s = gCookie.CookieSameSiteStrictMode
	case http.SameSiteNoneMode:
		s = gCookie.CookieSameSiteNoneMode
	}
	return s
}

func setHeader(header http.Header, headers map[string]string) {
	if headers == nil {
		return
	}
	for k, v := range headers {
		header.Set(k, v)
	}
}

func (NetHttpClient) CheckRetry(err error, status int) bool {
	if err != nil {
		ue, ok := err.(*url.Error)
		logger.Info("[lb-http] checkRetry error *url.Error:", ok)
		if ok {
			if ue.Err != nil {
				no, ok := ue.Err.(*net.OpError)
				if ok && no.Op == "dial" {
					return true
				}
			}
		} else {
			no, ok := err.(*net.OpError)
			if ok && no.Op == "dial" {
				return true
			}
		}
		if status == 404 || status == 502 || status == 504 {
			return true
		}
	}
	return false
}
