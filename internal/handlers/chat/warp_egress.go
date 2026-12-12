// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	json "encoding/json/v2"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/warpegress"
)

// WARP egress for the OpenCode free lane — port of the VansRouter fork's
// warp strategy (open-sse/services/warpEgress.js + the "warp" branch of
// deferredRotationResult in open-sse/handlers/chatCore.js and the virtual
// connection in src/sse/services/auth.js).
//
// When the operator arms it (settings opencodeEgressMode=warp), an OpenCode
// free request leaves through the local WARP container instead of any proxy
// pool: the container's loopback proxy replaces pool selection, strict (a
// request must never escape from the real IP while warp is armed). Every
// other provider keeps its existing route. When the mode is off (the
// default), none of this runs — no docker call, no proxy override.
//
// A free-tier refusal under warp rotates the container and answers fail-closed
// with 503 + Retry-After and errorCode ROTATION_IN_PROGRESS: the client
// retries on the new address instead of the gateway silently replaying the
// request through the same refused egress. Rotation is NOT a promise the gate
// opens — VansRouter reports OpenCode still answered 429 from every WARP
// address it tried — so the message says what happened (rotated / cooldown /
// rotation failed) and how long to wait.

// warpEgressEnabled reports whether the operator armed the WARP lane for
// OpenCode free. A missing repo or a settings read failure means off: a
// failure must never arm a new egress by accident.
func (h *ChatHandler) warpEgressEnabled() bool {
	return h.warpSettings() != nil
}

// warpSettings returns the settings when the WARP lane is armed, else nil.
func (h *ChatHandler) warpSettings() *db.SettingsData {
	if h == nil || h.Repo == nil {
		return nil
	}
	settings, err := h.Repo.GetSettings()
	if err != nil || settings == nil || !settings.OpenCodeEgressWarp() {
		return nil
	}
	return settings
}

// applyWarpEgress points an OpenCode free attempt at the local WARP proxy
// when the lane is armed. It is called in tryForwardWithConnection, the one
// point every dispatch path shares, before the client is built — so the
// stealth client inherits the proxy through ProxyURLForTransport like any
// other assigned proxy.
//
// An explicit per-connection proxy URL is left alone: warp replaces *pool*
// selection, not an operator's own binding. The pool binding is cleared so
// the pool picker never runs for this attempt.
func (h *ChatHandler) applyWarpEgress(provider string, connData *ConnectionData) {
	if provider != "opencode" || connData == nil {
		return
	}
	settings := h.warpSettings()
	if settings == nil {
		return
	}
	if strings.TrimSpace(connData.ConnectionProxyURL) != "" {
		return
	}
	// Endpoint mode: operator-run WARP sidecars replace the local container
	// (the only shape that works when ZRouterX itself runs in Docker).
	// Rotation switches endpoint on refusal; health is TCP-probed with a
	// cached verdict. No healthy endpoint + fallback-direct armed leaves
	// the request direct; otherwise it stays strict on the first endpoint
	// and fails closed rather than leaking the real egress.
	if endpoints := warpegress.ValidEndpoints(settings.OpenCodeWarpEndpoints); len(endpoints) > 0 {
		ep, ok := warpegress.RotatorFor(endpoints).Current(context.Background())
		if !ok {
			if settings.OpenCodeWarpFallbackDirect {
				log.Warn("fallback", "opencode warp endpoints all unhealthy; leaving direct (fallback armed)")
				return
			}
			ep = endpoints[0]
		}
		connData.ProxyPoolID = ""
		connData.ConnectionProxyEnabled = true
		connData.ConnectionProxyURL = ep
		connData.StrictProxy = true
		connData.ResolvedProxyPool = "WARP (sidecar)"
		return
	}
	connData.ProxyPoolID = ""
	connData.ConnectionProxyEnabled = true
	connData.ConnectionProxyURL = warpegress.Default.URL()
	connData.StrictProxy = true
	// Name the egress for the usage log, like a resolved pool name.
	connData.ResolvedProxyPool = "WARP (local)"
}

// warpAwareOpencodeClosureError is opencodeClosureError with the warp lane:
// under warp, a free-tier refusal rotates the container and answers
// fail-closed instead of the classified refusal. Anything else — warp off,
// another provider, a non-refusal error — falls through unchanged.
func (h *ChatHandler) warpAwareOpencodeClosureError(ctx context.Context, provider, model string, err error) error {
	var ue *upstreamError
	if provider == "opencode" && h.warpEgressEnabled() &&
		errors.As(err, &ue) && isOpencodeFreeTierRefusal(provider, ue) {
		return h.warpRotationError(ctx, provider, model, ue)
	}
	return opencodeClosureError(provider, model, err)
}

// warpRotationError rotates the WARP container after a free-tier refusal and
// builds the fail-closed 503 the client retries on. The whole egress is
// replaced, so there is no pool to bench — the rotation IS the recovery, and
// the client is told to wait for it instead of the gateway replaying the
// request through the same refused address.
func (h *ChatHandler) warpRotationError(ctx context.Context, provider, model string, ue *upstreamError) error {
	detail := classifyOpencodeFreeTierRefusal(provider, ue.Body)
	// Endpoint mode rotates the sidecar instead of recreating a container.
	if settings := h.warpSettings(); settings != nil {
		if endpoints := warpegress.ValidEndpoints(settings.OpenCodeWarpEndpoints); len(endpoints) > 0 {
			res := warpegress.RotatorFor(endpoints).Rotate(ctx)
			retryAfterSec := 60
			var message string
			switch {
			case res.OK:
				retryAfterSec = 2
				message = fmt.Sprintf("OpenCode free tier refused this WARP egress (%s); switched to the next WARP sidecar endpoint. Retry in %ds.", detail.ErrorType, retryAfterSec)
			case res.Reused:
				message = fmt.Sprintf("OpenCode free tier refused this WARP egress (%s); only one WARP sidecar endpoint is configured, so there is nothing to rotate to — re-register the sidecar or add another endpoint. Retry in %ds.", detail.ErrorType, retryAfterSec)
			default:
				message = fmt.Sprintf("OpenCode free tier refused this WARP egress (%s); no other WARP sidecar endpoint probed healthy. Retry in %ds.", detail.ErrorType, retryAfterSec)
			}
			log.Warn("fallback", "opencode free-tier refusal under warp sidecar; returning rotation wait",
				"provider", provider, "model", model, "type", detail.ErrorType,
				"rotationOk", res.OK, "reused", res.Reused, "retryAfter", retryAfterSec)
			body, _ := json.Marshal(map[string]any{
				"error": map[string]any{
					"message":   message,
					"type":      "rotation_in_progress",
					"code":      http.StatusServiceUnavailable,
					"errorCode": "ROTATION_IN_PROGRESS",
				},
			})
			return &upstreamError{
				StatusCode: http.StatusServiceUnavailable,
				Body:       body,
				Header: http.Header{
					"Content-Type": []string{"application/json"},
					"Retry-After":  []string{fmt.Sprint(retryAfterSec)},
				},
			}
		}
	}
	rotation, rotErr := warpegress.Default.Rotate(ctx)
	retryAfterSec := warpRotationRetryAfter(rotation, rotErr)

	var message string
	switch {
	case rotErr != nil:
		// Docker missing, run failed, or the wait was cancelled: the
		// container did not rotate, so the client waits the long window
		// instead of hammering a dead egress.
		message = fmt.Sprintf("OpenCode free tier refused this WARP egress (%s); WARP rotation failed (%v). Retry in %ds.", detail.ErrorType, rotErr, retryAfterSec)
	case !rotation.OK:
		message = fmt.Sprintf("OpenCode free tier refused this WARP egress (%s); WARP rotation failed: the new container never came up healthy. Retry in %ds.", detail.ErrorType, retryAfterSec)
	case rotation.Reused:
		message = fmt.Sprintf("OpenCode free tier refused this WARP egress (%s); address was rotated recently. Retry in %ds.", detail.ErrorType, retryAfterSec)
	default:
		// The reference waits OPENCODE_ROTATION_RETRY_AFTER_MS (1500ms)
		// after a fresh registration before the client retries.
		message = fmt.Sprintf("OpenCode free tier refused this WARP egress (%s); WARP re-registered with address %s. Retry in %ds.", detail.ErrorType, rotation.IP, retryAfterSec)
	}
	log.Warn("fallback", "opencode free-tier refusal under warp; returning rotation wait",
		"provider", provider, "model", model, "type", detail.ErrorType,
		"rotationOk", rotation.OK, "reused", rotation.Reused, "retryAfter", retryAfterSec)
	body, _ := json.Marshal(map[string]any{
		"error": map[string]any{
			"message":   message,
			"type":      "rotation_in_progress",
			"code":      http.StatusServiceUnavailable,
			"errorCode": "ROTATION_IN_PROGRESS",
		},
	})
	header := http.Header{
		"Content-Type": []string{"application/json"},
		"Retry-After":  []string{fmt.Sprint(retryAfterSec)},
	}
	return &upstreamError{
		StatusCode: http.StatusServiceUnavailable,
		Body:       body,
		Header:     header,
	}
}

// warpRotationRetryAfter is the Retry-After (seconds) a rotation result
// advertises, shared by the handler and its tests.
func warpRotationRetryAfter(rotation warpegress.RotateResult, rotErr error) int {
	switch {
	case rotErr != nil || !rotation.OK:
		return 60
	case rotation.Reused:
		if s := int(math.Ceil(rotation.RetryAfter.Seconds())); s >= 1 {
			return s
		}
		return 1
	default:
		return 2
	}
}
