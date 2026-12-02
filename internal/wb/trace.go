package wb

// trace.go 上游 HTTP 请求/响应落盘（W3-59）。
//
// 目的：用户报「这个渠道答错了 / 上游 401 / 半天没出字」时，能直接看到
// 发出去的请求体、上游返回的状态码与原始 SSE 帧，而不用重现或抓包。
//
// 开关与落盘位置都由 cli.Tracer 决定（WW3_TRACE=1 → <data>/logs/trace@<id>@<date>.jsonl）。
// 未开启时 Trace 为 nil，这里的每个方法都退化为空操作。

import (
	"net/http"

	"github.com/wild-work3/ww3-protocol/cli"
)

// Trace 上游请求/响应落盘器（main/Serve 里按开关注入）。
var Trace *cli.Tracer

// traceReq 记一次上游请求（method/url/headers 脱敏 + 请求体）。
func (c *Client) traceReq(url string, h http.Header, body []byte) {
	if Trace == nil {
		return
	}
	hs := make(map[string]string, len(h))
	for k, v := range h {
		if len(v) > 0 {
			hs[k] = v[0]
		}
	}
	Trace.Req("POST", url, hs, body)
}

// traceResp 记一次上游响应（状态码 + 非 2xx 的错误体）。
func (c *Client) traceResp(status int, body []byte) {
	if Trace == nil {
		return
	}
	Trace.Resp(status, map[string]string{"x-region": c.Region}, body, nil)
}

// traceFrame 记一条上游 SSE 原始帧。
func (c *Client) traceFrame(payload string) {
	if Trace == nil {
		return
	}
	Trace.Frame("upstream.sse", []byte(payload))
}

// traceJSON 记一次普通 JSON 请求/响应（模型列表、额度、签到等控制面调用）。
//
// 对话走 ChatStream 有专门的流式记录；这里是其余 endpoints 的通用落盘，
// 出问题时能看出「额度查询到底打到哪、上游回了什么错误」。
func (c *Client) traceJSON(url string, status int, body []byte, err error) {
	if Trace == nil {
		return
	}
	if err != nil {
		Trace.Error("transport", "upstream", err.Error(), map[string]any{"url": url})
		return
	}
	c.traceResp(status, body)
}

// traceErr 记一次传输层错误。
func (c *Client) traceErr(scope string, err error) {
	if Trace == nil || err == nil {
		return
	}
	Trace.Error("transport", scope, err.Error(), nil)
}
