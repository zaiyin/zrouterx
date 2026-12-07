// 9RouterX — this file is part of a port maintained by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	json "encoding/json/v2"
	"io"
	"net/http"
	"strings"

	"zrouterx/proxy/internal/handlers/chat"
	"zrouterx/proxy/internal/handlerutil"
	"zrouterx/proxy/internal/log"
	"zrouterx/proxy/internal/models"
)

// Prompt Injection CRUD + preview (9Router Pro Priority 3).
//
// One row is one target (a model or a combo) holding one injection: a system
// prompt (prepend/append) or a chat script (fake-history turns). The request
// path applies at most one target injection per request — global, then key,
// then target — so the preview endpoint shows exactly the stack a request
// for one model + key would get, without sending any request upstream.

// Bounds: a persona prompt in the wild runs 11K–102K characters, so the
// system-prompt ceiling sits well above that rather than at a round number
// that would cut a real persona in half.
const (
	maxPromptInjectionTargetLen  = 200
	maxPromptInjectionContentLen = 500000
	maxPromptInjectionTurns      = 20
	maxPromptInjectionTurnLen    = 200000
)

type promptInjectionRequest struct {
	TargetType string                    `json:"targetType"`
	Target     string                    `json:"target"`
	Kind       string                    `json:"kind"`
	Position   string                    `json:"position"`
	Content    string                    `json:"content"`
	Turns      []models.PromptScriptTurn `json:"turns"`
	Enabled    *bool                     `json:"enabled"`
}

// validatePromptInjectionRequest normalizes one write and reports the first
// problem as a client error. kind defaults to "system", position to
// "append", enabled to true on create (PUT keeps the stored value when the
// field is absent).
func validatePromptInjectionRequest(req *promptInjectionRequest, isCreate bool) error {
	req.TargetType = strings.ToLower(strings.TrimSpace(req.TargetType))
	if req.TargetType != "model" && req.TargetType != "combo" {
		return errBadRequest("targetType must be \"model\" or \"combo\"")
	}
	req.Target = strings.TrimSpace(req.Target)
	if req.Target == "" {
		return errBadRequest("target is required")
	}
	if len(req.Target) > maxPromptInjectionTargetLen {
		return errBadRequest("target is too long")
	}
	req.Kind = strings.ToLower(strings.TrimSpace(req.Kind))
	if req.Kind == "" {
		req.Kind = "system"
	}
	if req.Kind != "system" && req.Kind != "script" {
		return errBadRequest("kind must be \"system\" or \"script\"")
	}
	req.Position = strings.ToLower(strings.TrimSpace(req.Position))
	if req.Position == "" {
		req.Position = "append"
	}
	if req.Position != "prepend" && req.Position != "append" {
		return errBadRequest("position must be \"prepend\" or \"append\"")
	}
	if req.Kind == "system" {
		if strings.TrimSpace(req.Content) == "" {
			return errBadRequest("content is required for a system prompt injection")
		}
		if len(req.Content) > maxPromptInjectionContentLen {
			return errBadRequest("content is too long")
		}
		req.Turns = nil
	} else {
		if len(req.Turns) == 0 {
			return errBadRequest("turns are required for a chat script injection")
		}
		if len(req.Turns) > maxPromptInjectionTurns {
			return errBadRequest("too many script turns (max 20)")
		}
		for i := range req.Turns {
			role := strings.ToLower(strings.TrimSpace(req.Turns[i].Role))
			if role == "model" {
				role = "assistant"
			}
			if role != "user" && role != "assistant" {
				return errBadRequest("script turn roles must be \"user\" or \"assistant\"")
			}
			req.Turns[i].Role = role
			if strings.TrimSpace(req.Turns[i].Content) == "" {
				return errBadRequest("script turn content must not be empty")
			}
			if len(req.Turns[i].Content) > maxPromptInjectionTurnLen {
				return errBadRequest("script turn content is too long")
			}
		}
		req.Content = ""
	}
	if isCreate && req.Enabled == nil {
		enabled := true
		req.Enabled = &enabled
	}
	return nil
}

func errBadRequest(msg string) error { return &promptInjectionClientError{msg} }

type promptInjectionClientError struct{ msg string }

func (e *promptInjectionClientError) Error() string { return e.msg }

// HandleListPromptInjections handles GET /api/prompt-injections.
func (h *DashboardHandler) HandleListPromptInjections(w http.ResponseWriter, r *http.Request) {
	injections, err := h.Repo.ListPromptInjections()
	if err != nil {
		log.Error("prompt-injections", "list failed", "error", err)
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "failed to list prompt injections")
		return
	}
	if injections == nil {
		injections = []*models.PromptInjection{}
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"injections": injections})
}

// HandleCreatePromptInjection handles POST /api/prompt-injections. A target
// that already has an injection answers 409: one target holds one injection,
// and silently replacing it would drop the operator's persona.
func (h *DashboardHandler) HandleCreatePromptInjection(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	defer func() { _ = r.Body.Close() }()
	var req promptInjectionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := validatePromptInjectionRequest(&req, true); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if existing, err := h.Repo.GetPromptInjectionByTarget(req.TargetType, req.Target); err != nil {
		log.Error("prompt-injections", "duplicate check failed", "error", err)
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "failed to create prompt injection")
		return
	} else if existing != nil {
		handlerutil.WriteJSONError(w, http.StatusConflict, "target already has a prompt injection")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	inj, err := h.Repo.CreatePromptInjection(&models.PromptInjection{
		TargetType: req.TargetType, Target: req.Target, Kind: req.Kind,
		Position: req.Position, Content: req.Content, Turns: req.Turns, Enabled: enabled,
	})
	if err != nil {
		log.Error("prompt-injections", "create failed", "error", err)
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "failed to create prompt injection")
		return
	}
	handlerutil.WriteJSON(w, http.StatusCreated, map[string]any{"injection": inj})
}

// HandleUpdatePromptInjection handles PUT /api/prompt-injections/{id}.
func (h *DashboardHandler) HandleUpdatePromptInjection(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing injection id")
		return
	}
	existing, err := h.Repo.GetPromptInjectionByID(id)
	if err != nil {
		log.Error("prompt-injections", "load failed", "error", err)
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "failed to load prompt injection")
		return
	}
	if existing == nil {
		handlerutil.WriteJSONError(w, http.StatusNotFound, "prompt injection not found")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	defer func() { _ = r.Body.Close() }()
	var req promptInjectionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	// PUT is a full rewrite of the editable fields; absent fields keep the
	// stored value instead of zeroing it.
	if req.TargetType == "" {
		req.TargetType = existing.TargetType
	}
	if req.Target == "" {
		req.Target = existing.Target
	}
	if req.Kind == "" {
		req.Kind = existing.Kind
	}
	if req.Position == "" {
		req.Position = existing.Position
	}
	if req.Kind == "system" && req.Content == "" {
		req.Content = existing.Content
	}
	if req.Kind == "script" && req.Turns == nil {
		req.Turns = existing.Turns
	}
	if req.Enabled == nil {
		enabled := existing.Enabled
		req.Enabled = &enabled
	}
	if err := validatePromptInjectionRequest(&req, false); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if other, err := h.Repo.GetPromptInjectionByTarget(req.TargetType, req.Target); err != nil {
		log.Error("prompt-injections", "duplicate check failed", "error", err)
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "failed to update prompt injection")
		return
	} else if other != nil && other.ID != id {
		handlerutil.WriteJSONError(w, http.StatusConflict, "target already has a prompt injection")
		return
	}
	existing.TargetType, existing.Target = req.TargetType, req.Target
	existing.Kind, existing.Position = req.Kind, req.Position
	existing.Content, existing.Turns = req.Content, req.Turns
	existing.Enabled = *req.Enabled
	updated, err := h.Repo.UpdatePromptInjection(existing)
	if err != nil {
		log.Error("prompt-injections", "update failed", "error", err)
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "failed to update prompt injection")
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"injection": updated})
}

// HandleDeletePromptInjection handles DELETE /api/prompt-injections/{id}.
func (h *DashboardHandler) HandleDeletePromptInjection(w http.ResponseWriter, r *http.Request) {
	id := getURLParam(r, "id")
	if id == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "missing injection id")
		return
	}
	if err := h.Repo.DeletePromptInjection(id); err != nil {
		log.Error("prompt-injections", "delete failed", "error", err)
		handlerutil.WriteJSONError(w, http.StatusInternalServerError, "failed to delete prompt injection")
		return
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// promptInjectionLayer is one rung of the preview stack: what a request for
// this model + key would actually get, in application order.
type promptInjectionLayer struct {
	Source     string                    `json:"source"` // "global" | "key" | "target"
	TargetType string                    `json:"targetType,omitempty"`
	Target     string                    `json:"target,omitempty"`
	Kind       string                    `json:"kind"`
	Position   string                    `json:"position,omitempty"`
	Content    string                    `json:"content,omitempty"`
	Turns      []models.PromptScriptTurn `json:"turns,omitempty"`
	Enabled    bool                      `json:"enabled"`
}

// HandlePreviewPromptInjections handles POST /api/prompt-injections/preview.
// It resolves the stack only — no request is sent anywhere. model is the
// model as the client would send it (a combo name, an alias, or
// provider/model); keyId names the API key whose system prompt is the middle
// rung ("" means no key layer).
func (h *DashboardHandler) HandlePreviewPromptInjections(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	defer func() { _ = r.Body.Close() }()
	var req struct {
		Model     string `json:"model"`
		KeyID     string `json:"keyId"`
		ComboName string `json:"comboName"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		handlerutil.WriteJSONError(w, http.StatusBadRequest, "model is required")
		return
	}
	layers := []promptInjectionLayer{}
	if h.TokenSaver != nil && h.TokenSaver.SystemPromptEnabled() {
		if prefix := h.TokenSaver.SystemPromptPrefix(); prefix != "" {
			layers = append(layers, promptInjectionLayer{Source: "global", Kind: "system", Position: "prepend", Content: prefix, Enabled: true})
		}
		if suffix := h.TokenSaver.SystemPromptSuffix(); suffix != "" {
			layers = append(layers, promptInjectionLayer{Source: "global", Kind: "system", Position: "append", Content: suffix, Enabled: true})
		}
	}
	if req.KeyID != "" {
		if key, err := h.Repo.GetApiKeyByID(req.KeyID); err == nil && key != nil && key.SystemPrompt != "" {
			layers = append(layers, promptInjectionLayer{Source: "key", Kind: "system", Position: "append", Content: key.SystemPrompt, Enabled: true})
		}
	}
	provider, resolved := "", model
	if i := strings.Index(model, "/"); i > 0 {
		provider, resolved = model[:i], model[i+1:]
	}
	if inj, _ := chat.ResolveTargetInjection(h.Repo, r.Context(), model, req.ComboName, provider, resolved); inj != nil {
		layers = append(layers, promptInjectionLayer{
			Source: "target", TargetType: inj.TargetType, Target: inj.Target,
			Kind: inj.Kind, Position: inj.Position, Content: inj.Content,
			Turns: inj.Turns, Enabled: inj.Enabled,
		})
	}
	handlerutil.WriteJSON(w, http.StatusOK, map[string]any{"model": model, "layers": layers})
}
