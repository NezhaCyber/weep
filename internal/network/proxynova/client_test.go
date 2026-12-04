package proxynova

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newServer 起一个假 COMBO 接口；handler 负责具体响应。
func newServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return server
}

// comboLines 返回 [start, start+limit) 区间的假记录。
func comboLines(start int, limit int) []string {
	lines := make([]string, 0, limit)
	for index := 0; index < limit; index++ {
		lines = append(lines, fmt.Sprintf("user%d@example.com:pw%d", start+index, start+index))
	}

	return lines
}

func TestSearchSinglePage(t *testing.T) {
	var captured []string

	server := newServer(t, func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		captured = append(captured, request.UserAgent()+"|"+query.Get("query")+"|"+query.Get("start")+"|"+query.Get("limit"))

		start, _ := strconv.Atoi(query.Get("start"))
		limit, _ := strconv.Atoi(query.Get("limit"))

		_ = json.NewEncoder(writer).Encode(map[string]any{
			"count": 10000,
			"lines": comboLines(start, limit),
		})
	})

	client, err := New(Options{Endpoint: server.URL, Pacing: 0, Attempts: 1})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	result, err := client.Search(context.Background(), "test@example.com", 0, 20)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	if len(result.Lines) != 20 {
		t.Errorf("返回 %d 条，期望 20", len(result.Lines))
	}

	if result.Total != 10000 {
		t.Errorf("Total = %d，期望 10000", result.Total)
	}

	if result.Requests != 1 {
		t.Errorf("请求数 = %d，期望 1", result.Requests)
	}

	if len(captured) != 1 {
		t.Fatalf("服务端收到 %d 次请求，期望 1", len(captured))
	}

	fields := strings.Split(captured[0], "|")
	if !strings.Contains(fields[0], "weep") {
		t.Errorf("User-Agent 缺少工具标识: %q", fields[0])
	}

	if fields[1] != "test@example.com" || fields[2] != "0" || fields[3] != "20" {
		t.Errorf("查询参数错误: %v", fields)
	}
}

func TestSearchPagination(t *testing.T) {
	starts := make([]string, 0, 4)

	server := newServer(t, func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		starts = append(starts, query.Get("start"))

		start, _ := strconv.Atoi(query.Get("start"))
		limit, _ := strconv.Atoi(query.Get("limit"))

		_ = json.NewEncoder(writer).Encode(map[string]any{
			"count": 100,
			"lines": comboLines(start, limit),
		})
	})

	client, err := New(Options{Endpoint: server.URL, Pacing: 0, PageSize: 30, Attempts: 1})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	result, err := client.Search(context.Background(), "acme", 0, 75)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	if len(result.Lines) != 75 {
		t.Errorf("返回 %d 条，期望 75（30+30+15）", len(result.Lines))
	}

	if result.Requests != 3 {
		t.Errorf("请求数 = %d，期望 3", result.Requests)
	}

	expected := []string{"0", "30", "60"}
	if len(starts) != len(expected) {
		t.Fatalf("start 序列 = %v", starts)
	}

	for index := range expected {
		if starts[index] != expected[index] {
			t.Errorf("start[%d] = %s，期望 %s", index, starts[index], expected[index])
		}
	}

	if result.Lines[74] != "user74@example.com:pw74" {
		t.Errorf("末条记录错误: %q", result.Lines[74])
	}
}

func TestSearchClampsToWindow(t *testing.T) {
	limits := make([]string, 0, 2)

	server := newServer(t, func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		limits = append(limits, query.Get("start")+"+"+query.Get("limit"))

		start, _ := strconv.Atoi(query.Get("start"))
		limit, _ := strconv.Atoi(query.Get("limit"))

		_ = json.NewEncoder(writer).Encode(map[string]any{
			"count": 10000,
			"lines": comboLines(start, limit),
		})
	})

	client, err := New(Options{Endpoint: server.URL, Pacing: 0, Attempts: 1})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	// want 超过服务端窗口：截到 100。
	result, err := client.Search(context.Background(), "acme", 0, 500)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	if len(result.Lines) != 100 {
		t.Errorf("返回 %d 条，期望 100", len(result.Lines))
	}

	// start=90 + want=50：窗口只剩 10 条。
	result, err = client.Search(context.Background(), "acme", 90, 50)
	if err != nil {
		t.Fatalf("检索失败: %v", err)
	}

	if len(result.Lines) != 10 {
		t.Errorf("返回 %d 条，期望 10", len(result.Lines))
	}

	if limits[0] != "0+100" || limits[1] != "90+10" {
		t.Errorf("窗口参数错误: %v", limits)
	}
}

func TestAPIRrrorTranslation(t *testing.T) {
	server := newServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(writer).Encode(map[string]any{"error": "You are limited to 100 results"})
	})

	client, err := New(Options{Endpoint: server.URL, Pacing: 0, Attempts: 1})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	_, err = client.Query(context.Background(), "acme", 0, 100)
	if err == nil {
		t.Fatal("服务端错误应返回 error")
	}

	var apiError *APIError
	if !errors.As(err, &apiError) {
		t.Fatalf("错误类型 = %T，期望 *APIError", err)
	}

	if !strings.Contains(err.Error(), "最多返回 100") {
		t.Errorf("错误未翻译: %v", err)
	}
}

func TestRateLimitRetry(t *testing.T) {
	var calls atomic.Int32

	server := newServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			writer.Header().Set("Retry-After", "0")
			writer.WriteHeader(http.StatusTooManyRequests)

			return
		}

		_ = json.NewEncoder(writer).Encode(map[string]any{"count": 1, "lines": []string{"a:b"}})
	})

	client, err := New(Options{
		Endpoint:  server.URL,
		Pacing:    0,
		Attempts:  2,
		RetryBase: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	result, err := client.Search(context.Background(), "acme", 0, 1)
	if err != nil {
		t.Fatalf("限流后重试应成功: %v", err)
	}

	if len(result.Lines) != 1 || result.Requests != 1 {
		t.Errorf("重试结果错误: %+v", result)
	}

	if calls.Load() != 2 {
		t.Errorf("服务端调用 %d 次，期望 2", calls.Load())
	}
}

func TestServerErrorRetryThenFail(t *testing.T) {
	var calls atomic.Int32

	server := newServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writer.WriteHeader(http.StatusInternalServerError)
	})

	client, err := New(Options{
		Endpoint:  server.URL,
		Pacing:    0,
		Attempts:  2,
		RetryBase: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	if _, err := client.Query(context.Background(), "acme", 0, 1); err == nil {
		t.Fatal("持续 500 应失败")
	}

	if calls.Load() != 2 {
		t.Errorf("尝试 %d 次，期望 2", calls.Load())
	}
}

func TestContextCancellation(t *testing.T) {
	server := newServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		time.Sleep(500 * time.Millisecond)
		writer.WriteHeader(http.StatusOK)
	})

	client, err := New(Options{Endpoint: server.URL, Pacing: 0, Attempts: 3, RetryBase: time.Millisecond})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, err = client.Query(ctx, "acme", 0, 1)
	if err == nil {
		t.Fatal("超时应返回 error")
	}

	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Errorf("错误未携带取消原因: %v", err)
	}
}

func TestQueryWindowValidation(t *testing.T) {
	client, err := New(Options{Endpoint: "https://example.com/comb"})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	cases := []struct {
		start int
		limit int
	}{
		{95, 10},
		{0, 101},
		{-1, 10},
	}

	for _, testCase := range cases {
		if _, err := client.Query(context.Background(), "acme", testCase.start, testCase.limit); err == nil {
			t.Errorf("start=%d limit=%d 应被拒绝", testCase.start, testCase.limit)
		}
	}
}

func TestNewValidation(t *testing.T) {
	cases := []Options{
		{Endpoint: "not-a-url"},
		{Endpoint: "ftp://example.com/comb"},
		{Endpoint: "https://example.com", Proxy: "ftp://127.0.0.1:1"},
		{Endpoint: "https://example.com", Proxy: "not-a-url"},
		{Endpoint: "https://example.com", Timeout: time.Millisecond},
		{Endpoint: "https://example.com", PageSize: 101},
	}

	for index, options := range cases {
		if _, err := New(options); err == nil {
			t.Errorf("case %d 应被拒绝: %+v", index, options)
		}
	}
}

func TestProxyIsApplied(t *testing.T) {
	client, err := New(Options{
		Endpoint: "https://api.proxynova.com/comb",
		Proxy:    "socks5://127.0.0.1:1080",
	})
	if err != nil {
		t.Fatalf("构造客户端失败: %v", err)
	}

	transport, ok := client.client.Transport.(*http.Transport)
	if !ok || transport.Proxy == nil {
		t.Fatal("代理未配置到 Transport")
	}

	request, err := http.NewRequest(http.MethodGet, "https://api.proxynova.com/comb", nil)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}

	proxyURL, err := transport.Proxy(request)
	if err != nil || proxyURL == nil {
		t.Fatalf("解析代理失败: %v", err)
	}

	if proxyURL.String() != "socks5://127.0.0.1:1080" {
		t.Errorf("代理地址 = %q", proxyURL.String())
	}
}

func TestTranslateAPIMessage(t *testing.T) {
	cases := map[string]string{
		"Search ?query must be at least FOUR characters long": "至少需要 4 个字符",
		"You are limited to 100 results":                      "最多返回 100",
		"something unexpected":                                "something unexpected",
	}

	for input, expected := range cases {
		if got := translateAPIMessage(input); !strings.Contains(got, expected) {
			t.Errorf("translateAPIMessage(%q) = %q，期望包含 %q", input, got, expected)
		}
	}
}
