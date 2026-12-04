// Package proxynova 是 ProxyNova COMB 公共接口的客户端。
//
// 接口契约（以 2026-12 的实际响应为准，已在代码里固化为校验）：
//
//	GET https://api.proxynova.com/comb?query=<关键词>&start=<偏移>&limit=<条数>
//
//	成功: {"count": 10000, "lines": ["user:pass", ...]}
//	失败: {"error": "..."}
//
// 三条会直接影响使用者的服务端规则：
//   - limit 上限 100，超过返回 "You are limited to 100 results"；
//   - start+limit 不能超过 100，即单个关键词最多可取到 100 条；
//   - query 至少 4 个字符，且限流策略为 100 次 / 60 秒。
//
// 客户端把这三条规则变成显式的本地校验与翻页节奏，避免把服务端的
// 英文报错原样甩给用户。
package proxynova

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/NezhaCyber/weep/internal/constants"
)

// Response 是接口返回体（成功与失败共用一种解析）。
type Response struct {
	Count int      `json:"count"`
	Lines []string `json:"lines"`
	Error string   `json:"error"`
}

// APIError 是服务端以 {"error": ...} 形式返回的错误。
type APIError struct {
	Message string
}

func (e *APIError) Error() string {
	return translateAPIMessage(e.Message)
}

// Result 是一次（可能多页）检索的结果。
type Result struct {
	// Total 是服务端报告的数据库命中总数（可能被服务端封顶）。
	Total int
	// Lines 是本次拉取到的原始行。
	Lines []string
	// Requests 是实际发出的请求数（含重试），用于成本提示。
	Requests int
}

// Options 构造客户端。
type Options struct {
	Endpoint string
	Timeout  time.Duration
	// Proxy 是形如 http://127.0.0.1:8080 的代理；空串走环境变量。
	Proxy string
	// PageSize 是单页条数（1..100）。
	PageSize int
	// Pacing 是翻页之间的间隔；0 表示不等待（测试用）。
	Pacing time.Duration
	// Attempts 是单请求总尝试次数（含首次）。
	Attempts int
	// RetryBase 是重试退避的基数；0 表示用默认值（1s）。
	// 测试里调成 1ms，避免真实等待。
	RetryBase time.Duration
	// UserAgent 是请求标识；空串用默认值。
	UserAgent string
	// Trace 是可选的请求级调试回调（functions 层接到 -v）。
	Trace func(format string, args ...any)
}

// Client 是 ProxyNova 客户端。
type Client struct {
	endpoint string
	client   *http.Client

	pageSize  int
	pacing    time.Duration
	attempts  int
	retryBase time.Duration
	userAgent string
	trace     func(format string, args ...any)
}

// New 构造客户端并校验参数。
func New(options Options) (*Client, error) {
	endpoint := strings.TrimSpace(options.Endpoint)
	if endpoint == "" {
		endpoint = constants.PROXYNOVA_ENDPOINT
	}

	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("接口地址无效: %s", endpoint)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("接口地址必须是 http(s): %s", endpoint)
	}

	timeout := options.Timeout
	if timeout <= 0 {
		timeout = constants.DEFAULT_TIMEOUT
	}

	if timeout < constants.MIN_TIMEOUT || timeout > constants.MAX_TIMEOUT {
		return nil, fmt.Errorf("超时必须在 %s 到 %s 之间", constants.MIN_TIMEOUT, constants.MAX_TIMEOUT)
	}

	pageSize := options.PageSize
	if pageSize <= 0 {
		pageSize = constants.REMOTE_PAGE_SIZE
	}

	if pageSize > constants.REMOTE_PAGE_SIZE {
		return nil, fmt.Errorf("单页条数不能超过 %d", constants.REMOTE_PAGE_SIZE)
	}

	attempts := options.Attempts
	if attempts <= 0 {
		attempts = constants.MAX_ATTEMPTS
	}

	retryBase := options.RetryBase
	if retryBase <= 0 {
		retryBase = constants.RETRY_BASE_DELAY
	}

	transport, err := newTransport(options.Proxy)
	if err != nil {
		return nil, err
	}

	userAgent := strings.TrimSpace(options.UserAgent)
	if userAgent == "" {
		userAgent = constants.TOOL_NAME + "/" + strings.TrimPrefix(constants.EffectiveVersion(), "v") +
			" (+" + constants.REPO + ")"
	}

	return &Client{
		endpoint: parsed.String(),
		client: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
		pageSize:  pageSize,
		pacing:    options.Pacing,
		attempts:  attempts,
		retryBase: retryBase,
		userAgent: userAgent,
		trace:     options.Trace,
	}, nil
}

// newTransport 构造带代理的 Transport。
//
// 空代理时保留 http.DefaultTransport 的环境变量语义（HTTPS_PROXY 等），
// 并显式复制一份，避免修改全局默认。
func newTransport(proxy string) (*http.Transport, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()

	trimmed := strings.TrimSpace(proxy)
	if trimmed == "" {
		transport.Proxy = http.ProxyFromEnvironment

		return transport, nil
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("代理地址无效: %s", proxy)
	}

	switch parsed.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("代理协议只支持 http/https/socks5: %s", proxy)
	}

	transport.Proxy = http.ProxyURL(parsed)

	return transport, nil
}

// Query 请求单页结果。
func (c *Client) Query(ctx context.Context, keyword string, start int, limit int) (Response, error) {
	if limit < 1 || limit > constants.REMOTE_PAGE_SIZE {
		return Response{}, fmt.Errorf("单页条数必须在 1 到 %d 之间", constants.REMOTE_PAGE_SIZE)
	}

	if start < 0 {
		return Response{}, errors.New("起始偏移不能为负")
	}

	// 服务端窗口上限：start+limit 超过 100 会直接返回
	// "You are limited to 100 results"，这里提前拦住并说清原因。
	if start+limit > constants.MAX_REMOTE_RESULTS {
		return Response{}, fmt.Errorf(
			"查询窗口超出接口上限：start(%d)+limit(%d) > %d（ProxyNova 只允许取前 %d 条）",
			start, limit, constants.MAX_REMOTE_RESULTS, constants.MAX_REMOTE_RESULTS,
		)
	}

	requestURL, err := url.Parse(c.endpoint)
	if err != nil {
		return Response{}, err
	}

	query := requestURL.Query()
	query.Set("query", keyword)
	query.Set("start", strconv.Itoa(start))
	query.Set("limit", strconv.Itoa(limit))
	requestURL.RawQuery = query.Encode()

	return c.fetch(ctx, requestURL.String())
}

// Search 拉取最多 want 条结果，必要时翻页。
//
// want 会在本地截断到 MAX_REMOTE_RESULTS（100）；start 由调用方决定，
// 用来取「第 100 条之后」的场景其实不存在——服务端窗口固定 100 条，
// start 只是把窗口整体后移。
func (c *Client) Search(ctx context.Context, keyword string, start int, want int) (Result, error) {
	if want <= 0 {
		return Result{}, errors.New("结果条数必须大于 0")
	}

	if want > constants.MAX_REMOTE_RESULTS {
		want = constants.MAX_REMOTE_RESULTS
	}

	if start < 0 {
		start = 0
	}

	if start >= constants.MAX_REMOTE_RESULTS {
		return Result{}, fmt.Errorf("起始偏移必须小于 %d", constants.MAX_REMOTE_RESULTS)
	}

	if remaining := constants.MAX_REMOTE_RESULTS - start; want > remaining {
		want = remaining
	}

	result := Result{Lines: make([]string, 0, want)}
	offset := start

	for len(result.Lines) < want {
		pageLimit := c.pageSize
		if left := want - len(result.Lines); pageLimit > left {
			pageLimit = left
		}

		if offset+pageLimit > constants.MAX_REMOTE_RESULTS {
			pageLimit = constants.MAX_REMOTE_RESULTS - offset
		}

		if pageLimit <= 0 {
			break
		}

		// 翻页之间留出节奏：限流是 100 次/60 秒，连续请求会触发 429。
		if result.Requests > 0 && c.pacing > 0 {
			if err := sleepContext(ctx, c.pacing); err != nil {
				return result, err
			}
		}

		if c.trace != nil {
			c.trace("请求 %s（start=%d limit=%d）", c.endpoint, offset, pageLimit)
		}

		page, err := c.Query(ctx, keyword, offset, pageLimit)
		result.Requests++

		if err != nil {
			return result, err
		}

		if page.Count > result.Total {
			result.Total = page.Count
		}

		if len(page.Lines) == 0 {
			break
		}

		result.Lines = append(result.Lines, page.Lines...)
		offset += len(page.Lines)

		// 服务端提前返回不足一页，说明没有更多结果。
		if len(page.Lines) < pageLimit {
			break
		}
	}

	return result, nil
}

// fetch 执行单次请求，负责重试、限流退避与错误翻译。
func (c *Client) fetch(ctx context.Context, requestURL string) (Response, error) {
	var lastError error

	for attempt := 1; attempt <= c.attempts; attempt++ {
		if attempt > 1 {
			delay := backoffDelay(attempt, c.retryBase)
			if c.trace != nil {
				c.trace("第 %d 次重试，等待 %s（%v）", attempt, delay, lastError)
			}

			if err := sleepContext(ctx, delay); err != nil {
				return Response{}, err
			}
		}

		request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
		if err != nil {
			return Response{}, err
		}

		request.Header.Set("User-Agent", c.userAgent)
		request.Header.Set("Accept", "application/json")

		response, err := c.client.Do(request)
		if err != nil {
			if ctx.Err() != nil {
				return Response{}, ctx.Err()
			}

			lastError = fmt.Errorf("请求失败: %w", err)

			continue
		}

		body, readError := io.ReadAll(io.LimitReader(response.Body, 16<<20))
		_ = response.Body.Close()

		if readError != nil {
			lastError = fmt.Errorf("读取响应失败: %w", readError)

			continue
		}

		if c.trace != nil {
			c.trace("响应 HTTP %d · %d 字节", response.StatusCode, len(body))
		}

		switch {
		case response.StatusCode == http.StatusOK:
			var payload Response
			if err := json.Unmarshal(body, &payload); err != nil {
				return Response{}, fmt.Errorf("解析响应失败（HTTP 200）: %w", err)
			}

			if payload.Error != "" {
				return Response{}, &APIError{Message: payload.Error}
			}

			return payload, nil

		case response.StatusCode == http.StatusTooManyRequests:
			wait := retryAfter(response, backoffDelay(attempt+1, c.retryBase))
			lastError = fmt.Errorf("触发限流（HTTP 429），建议降低频率")

			if c.trace != nil {
				c.trace("限流，等待 %s 后重试", wait)
			}

			if err := sleepContext(ctx, wait); err != nil {
				return Response{}, err
			}

		case response.StatusCode >= 500:
			lastError = fmt.Errorf("服务端错误 HTTP %d", response.StatusCode)

		default:
			return Response{}, fmt.Errorf("请求失败 HTTP %d: %s", response.StatusCode, truncateBody(body))
		}
	}

	if lastError == nil {
		lastError = errors.New("请求失败")
	}

	return Response{}, lastError
}

// retryAfter 解析 Retry-After 头（秒数或 HTTP 日期），失败时用兜底值。
func retryAfter(response *http.Response, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(response.Header.Get("Retry-After"))
	if raw == "" {
		return fallback
	}

	if seconds, err := strconv.Atoi(raw); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}

	if moment, err := http.ParseTime(raw); err == nil {
		wait := time.Until(moment)
		if wait > 0 {
			return wait
		}
	}

	return fallback
}

// backoffDelay 返回指数退避：base、2×base、4×base，封顶 8s。
func backoffDelay(attempt int, base time.Duration) time.Duration {
	if base <= 0 {
		base = constants.RETRY_BASE_DELAY
	}

	delay := base
	for index := 1; index < attempt; index++ {
		delay *= 2
	}

	if delay > 8*time.Second {
		return 8 * time.Second
	}

	return delay
}

// sleepContext 睡眠但响应取消。
func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// translateAPIMessage 把服务端英文报错翻成可操作的中文提示。
//
// 原版 LeakSearch 会把整段英文原样打印；对使用者来说「为什么不行、
// 该怎么改」比原文更重要，因此只对常见错误做映射，未知错误保留原文。
func translateAPIMessage(message string) string {
	lowered := strings.ToLower(message)

	switch {
	case strings.Contains(lowered, "at least four characters"):
		return fmt.Sprintf("关键词至少需要 %d 个字符（ProxyNova 接口限制）", constants.MIN_KEYWORD_LENGTH)

	case strings.Contains(lowered, "limited to 100 results"):
		return fmt.Sprintf("ProxyNova 单次最多返回 %d 条结果（可用 --start 平移窗口）", constants.MAX_REMOTE_RESULTS)

	case strings.Contains(lowered, "rate limit"):
		return "触发 ProxyNova 限流，请稍后重试或降低频率"

	default:
		return "ProxyNova 返回错误: " + message
	}
}

// truncateBody 截断错误响应正文，避免刷屏。
func truncateBody(body []byte) string {
	const limit = 200

	text := strings.TrimSpace(string(body))
	if len(text) <= limit {
		return text
	}

	return text[:limit] + "…"
}
