// 9RouterX — ported & modified by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package chat

import (
	"context"
	"strings"

	"zrouterx/proxy/internal/db"
	"zrouterx/proxy/internal/models"
	"zrouterx/proxy/internal/tokensaver"
	"zrouterx/proxy/internal/translator"
)

// prompt_injection.go resolves and applies per-model / per-combo prompt
// injections (9Router Pro Priority 3) on the request path.
//
// TARGET MATCHING — the model a client asks for can arrive in several
// spellings, and the injection must follow the model the request actually
// serves, not the spelling the client happened to use:
//
//   - A combo target matches the combo the request walks: the ComboName the
//     combo dispatcher carries, the combo name on the dispatch context, or
//     the requested model itself when it names a combo.
//   - A model target matches, in order: the requested model exactly as the
//     client sent it (so an alias or a bare name the client typed matches
//     the row the operator wrote for it), the resolved "provider/model" the
//     attempt is about to serve, and the bare resolved model name. The first
//     candidate with an enabled row wins; later candidates are not tried.
//   - All comparisons are case-insensitive on the normalized target
//     (db.NormalizePromptTarget). "openai/gpt-4o" and "gpt-4o" are different
//     targets — the matcher tries both spellings instead of stripping a
//     prefix, so a row for one never silently claims the other.
//
// PRECEDENCE — at most ONE target injection per request, on top of the two
// layers that already exist (global prefix/suffix, then per-key system
// prompt), so the stack is global → key → target and never more than three
// injections. When a request walks a combo AND the member model being tried
// has its own injection, the COMBO injection wins: the combo is the
// operator's explicit routing-level persona, and letting both stack would
// make the fourth layer the spec forbids. A single-model request has no
// combo layer, so its model injection applies directly.
//
// WIRING — injection happens in tryForwardWithConnection, the one choke
// point both the single-model path (via handleAccountFallback) and the combo
// path (direct, per member attempt) funnel through, right after
// applyTokenSavers and before any OpenAI→Claude conversion. Each attempt
// starts from the client's pristine body (the combo rebuilds it per member,
// the single path reuses it per account), and the injector is idempotent, so
// a retry to another account — or a failover to the next combo member —
// never stacks a second copy. A member failover re-resolves the target
// against THAT member, so a model injection follows its model down the
// ladder instead of riding along from the member that failed.
//
// Fail-open throughout: a missing repo, a failed read, or a disabled row
// leaves the body untouched, and the injector itself never fails a request.

// ResolveTargetInjection finds the one target injection for a request, or
// (nil, "") when no target matches. requestedModel is the model as the
// client sent it; comboName is the combo the dispatcher is walking ("" when
// none); provider/model name the member this attempt serves.
func ResolveTargetInjection(repo *db.Repo, ctx context.Context, requestedModel, comboName, provider, model string) (*models.PromptInjection, string) {
	if repo == nil {
		return nil, ""
	}
	enabled, err := repo.ListEnabledPromptInjections()
	if err != nil || len(enabled) == 0 {
		return nil, ""
	}
	byTarget := make(map[string]*models.PromptInjection, len(enabled))
	for _, inj := range enabled {
		byTarget[inj.TargetType+"\x00"+inj.Target] = inj
	}
	// Combo first: the dispatcher's combo, the combo on the context, then
	// the requested model itself when it names a combo.
	comboNames := []string{comboName, comboDispatchFrom(ctx), requestedModel}
	seen := make(map[string]bool, len(comboNames))
	for _, name := range comboNames {
		norm := db.NormalizePromptTarget(name)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		if inj, ok := byTarget["combo\x00"+norm]; ok {
			return inj, norm
		}
	}
	// Then the model: requested spelling, resolved provider/model, bare model.
	candidates := []string{requestedModel, provider + "/" + model, model}
	seen = make(map[string]bool, len(candidates))
	for _, cand := range candidates {
		norm := db.NormalizePromptTarget(cand)
		if norm == "" || norm == "/" || seen[norm] {
			continue
		}
		seen[norm] = true
		if inj, ok := byTarget["model\x00"+norm]; ok {
			return inj, norm
		}
	}
	return nil, ""
}

// applyPromptInjection applies the resolved target injection to body and
// returns the (possibly unchanged) body. It is called from
// tryForwardWithConnection after applyTokenSavers, so the target layer lands
// after global and key — the stack order the precedence rule fixes.
func (h *ChatHandler) applyPromptInjection(ctx context.Context, body []byte, claudeNative bool, provider, model, requestedModel, comboName string) []byte {
	if h == nil || h.Repo == nil {
		return body
	}
	if requestedModel == "" {
		requestedModel = translator.RequestedModelFromContext(ctx)
	}
	if comboName == "" {
		comboName = comboDispatchFrom(ctx)
	}
	inj, _ := ResolveTargetInjection(h.Repo, ctx, requestedModel, comboName, provider, model)
	if inj == nil {
		return body
	}
	switch inj.Kind {
	case "script":
		turns := make([]tokensaver.ChatScriptTurn, 0, len(inj.Turns))
		for _, t := range inj.Turns {
			role := strings.ToLower(strings.TrimSpace(t.Role))
			if role == "model" {
				role = "assistant"
			}
			if role != "user" && role != "assistant" {
				continue
			}
			if strings.TrimSpace(t.Content) == "" {
				continue
			}
			turns = append(turns, tokensaver.ChatScriptTurn{Role: role, Content: t.Content})
		}
		if len(turns) == 0 {
			return body
		}
		if out, did := tokensaver.InjectChatScript(body, claudeNative, turns); did {
			return out
		}
		return body
	default: // "system" (and any unknown kind reads as a system prompt)
		if strings.TrimSpace(inj.Content) == "" {
			return body
		}
		if out, did := tokensaver.InjectTargetSystemPrompt(body, claudeNative, inj.Content, inj.Position == "prepend"); did {
			return out
		}
		return body
	}
}
