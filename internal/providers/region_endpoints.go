package providers

import "strings"

// Region endpoint selection for China-based providers.
//
// Several Chinese providers run two platforms: a mainland one on a China
// domain (bigmodel.cn, dashscope.aliyuncs.com, ark.cn-beijing.volces.com…)
// and an international one (api.z.ai, dashscope-intl.aliyuncs.com,
// ark.ap-southeast.bytepluses.com…). The registry default for the entries
// below is the mainland endpoint, which is slow or unreachable from outside
// China and often needs a +86 phone / real-name account. Keys are usually
// region-bound: a mainland key does not authenticate on the international
// endpoint and vice versa.
//
// A connection opts in by storing providerSpecificData.region = "intl" or
// "cn" (the dashboard region select writes it; new connections default to
// intl). A connection with no stored region keeps the registry default
// exactly as before, so existing live connections never move silently. An
// explicit per-connection baseUrl override still wins over the region.
//
// Every international URL below mirrors an endpoint already present in this
// registry as the provider's international entry (glm, qwen-cloud,
// alicode-intl, byteplus, minimax, sensenova-intl, agnes, codebuddy-intl),
// except stepfun (api.stepfun.ai, the official international platform) and
// the volcengine plan paths on the BytePlus host, whose path shape mirrors
// the mainland Ark paths.
var regionEndpoints = map[string]map[string]string{
	"bigmodel": {
		"cn":   "https://open.bigmodel.cn/api/paas/v4/chat/completions",
		"intl": "https://api.z.ai/api/paas/v4/chat/completions",
	},
	"glm-cn": {
		"cn":   "https://open.bigmodel.cn/api/coding/paas/v4/chat/completions",
		"intl": "https://api.z.ai/api/coding/paas/v4/chat/completions",
	},
	"alibaba-cn": {
		"cn":   "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions",
		"intl": "https://dashscope-intl.aliyuncs.com/compatible-mode/v1/chat/completions",
	},
	"alicode": {
		"cn":   "https://coding.dashscope.aliyuncs.com/v1/chat/completions",
		"intl": "https://coding-intl.dashscope.aliyuncs.com/v1/chat/completions",
	},
	"volcengine": {
		"cn":   "https://ark.cn-beijing.volces.com/api/v3/chat/completions",
		"intl": "https://ark.ap-southeast.bytepluses.com/api/v3/chat/completions",
	},
	"volcengine-coding-plan": {
		"cn":   "https://ark.cn-beijing.volces.com/api/coding/v3/chat/completions",
		"intl": "https://ark.ap-southeast.bytepluses.com/api/coding/v3/chat/completions",
	},
	"volcengine-agent-plan": {
		"cn":   "https://ark.cn-beijing.volces.com/api/plan/v3/chat/completions",
		"intl": "https://ark.ap-southeast.bytepluses.com/api/plan/v3/chat/completions",
	},
	"minimax-cn": {
		"cn":   "https://api.minimaxi.com/v1/chat/completions",
		"intl": "https://api.minimax.io/v1/chat/completions",
	},
	"sensenova": {
		"cn":   "https://token.sensenova.cn/v1/chat/completions",
		"intl": "https://token.sensenova.ai/v1/chat/completions",
	},
	"agnes-cn": {
		"cn":   "https://api.agnes-ai.cn/v1/chat/completions",
		"intl": "https://apihub.agnes-ai.com/v1/chat/completions",
	},
	"stepfun": {
		"cn":   "https://api.stepfun.com/v1/chat/completions",
		"intl": "https://api.stepfun.ai/v1/chat/completions",
	},
	"codebuddy-cn": {
		"cn":   "https://copilot.tencent.com/v2/chat/completions",
		"intl": "https://www.codebuddy.ai/v2/chat/completions",
	},
}

// cnOnlyProviders are China-domain providers with no known international
// endpoint. They stay reachable only directly (often slow/blocked outside
// China) or through a per-connection proxy pool / tunnel egress. The
// dashboard notice on each registry entry says so.
var cnOnlyProviders = map[string]bool{
	"radeon":      true, // developer.amd.com.cn
	"hcnsec":      true, // api.hcnsec.cn
	"internlm":    true, // chat.intern-ai.org.cn
	"modelscope":  true, // api-inference.modelscope.cn
	"iflow":       true, // apis.iflow.cn (OAuth on iflow.cn)
	"qoder-cn":    true, // gateway.qoder.com.cn (qoder = international entry)
	"yuanbao-web": true, // yuanbao.tencent.com (web cookie)
	"baidu":       true, // qianfan.baidubce.com
	"tencent":     true, // api.hunyuan.cloud.tencent.com
}

// RegionEndpoint returns the chat endpoint for a provider+region pair.
// ok=false when the provider has no region choice or the region is unknown,
// in which case callers keep the registry default untouched.
func RegionEndpoint(provider, region string) (string, bool) {
	byRegion, ok := regionEndpoints[provider]
	if !ok {
		return "", false
	}
	url, ok := byRegion[strings.ToLower(strings.TrimSpace(region))]
	return url, ok
}

// HasRegionEndpoints reports whether the provider offers a CN/intl choice.
func HasRegionEndpoints(provider string) bool {
	_, ok := regionEndpoints[provider]
	return ok
}

// RegionHosts returns region → endpoint host for dashboard display, so the
// operator sees where traffic goes before choosing. Nil when the provider
// has no region choice.
func RegionHosts(provider string) map[string]string {
	byRegion, ok := regionEndpoints[provider]
	if !ok {
		return nil
	}
	hosts := make(map[string]string, len(byRegion))
	for region, rawURL := range byRegion {
		host := strings.TrimPrefix(rawURL, "https://")
		host = strings.TrimPrefix(host, "http://")
		if slash := strings.IndexByte(host, '/'); slash >= 0 {
			host = host[:slash]
		}
		hosts[region] = host
	}
	return hosts
}

// IsCNOnlyProvider reports whether the provider only has a China endpoint.
func IsCNOnlyProvider(provider string) bool { return cnOnlyProviders[provider] }

// RegionOf reads providerSpecificData.region. Empty means the connection
// never chose a region and must keep the registry default.
func RegionOf(psd map[string]any) string {
	if psd == nil {
		return ""
	}
	if region, ok := psd["region"].(string); ok {
		return strings.ToLower(strings.TrimSpace(region))
	}
	return ""
}

// RegionBaseURL resolves the endpoint a connection should dial: the region
// endpoint when the connection stored a region, otherwise ok=false so the
// caller keeps its current default.
func RegionBaseURL(provider string, psd map[string]any) (string, bool) {
	region := RegionOf(psd)
	if region == "" {
		return "", false
	}
	return RegionEndpoint(provider, region)
}
