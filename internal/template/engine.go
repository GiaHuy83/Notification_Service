package template

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"notification-service/internal/domain"
)

var (
	placeholderRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}`)
	sensitiveKeys = map[string]bool{
		"otp":               true,
		"otp_code":          true,
		"code":              true,
		"pin":               true,
		"token":             true,
		"reset_token":       true,
		"verification_code": true,
		"password":          true,
		"secret":            true,
	}
	otpInlineRe = regexp.MustCompile(`\b\d{4,8}\b`)
)

// Engine renders notification templates with strict missing-variable validation.
type Engine struct{}

// NewEngine creates a TemplateEngine.
func NewEngine() *Engine {
	return &Engine{}
}

// Render substitutes all `{{var_name}}` placeholders in subject and body.
// If any placeholder is missing from `vars`, returns a wrapped domain.ErrMissingTemplateVar.
func (e *Engine) Render(subjectTpl, bodyTpl string, vars map[string]string) (string, string, error) {
	missingSet := make(map[string]struct{})

	renderOne := func(tpl string) string {
		return placeholderRe.ReplaceAllStringFunc(tpl, func(match string) string {
			sub := placeholderRe.FindStringSubmatch(match)
			if len(sub) < 2 {
				return match
			}
			key := sub[1]
			val, ok := vars[key]
			if !ok {
				missingSet[key] = struct{}{}
				return match
			}
			return val
		})
	}

	renderedSubject := renderOne(subjectTpl)
	renderedBody := renderOne(bodyTpl)

	if len(missingSet) > 0 {
		missing := make([]string, 0, len(missingSet))
		for k := range missingSet {
			missing = append(missing, k)
		}
		sort.Strings(missing)
		return "", "", fmt.Errorf("%w: %s", domain.ErrMissingTemplateVar, strings.Join(missing, ", "))
	}

	return renderedSubject, renderedBody, nil
}

// ExtractVariables returns the sorted list of unique `{{var_name}}` placeholders in a template.
func (e *Engine) ExtractVariables(templates ...string) []string {
	seen := make(map[string]struct{})
	for _, tpl := range templates {
		for _, m := range placeholderRe.FindAllStringSubmatch(tpl, -1) {
			if len(m) >= 2 {
				seen[m[1]] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// MaskVariablesForLog returns a copy of variables with sensitive keys (OTP, tokens, passwords) redacted.
func MaskVariablesForLog(vars map[string]string) map[string]string {
	if len(vars) == 0 {
		return nil
	}
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		lower := strings.ToLower(strings.TrimSpace(k))
		if sensitiveKeys[lower] || strings.Contains(lower, "otp") || strings.Contains(lower, "secret") || strings.Contains(lower, "password") || strings.Contains(lower, "token") {
			out[k] = "[REDACTED]"
		} else {
			out[k] = v
		}
	}
	return out
}

// MaskSensitiveText redacts likely OTP codes from log previews.
func MaskSensitiveText(text string) string {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "otp") || strings.Contains(lower, "verification") || strings.Contains(lower, "mã xác thực") || strings.Contains(lower, "code") {
		return otpInlineRe.ReplaceAllString(text, "******")
	}
	return text
}
