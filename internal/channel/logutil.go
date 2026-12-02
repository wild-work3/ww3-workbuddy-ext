package channel

// logutil.go 日志摘要辅助（W3-59）。
//
// 这些函数只产出「事实骨架」（角色分布、参数取值、耗时），不碰正文：
// 正文属于 trace 的职责，普通日志里塞正文会让文件膨胀且难 grep。

import (
	"fmt"
	"strings"

	"github.com/wild-work3/ww3-protocol/chat"
)

// roleSummary 把消息列表压成 `system:1 user:3 tool:2` 这样的角色分布。
func roleSummary(msgs []chat.ChatMessage) string {
	if len(msgs) == 0 {
		return "-"
	}
	order := make([]string, 0, 4)
	cnt := map[string]int{}
	for _, m := range msgs {
		if cnt[m.Role] == 0 {
			order = append(order, m.Role)
		}
		cnt[m.Role]++
	}
	parts := make([]string, 0, len(order))
	for _, r := range order {
		parts = append(parts, fmt.Sprintf("%s:%d", r, cnt[r]))
	}
	return strings.Join(parts, " ")
}

// derefInt 取可选整数的可读形态（nil 显示为 "-"）。
func derefInt(p *int) any {
	if p == nil {
		return "-"
	}
	return *p
}
