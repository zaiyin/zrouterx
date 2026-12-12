// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/warpegress"
)

// WARP egress endpoints — port of the VansRouter fork's WARP lane
// (open-sse/services/warpEgress.js). The container is local Docker, the
// lane is off by default, and the dashboard is the only writer of the mode.
//
//   - GET /api/proxy-pools/warp — mode + container status.
//   - POST /api/proxy-pools/warp/rotate — recreate the container now.
//   - POST /api/proxy-pools/warp/mode — { mode: "none" | "warp" }.
//
// Rotation is a slow call by design (up to ~45s of readiness polling), so
// the rotate handler runs it on a detached context: a client that closes
// the tab mid-rotation must not abort the recreate halfway.

// HandleGetWarpEgress handles GET /api/proxy-pools/warp.
// Returns { mode, url, container, running, ip, lastRotation,
// cooldownRemainingMs, dockerAvailable }.
func (h *DashboardHandler) HandleGetWarpEgress(w http.ResponseWriter, r *http.Request) {
	mode := "none"
	endpoints := []string{}
	fallbackDirect := false
	if h.Repo != nil {
		settings, err := h.Repo.GetSettings()
		if err != nil {
			handlerutil.WriteJSONError(w, http.StatusInternalServerError, "cannot read settings")
			return
		}
		if settings != nil {
			mode = settings.OpenCodeEgressMode
			if mode == "" {
				mode = "none"
			}
			endpoints = warpegress.ValidEndpoints(settings.OpenCodeWarpEndpoints)
			fallbackDirect = settings.OpenCodeWarpFallbackDirect
		}
	}
	status := warpegress.Default.Status(r.Context())
	lastRotation := ""
	if !status.LastRotation.IsZero() {
		lastRotation = status.LastRotation.Format(time.RFC3339)
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
		"mode":                mode,
		"url":                 status.URL,
		"container":           status.Container,
		"running":             status.Running,
		"ip":                  status.IP,
		"lastRotation":        lastRotation,
		"cooldownRemainingMs": status.CooldownRemainingMs,
		"dockerAvailable":     status.DockerAvailable,
		"endpoints":           endpoints,
		"endpointMode":        len(endpoints) > 0,
		"fallbackDirect":      fallbackDirect,
	})
}

// HandleRotateWarpEgress handles POST /api/proxy-pools/warp/rotate.
// Returns { ok, ip, reused, retryAfterMs } — ok=false when the new
// container never probed healthy, with error naming the cause.
func (h *DashboardHandler) HandleRotateWarpEgress(w http.ResponseWriter, r *http.Request) {
	// Endpoint mode rotates the sidecar list; there is no container.
	if h.Repo != nil {
		if settings, err := h.Repo.GetSettings(); err == nil && settings != nil {
			if endpoints := warpegress.ValidEndpoints(settings.OpenCodeWarpEndpoints); len(endpoints) > 0 {
				res := warpegress.RotatorFor(endpoints).Rotate(r.Context())
				resp := map[string]any{"ok": res.OK, "reused": res.Reused, "retryAfterMs": 0}
				if !res.OK {
					resp["error"] = "no other WARP sidecar endpoint probed healthy"
					resp["retryAfterMs"] = 60_000
				}
				handlerutil.WriteJSON(w, http.StatusOK, resp)
				return
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	result, err := warpegress.Default.Rotate(ctx)
	if err != nil {
		handlerutil.WriteJSON(w, http.StatusOK, map[string]any{
			"ok":           false,
			"error":        err.Error(),
			"retryAfterMs": 60_000,
		})
		return
	}
	resp := map[string]any{
		"ok":           result.OK,
		"ip":           result.IP,
		"reused":       result.Reused,
		"retryAfterMs": result.RetryAfterMs,
	}
	if !result.OK {
		resp["error"] = "the new WARP container never probed healthy (warp=on not seen)"
		resp["retryAfterMs"] = 60_000
	}
	handlerutil.WriteJSON(w, http.StatusOK, resp)
}

// HandleSetWarpEgressMode handles POST /api/proxy-pools/warp/mode.
// Body: { mode: "none" | "warp" }. Anything else is a 400: the mode is a
// closed set, and an unknown value must not arm an egress by accident.
func (h *DashboardHandler) HandleSetWarpEgressMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Mode           string    `json:"mode"`
		Endpoints      *[]string `json:"endpoints"`
		FallbackDirect *bool     `json:"fallbackDirect"`
	}
	if raw, err := io.ReadAll(r.Body); err != nil || len(raw) == 0 {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing request body")
		return
	} else if err := json.Unmarshal(raw, &body); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "body must carry {\"mode\": \"none\" | \"warp\"}")
		return
	}
	mode := strings.TrimSpace(body.Mode)
	if mode != "none" && mode != "warp" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "mode must be \"none\" or \"warp\"")
		return
	}
	if h.Repo == nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "no repository")
		return
	}
	updates := map[string]any{"opencodeEgressMode": mode}
	if body.Endpoints != nil {
		valid := warpegress.ValidEndpoints(*body.Endpoints)
		if len(valid) != len(*body.Endpoints) {
			handlerutil.WriteJSONError(w, http.StatusBadRequest, "endpoints must be socks5:// or http(s):// proxy URLs (max 8, no duplicates)")
			return
		}
		updates["opencodeWarpEndpoints"] = valid
	}
	if body.FallbackDirect != nil {
		updates["opencodeWarpFallbackDirect"] = *body.FallbackDirect
	}
	if err := h.Repo.UpdateSettingsRaw(updates); err != nil {
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "cannot save mode")
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": mode})
}
