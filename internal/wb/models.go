package wb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/wild-work3/ww3-protocol/meta"
)

// FetchModels 拉模型目录（旧版 upstream/client.go FetchModels + workbuddyai/models.go 合并版）。
//
// 权威顺序来自 data.agents[name=="cli"].models，data.models 只提供元数据。
// 过滤 brokenModels（实测 400 code=11102），补齐 extraModels（目录不返回但可用）。
// 上下文保持 nil 不臆造（上游只在部分模型返回 maxInputTokens）；
// 倍率按目录 credits/modelPromotions 上报（W3-60，见 pricingOf）。
func (c *Client) FetchModels(ctx context.Context, a *Auth) ([]meta.ModelInfo, error) {
	h := http.Header{}
	commonHeaders(h, c.Endpoints)
	h.Set("Authorization", "Bearer "+a.AccessToken)
	if a.UID != "" {
		h.Set("X-User-Id", a.UID)
	}
	if a.EnterpriseID != "" {
		h.Set("X-Enterprise-Id", a.EnterpriseID)
	}
	if a.Domain != "" {
		h.Set("X-Domain", a.Domain)
	}

	var raw json.RawMessage
	// 目录接口走 HTTP 层（不带信封解析，形状是 {code,data:{models,agents}}）
	if err := c.doJSON(ctx, http.MethodGet, c.Endpoints.Base+c.Endpoints.modelsPath(), h, nil, &raw); err != nil {
		return nil, err
	}
	var cat struct {
		Models []catalogModel `json:"models"`
		Agents []struct {
			Name   string   `json:"name"`
			Models []string `json:"models"`
		} `json:"agents"`
		// modelPromotions 与 models/agents 同级（旧版 catalogResp.ModelPromotions），
		// 是目录接口同一响应里的促销折扣面——不是独立促销接口。倍率/标签/颜色
		// 由此推导（W3-60，移植旧版 workbuddyai FetchModelPricing 的 promo/badge/color）。
		// 国内区目录若不带该字段，映射为空即视为无促销，不影响倍率本体。
		ModelPromotions []struct {
			Enabled  bool     `json:"enabled"`
			ModelIDs []string `json:"modelIds"`
			Discount struct {
				Factor float64 `json:"factor"`
			} `json:"discount"`
			Badge struct {
				Label string `json:"label"`
				Color string `json:"color"`
			} `json:"badge"`
		} `json:"modelPromotions"`
	}
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, &Error{Kind: "server", Msg: "模型目录解析失败: " + truncate(err.Error(), 120)}
	}
	byID := make(map[string]catalogModel, len(cat.Models))
	for _, m := range cat.Models {
		byID[m.ID] = m
	}
	// 权威顺序：cli agent 的 models 列表
	var order []string
	for _, ag := range cat.Agents {
		if ag.Name == "cli" {
			order = ag.Models
			break
		}
	}
	if len(order) == 0 {
		return nil, &Error{Kind: "server", Msg: "模型目录未返回 cli agent 模型列表"}
	}
	// 促销折扣（与旧版 fetchCatalog 口径一致）：factor==0 表示当前免费；
	// badge 供费率面板备注（文案+颜色）。
	promo := make(map[string]float64)
	badges := make(map[string]string)
	colors := make(map[string]string)
	for _, p := range cat.ModelPromotions {
		if !p.Enabled {
			continue
		}
		for _, id := range p.ModelIDs {
			promo[id] = p.Discount.Factor
			if p.Badge.Label != "" {
				badges[id] = p.Badge.Label
			}
			if p.Badge.Color != "" {
				colors[id] = p.Badge.Color
			}
		}
	}
	out := make([]meta.ModelInfo, 0, len(order)+len(extraModels))
	seen := map[string]bool{}
	for _, id := range order {
		if seen[id] || isBrokenModel(id) {
			continue
		}
		m := byID[id]
		if m.Disabled {
			continue
		}
		seen[id] = true
		mi := convertModel(m)
		mi.Pricing = pricingOf(m, promo, badges, colors)
		out = append(out, mi)
	}
	// 补齐目录外可用模型。extraModels 目录不返回、无 credits/促销数据，
	// Pricing 保持 nil（面板显 unknown）——绝不臆造倍率。旧版曾用 /v3/config
	// 独立接口为这批模型补真实倍率（fetchV3Catalog/mergeV3，issue #39），
	// 该倍率增强未移植：ww3 插件暂无 v3 config 对应 HTTP 方法。
	for _, m := range extraModels {
		if seen[m.ID] || isBrokenModel(m.ID) {
			continue
		}
		seen[m.ID] = true
		out = append(out, m)
	}
	if len(out) == 0 {
		out = StaticModels() // 双区目录都挂时的兜底
	}
	return out, nil
}

// catalogModel 是目录接口的模型元数据。
type catalogModel struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	MaxInputTokens     int     `json:"maxInputTokens"`
	MaxOutputTokens    int     `json:"maxOutputTokens"`
	Disabled           bool    `json:"disabled"`
	SupportsImages     bool    `json:"supportsImages"`
	SupportsReasoning  bool    `json:"supportsReasoning"`
	SupportsToolCall   bool    `json:"supportsToolCall"`
	DisabledMultimodal bool    `json:"disabledMultimodal"`
	Credits            string  `json:"credits"`
	BillRate           float64 `json:"billRate"`
}

// convertModel 把目录元数据转成归一化 ModelInfo。
func convertModel(m catalogModel) meta.ModelInfo {
	mi := meta.ModelInfo{ID: m.ID, Name: orDefault(m.Name, m.ID)}
	if m.MaxInputTokens > 0 {
		mi.Context = intp(m.MaxInputTokens)
	}
	mi.Capabilities = meta.Capabilities2{
		Tools:     m.SupportsToolCall,
		Vision:    m.SupportsImages && !m.DisabledMultimodal,
		Reasoning: m.SupportsReasoning,
	}
	return mi
}

// pricingOf 由目录条目推导模型倍率（W3-60，移植旧版 workbuddyai FetchModelPricing）。
// 口径与旧版一致：
//   - Rate = parseCredits(credits)（"x0.79 credits" → 0.79）；
//   - 目录条目带 credits 字段值 → Explicit=&true；缺 credits（如 auto 类调度模型）
//     → Explicit=&false 且 Rate 置 0（Rate 不可采信，消费方须显 unknown，不得当免费）；
//   - 促销折扣（modelPromotions，与目录同响应）优先覆盖 Rate，factor==0 即当前免费；
//     无 badge 文案时备注「限时免费」；badge 文案/颜色填 Note/Color。
func pricingOf(m catalogModel, promo map[string]float64, badges, colors map[string]string) *meta.Pricing {
	rate := parseCredits(m.Credits)
	explicit := strings.TrimSpace(m.Credits) != ""
	note := badges[m.ID]
	if r, ok := promo[m.ID]; ok {
		rate = r
		if note == "" {
			note = "限时免费"
		}
	}
	p := &meta.Pricing{Rate: rate, Note: note, Color: colors[m.ID]}
	if explicit {
		t := true
		p.Explicit = &t
	} else {
		f := false
		p.Explicit = &f
	}
	return p
}

// parseCredits 解析目录 credits 字段为倍率数值，与旧版
// workbuddyai/wb_utils.go parseCredits 同口径（"x0.08 credits" → 0.08）。
func parseCredits(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	s = strings.TrimPrefix(s, "x")
	s = strings.TrimSuffix(s, "x")
	s = strings.TrimSuffix(s, " credits")
	s = strings.TrimSpace(s)
	var v float64
	fmt.Sscanf(s, "%f", &v)
	return v
}

// isBrokenModel 判断是否属实测不可用模型（400 code=11102）。
func isBrokenModel(id string) bool { return brokenModels[id] }

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// ModelPrefix 返回模型所属命名空间前缀（同时是区域标识）。
func ModelPrefix(region string) string { return NormalizeRegion(region) }

// PublicModelID 拼接对外的模型 ID（<前缀>/<上游模型名>）。
func PublicModelID(prefix, upstream string) string { return prefix + "/" + upstream }

// UpstreamModelOf 剥掉命名空间前缀（供 worker 使用）。
// core 下发的 req.Model 通常已是裸上游名，此处容错两种形态。
func UpstreamModelOf(model, region string) string {
	for _, p := range []string{RegionCN + "/", RegionGlobal + "/"} {
		if len(model) > len(p) && model[:len(p)] == p {
			return model[len(p):]
		}
	}
	return model
}

// String 便于日志里打印模型清单。
func String(ms []meta.ModelInfo) string { return fmt.Sprintf("%d models", len(ms)) }

// ModelPrefixOf 从对外模型名里取出命名空间前缀（`workbuddyai/gpt-5.5` → `workbuddyai`）。
// 无前缀返回空串：core 下发的裸上游名不带区信息，此时由渠道实例的 config.region 决定。
func ModelPrefixOf(model string) string {
	if i := strings.Index(model, "/"); i > 0 {
		return model[:i]
	}
	return ""
}
