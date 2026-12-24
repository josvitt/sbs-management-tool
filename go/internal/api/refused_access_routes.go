package api

import (
	"regexp"

	"github.com/josvitt/sbs-management-tool/go/internal/reads"
)

var refusedAccessUserError = regexp.MustCompile(` must |^Give |There is no such|This switch takes|keeps its SSD settings|Only one of the switch's own`)

// refusedAccessWrites are the writes of Web Authentication Customization
// (reads/webauth_write.go) and of the SSD pages (reads/ssd.go).
func (s *Server) refusedAccessWrites() {
	w := func(path, what string, fn func(*reads.R, map[string]any) (reads.M, error), keys ...string) {
		s.writeRoute("advsec", path, what, func(r *reads.R, b map[string]any) (reads.M, error) {
			return fn(r, pick(b, keys...))
		}, refusedAccessUserError, nil)
	}
	w("/api/advsec/web-auth", "Web authentication language added", (*reads.R).AddWbaLanguage, "language", "isDefault")
	w("/api/advsec/web-auth/texts", "Web authentication texts changed", (*reads.R).EditWbaLanguage, "language", "page", "texts")
	w("/api/advsec/web-auth/default", "Web authentication default language set", (*reads.R).SetWbaDefault, "language")
	w("/api/advsec/web-auth/delete", "Web authentication language deleted", (*reads.R).DeleteWbaLanguage, "language")
	w("/api/advsec/ssd", "SSD passphrase control set", (*reads.R).SetSsdPassphraseControl, "control")
	w("/api/advsec/ssd/rule", "SSD rule added", (*reads.R).AddSsdRule, "userType", "name", "channel", "permission", "readMode")
	w("/api/advsec/ssd/rule/change", "SSD rule changed", (*reads.R).SetSsdRule, "rule", "permission", "readMode")
	w("/api/advsec/ssd/rule/delete", "SSD rule deleted", (*reads.R).DeleteSsdRule, "rule")
	w("/api/advsec/ssd/rule/restore", "SSD rules restored to default", (*reads.R).RestoreSsdRules, "rule", "all")
}
