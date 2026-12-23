package discord

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/i18n/i18ntest"
)

func testMessages() messages {
	msgs, err := newMessages(i18n.English, testLog())
	if err != nil {
		panic(err)
	}
	return msgs
}

func declaredMessages() map[string][]string {
	return map[string][]string{
		"discord.setting.token":                                {},
		"discord.setting.owner":                                {},
		"discord.setting.allowed_users":                        {},
		"discord.setting.allowed_roles":                        {},
		"discord.setting.allowed_channels":                     {},
		"discord.setting.ignored_channels":                     {},
		"discord.setting.allow_all_users":                      {},
		"discord.setting.allow_bots":                           {},
		"discord.setting.require_mention":                      {},
		"discord.setting.thread_require_mention":               {},
		"discord.setting.free_response_channels":               {},
		"discord.setting.sessions_per_user":                    {},
		"discord.setting.thread_sessions_per_user":             {},
		"discord.setting.agent":                                {},
		"discord.setting.verbosity":                            {},
		"discord.setting.banner":                               {},
		"discord.setting.context_messages":                     {},
		"discord.setting.playbook":                             {},
		"discord.setting.tidy_pings":                           {},
		"discord.setting.heads_file":                           {},
		"discord.setting.message_deletes":                      {},
		"discord.help.channel_read":                            {},
		"discord.help.channel_post":                            {},
		"discord.help.user_dm":                                 {},
		"discord.help.turn_quiet":                              {},
		"discord.help.message_reply":                           {},
		"discord.help.message_react":                           {},
		"discord.help.message_unreact":                         {},
		"discord.help.message_edit":                            {},
		"discord.help.message_delete":                          {},
		"discord.help.thread_list":                             {},
		"discord.help.thread_archive":                          {},
		"discord.help.thread_unarchive":                        {},
		"discord.help.pins":                                    {},
		"discord.help.pin":                                     {},
		"discord.help.unpin":                                   {},
		"discord.param.channel_id":                             {},
		"discord.param.user_id":                                {},
		"discord.param.thread_id":                              {},
		"discord.param.limit":                                  {},
		"discord.param.after":                                  {},
		"discord.param.text":                                   {},
		"discord.param.reply_to":                               {},
		"discord.param.message_id":                             {},
		"discord.param.emoji_add":                              {},
		"discord.param.emoji_remove":                           {},
		"discord.param.new_body":                               {},
		"discord.command.no_messages":                          {},
		"discord.command.no_threads":                           {},
		"discord.command.attachments":                          {"Count", "Name"},
		"discord.result.posted":                                {"ID"},
		"discord.result.dm_sent":                               {"ID"},
		"discord.result.turn_quiet":                            {},
		"discord.dm.refused":                                   {},
		"discord.dm.closed":                                    {},
		"discord.dm.rate_limited":                              {},
		"discord.dm.no_user":                                   {},
		"discord.dm.recipient_limit":                           {},
		"discord.dm.turn_limit":                                {"Limit"},
		"discord.turn.quiet_refused":                           {},
		"discord.pause.cost":                                   {},
		"discord.pause.tokens":                                 {},
		"discord.pause.cohort_cost":                            {},
		"discord.pause.cohort_tokens":                          {},
		"discord.pause.unknown":                                {},
		"discord.result.replied":                               {"ID"},
		"discord.result.reacted":                               {},
		"discord.result.unreacted":                             {},
		"discord.result.edited":                                {},
		"discord.result.deleted":                               {},
		"discord.result.archived":                              {},
		"discord.result.unarchived":                            {},
		"discord.result.pinned":                                {},
		"discord.result.unpinned":                              {},
		"discord.files.refused":                                {"Names"},
		"discord.files.refused_more":                           {"Names", "Count"},
		"discord.command.embed":                                {},
		"discord.undelivered":                                  {},
		"discord.bindings.write_failed":                        {},
		"discord.bindings.unreadable":                          {},
		"discord.bind.failed":                                  {},
		"discord.bind.menu_retired":                            {},
		"discord.notice.no_detail":                             {},
		"discord.channel.unknown":                              {},
		"discord.control.unavailable":                          {},
		"discord.menu.not_allowed":                             {},
		"discord.choice.gone":                                  {},
		"discord.run.failed":                                   {},
		"discord.notice.failed":                                {},
		"discord.choice.refused":                               {},
		"discord.choice.saved":                                 {"Value"},
		"discord.thread.public_denied":                         {},
		"discord.thread.private_opened":                        {"Channel"},
		"discord.thread.private_denied":                        {},
		"discord.thread.untitled":                              {},
		"discord.stop.none":                                    {},
		"discord.stop.done":                                    {},
		"discord.store.unavailable":                            {},
		"discord.verbosity.unknown":                            {"Level"},
		"discord.verbosity.set":                                {"Level"},
		"discord.gate.denied":                                  {},
		"discord.run.done":                                     {},
		"discord.save.lost":                                    {},
		"discord.save.unreadable":                              {},
		"discord.progress.running":                             {},
		"discord.progress.done":                                {},
		"discord.progress.failed":                              {},
		"discord.progress.interrupted":                         {},
		"discord.progress.actions":                             {"Count"},
		"discord.notice.unexpected":                            {},
		"discord.notice.render_failed":                         {},
		"discord.notice.agent.vendor_down":                     {"Vendor", "Model"},
		"discord.notice.agent.fallback_down":                   {"Vendor", "FallbackVendor"},
		"discord.notice.health.interface_declaration":          {},
		"discord.notice.health.interface_icon":                 {},
		"discord.notice.health.interface_text":                 {},
		"discord.notice.health.interface_catalog":              {},
		"discord.notice.health.interface_verb":                 {},
		"discord.notice.approval.request_not_waiting":          {"Request"},
		"discord.notice.session.choice_refused":                {"Name"},
		"discord.notice.session.not_checkpointable":            {"Name"},
		"discord.notice.host.offline":                          {"Host"},
		"discord.notice.host.exists":                           {"Name"},
		"discord.notice.host.key_mismatch":                     {"Host"},
		"discord.notice.host.key_weak":                         {"Host"},
		"discord.notice.host.provision_failed":                 {"Host", "Reason"},
		"discord.notice.host.key_store_failed":                 {"Path", "Reason"},
		"discord.notice.host.register_failed":                  {"Host", "Reason"},
		"discord.notice.quota.low":                             {"Backend", "Account", "Percent"},
		"discord.notice.skill.pending":                         {"Key"},
		"discord.notice.session.checks_red":                    {"Name", "Number"},
		"discord.notice.mcp.import_tracked":                    {"From"},
		"discord.notice.approval.reminder":                     {"Name", "Approval"},
		"discord.notice.memory.ceiling":                        {"Name"},
		"discord.notice.memory.ceiling_limit":                  {"Name", "Limit"},
		"discord.notice.notices.held_lost":                     {"Count"},
		"discord.notice.issue.task_undelivered":                {"Issue", "Count"},
		"discord.notice.notices.undelivered":                   {"Count"},
		"discord.notice.approval.pick_malformed":               {"Name"},
		"discord.notice.approval.pick_not_owned":               {"Name"},
		"discord.notice.approve.ask_unauthenticated":           {"Name"},
		"discord.notice.mcp.header_unauthenticated":            {"Name"},
		"discord.notice.mcp.header_not_yours":                  {"Name"},
		"discord.notice.mcp.header_unavailable":                {"Name"},
		"discord.notice.mcp.header_insecure":                   {"Name"},
		"discord.notice.account.token_refused":                 {"Name", "Command"},
		"discord.notice.account.token_exhausted":               {"Name"},
		"discord.notice.session.not_found":                     {"Name"},
		"discord.notice.session.exists":                        {"Name"},
		"discord.notice.agent.unknown":                         {"Name"},
		"discord.notice.session.created":                       {"Name"},
		"discord.notice.session.closed":                        {"Name"},
		"discord.notice.setting.invalid":                       {"Setting", "Value"},
		"discord.notice.setting.missing":                       {"Settings"},
		"discord.notice.node.merged":                           {},
		"discord.notice.compact.unavailable":                   {"Reason"},
		"discord.notice.compaction.done":                       {},
		"discord.notice.address.plaintext_refused":             {"Address"},
		"discord.notice.compact.timeout_invalid":               {},
		"discord.notice.compact.instruction_refused":           {},
		"discord.notice.compact.no_thread":                     {},
		"discord.notice.session.limit":                         {"Count"},
		"discord.notice.home.missing":                          {},
		"discord.notice.host.none_registered":                  {},
		"discord.notice.service.control_unavailable":           {},
		"discord.notice.model.required":                        {},
		"discord.notice.cmd.explicit_refused":                  {},
		"discord.notice.value.invalid":                         {"Field", "Value"},
		"discord.notice.agent.shared_refused":                  {"Agent"},
		"discord.notice.approval.mode_unknown":                 {"Mode", "Modes"},
		"discord.notice.agent.exists":                          {"Name"},
		"discord.notice.agent.invalid_name":                    {"Name"},
		"discord.notice.agent.not_found":                       {"Name"},
		"discord.notice.home.type_unsupported":                 {"Type"},
		"discord.notice.entity.not_found":                      {"Kind", "Name"},
		"discord.notice.entity.unknown":                        {"Kind", "Name"},
		"discord.notice.schedule.not_found":                    {"Name"},
		"discord.notice.channel.kind_under":                    {"Channel", "Kind", "Kinds"},
		"discord.notice.channel.kind_home":                     {"Channel", "Kind", "Kinds"},
		"discord.notice.value.invalid_hint":                    {"Field", "Value", "Hint"},
		"discord.notice.session.close_dirty":                   {"Name"},
		"discord.notice.health.connected":                      {},
		"discord.notice.health.signed_in_as":                   {"Name"},
		"discord.notice.health.not_logged_in":                  {},
		"discord.notice.health.rate_limited":                   {},
		"discord.notice.health.credentials_refused":            {},
		"discord.notice.health.unreachable":                    {"Reason"},
		"discord.notice.health.env_missing":                    {"Name"},
		"discord.notice.health.remedy_run":                     {"Command"},
		"discord.notice.health.remedy_env_restart":             {"Name"},
		"discord.notice.account.fallback":                      {"From", "To"},
		"discord.notice.account.no_quota":                      {"Backend", "Account"},
		"discord.notice.turn.interrupted":                      {},
		"discord.notice.session.resume_lost":                   {},
		"discord.notice.health.repo_access_unreadable":         {"Repo", "Reason"},
		"discord.notice.project.not_found":                     {"Name"},
		"discord.notice.project.exists":                        {"Name"},
		"discord.notice.repo.not_in_project":                   {"Repo", "Project"},
		"discord.notice.repo.ambiguous":                        {"Project", "Repos"},
		"discord.notice.repo.not_found":                        {"Name"},
		"discord.notice.memory.restored":                       {"Key"},
		"discord.notice.skill.approved":                        {"Key"},
		"discord.notice.skill.revoked":                         {"Key"},
		"discord.notice.project.no_repo":                       {"Name"},
		"discord.notice.session.project_set":                   {"Name", "Project"},
		"discord.notice.session.access_refused":                {"Reason"},
		"discord.notice.turn.mcp_signin_required":              {"Name", "Command"},
		"discord.notice.turn.mcp_signin_expired":               {"Names"},
		"discord.notice.turn.token_ceiling":                    {"Spent", "Margin"},
		"discord.notice.connector.sign_in":                     {"Family", "Instance", "Kind", "Link"},
		"discord.notice.connector.sign_in_oauth":               {"Family", "Instance", "Kind", "Link"},
		"discord.notice.connector.sign_in_link_stays":          {"Family", "Instance"},
		"discord.notice.connector.reconnect":                   {"Family", "Instance", "Kind"},
		"discord.notice.connector.notice":                      {"Text"},
		"discord.notice.connector.add_requested":               {"Command", "Family", "Instance", "Kind"},
		"discord.notice.daemon.env_requested":                  {"Key", "Reason"},
		"discord.notice.selftools.failed_asked":                {"Detail", "Subject"},
		"discord.notice.selftools.failed_direct":               {"Detail", "Subject"},
		"discord.notice.selftools.failed_steward":              {"Detail", "Subject"},
		"discord.notice.operator.ledger_unreadable":            {"Family"},
		"discord.notice.connector.withdraw_stuck":              {"Family", "Instance"},
		"discord.notice.operator.post_undrawn":                 {"Family"},
		"discord.notice.connector.link_unrecorded":             {},
		"discord.notice.selftools.ran_asked":                   {"Subject"},
		"discord.notice.selftools.ran_direct":                  {"Subject"},
		"discord.notice.selftools.ran_steward":                 {"Subject"},
		"discord.notice.selftools.refused":                     {"Detail", "Subject"},
		"discord.notice.daemon.restart_resumed":                {},
		"discord.notice.session.banner.short":                  {"Name", "Project"},
		"discord.notice.session.banner.short_no_project":       {"Name"},
		"discord.notice.session.base_ignored_hidden":           {},
		"discord.notice.session.base_ignored_shared_hidden":    {},
		"discord.notice.session.banner.not_git":                {"Command", "Name", "Project", "Repo"},
		"discord.notice.session.banner.not_git_model":          {"Command", "Model", "Name", "Project", "Repo"},
		"discord.notice.session.banner.shared":                 {"Command", "Name", "Project", "Repo"},
		"discord.notice.session.banner.shared_model":           {"Command", "Model", "Name", "Project", "Repo"},
		"discord.notice.session.banner.worktree":               {"Branch", "Command", "Name", "Path", "Project", "Repo"},
		"discord.notice.session.banner.worktree_model":         {"Branch", "Command", "Model", "Name", "Path", "Project", "Repo"},
		"discord.notice.session.banner.no_repo_worktree":       {"Branch", "Command", "Name", "Path"},
		"discord.notice.session.banner.no_repo_worktree_model": {"Branch", "Command", "Model", "Name", "Path"},
		"discord.notice.session.banner.no_repo_shared":         {"Command", "Name"},
		"discord.notice.session.banner.no_repo_shared_model":   {"Command", "Model", "Name"},
		"discord.notice.session.banner.no_repo_not_git":        {"Command", "Name"},
		"discord.notice.session.banner.no_repo_not_git_model":  {"Command", "Model", "Name"},
		"discord.notice.session.base_ignored":                  {"Ref"},
		"discord.notice.session.base_ignored_shared":           {"Ref"},
		"discord.notice.session.launch_failed":                 {"Detail", "Name"},
		"discord.notice.session.mcp_profile":                   {"Dropped", "Kept", "Role"},
		"discord.notice.session.mcp_profile.dropped_none":      {"Kept", "Role"},
		"discord.notice.session.mcp_profile.kept_none":         {"Dropped", "Role"},
		"discord.notice.session.mcp_profile.none":              {"Role"},
		"discord.notice.session.pr_closed":                     {"Name", "Number"},
		"discord.notice.session.prepare_failed":                {"Detail", "Name"},
		"discord.notice.session.pr_merged":                     {"Name", "Number"},
		"discord.notice.session.workdir_gone":                  {"Detail", "Name"},
		"discord.setup.about":                                  {},
		"discord.setup.intro":                                  {},
		"discord.setup.token":                                  {},
		"discord.setup.token_hint":                             {},
		"discord.setup.user":                                   {},
		"discord.setup.user_hint":                              {},
		"discord.setup.probe":                                  {},
		"discord.setup.ok":                                     {"Name"},
		"discord.setup.refused":                                {},
		"discord.setup.empty":                                  {},
		"discord.slash.set":                                    {},
		"discord.slash.set.home":                               {},
		"discord.slash.set.home.channel":                       {},
		"discord.slash.set.source":                             {},
		"discord.slash.set.source.path":                        {},
		"discord.slash.session.new":                            {},
		"discord.slash.session.switch":                         {},
		"discord.slash.session.switch.name":                    {},
		"discord.slash.session.switch.vendor":                  {},
		"discord.slash.session.switch.cmd":                     {},
		"discord.slash.session.switch.model":                   {},
		"discord.slash.session.switch.handoff":                 {},
		"discord.slash.session.move":                           {},
		"discord.slash.session.move.name":                      {},
		"discord.slash.session.move.host":                      {},
		"discord.slash.session.move.wait":                      {},
		"discord.slash.session.interrupt":                      {},
		"discord.slash.session.interrupt.name":                 {},
		"discord.slash.project":                                {},
		"discord.slash.project.list":                           {},
		"discord.slash.project.show":                           {},
		"discord.slash.project.show.name":                      {},
		"discord.slash.role":                                   {},
		"discord.slash.role.list":                              {},
		"discord.slash.role.show":                              {},
		"discord.slash.role.show.principal":                    {},
		"discord.slash.role.grant":                             {},
		"discord.slash.role.grant.principal":                   {},
		"discord.slash.role.grant.role":                        {},
		"discord.slash.role.grant.label":                       {},
		"discord.slash.role.revoke":                            {},
		"discord.slash.role.revoke.principal":                  {},
		"discord.slash.role.map":                               {},
		"discord.slash.role.map.add":                           {},
		"discord.slash.role.map.add.group":                     {},
		"discord.slash.role.map.add.role":                      {},
		"discord.slash.role.map.remove":                        {},
		"discord.slash.role.map.remove.group":                  {},
		"discord.slash.role.map.list":                          {},
		"discord.slash.session":                                {},
		"discord.slash.session.create.name":                    {},
		"discord.slash.session.create.cmd":                     {},
		"discord.slash.session.create.shared":                  {},
		"discord.slash.session.create.backend":                 {},
		"discord.slash.session.create.project":                 {},
		"discord.slash.session.create.clone":                   {},
		"discord.slash.session.create.host":                    {},
		"discord.slash.session.create.model":                   {},
		"discord.slash.session.create.account":                 {},
		"discord.slash.session.create.effort":                  {},
		"discord.slash.session.close":                          {},
		"discord.slash.session.close.name":                     {},
		"discord.slash.session.close.force":                    {},
		"discord.slash.session.list":                           {},
		"discord.slash.session.who":                            {},
		"discord.slash.session.who.name":                       {},
		"discord.slash.service":                                {},
		"discord.slash.service.restart":                        {},
		"discord.slash.service.update":                         {},
		"discord.slash.service.update.no_pull":                 {},
		"discord.slash.stop":                                   {},
		"discord.slash.verbosity":                              {},
		"discord.slash.verbosity.level":                        {},
		"discord.slash.verbosity.level.silent":                 {},
		"discord.slash.verbosity.level.quiet":                  {},
		"discord.slash.verbosity.level.actions":                {},
		"discord.slash.verbosity.level.full":                   {},
	}
}

func TestGatewayCatalogIsComplete(t *testing.T) {
	i18ntest.CheckDeclared(t, declaredMessages(), localeRoot{})
}

const keyVar = "key"

type keyCall struct {
	where   token.Position
	name    string
	key     string
	literal bool
	misuse  bool
}

const (
	gatewayPkg   = "github.com/Herrscherd/herrscher-discord-gateway"
	contractsPkg = "github.com/Herrscherd/herrscher-contracts"
	catalogPkg   = contractsPkg + "/i18n"
)

func TestEveryKeyTheCodeUsesIsDeclared(t *testing.T) {
	fset := token.NewFileSet()
	files := productionFiles(t, fset)
	info := productionTypes(t, fset, files)
	used := make(map[string]bool)
	for _, file := range files {
		for _, decl := range file.Decls {
			for _, call := range keyFindings(fset, info, decl) {
				checkKeyCall(t, call, used)
			}
		}
	}
	for key := range declaredMessages() {
		if !used[key] {
			t.Errorf("key %q is declared but no code uses it", key)
		}
	}
}

func checkKeyCall(t *testing.T, call keyCall, used map[string]bool) {
	t.Helper()
	if call.misuse {
		t.Errorf("%s: the key parameter is used in a form the analysis cannot follow", call.where)
		return
	}
	if !call.literal {
		t.Errorf("%s: the key of %s is neither a string literal nor a package constant", call.where, call.name)
		return
	}
	used[call.key] = true
	if _, declared := declaredMessages()[call.key]; !declared {
		t.Errorf("%s: key %q is used by the code but not declared", call.where, call.key)
	}
}

func productionFiles(t *testing.T, fset *token.FileSet) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		if filepath.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Clean(name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	return files
}

func productionTypes(t *testing.T, fset *token.FileSet, files []*ast.File) *types.Info {
	t.Helper()
	info := &types.Info{
		Defs:  make(map[*ast.Ident]types.Object),
		Uses:  make(map[*ast.Ident]types.Object),
		Types: make(map[ast.Expr]types.TypeAndValue),
	}
	conf := types.Config{
		Importer: importer.ForCompiler(fset, "source", nil),
		Error:    func(err error) { t.Error(err) },
	}
	if _, err := conf.Check(gatewayPkg, fset, files, info); err != nil {
		t.Fatal(err)
	}
	return info
}

func keyFindings(fset *token.FileSet, info *types.Info, decl ast.Decl) []keyCall {
	param := funnelKeyParam(decl, info)
	allowed := make(map[*ast.Ident]bool)
	var findings []keyCall
	ast.Inspect(decl, func(node ast.Node) bool {
		if lit, isLit := node.(*ast.CompositeLit); isLit {
			findings = append(findings, declaredTextFindings(fset, info, lit)...)
			return true
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		index, isKeyCall := relayKeyIndex(call, info)
		if !isKeyCall || len(call.Args) <= index {
			return true
		}
		arg := call.Args[index]
		if ident, isIdent := arg.(*ast.Ident); isIdent && param != nil && info.Uses[ident] == param {
			allowed[ident] = true
			return true
		}
		findings = append(findings, keyCallOfArg(fset, call, arg, info))
		return true
	})
	if param != nil {
		findings = append(findings, unexplainedKeyUses(fset, decl, info, param, allowed)...)
	}
	return findings
}

func funnelKeyParam(decl ast.Decl, info *types.Info) types.Object {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok {
		return nil
	}
	method, ok := info.Defs[fn.Name].(*types.Func)
	if !ok || !isFunnel(method) {
		return nil
	}
	for _, field := range fn.Type.Params.List {
		for _, name := range field.Names {
			if name.Name == keyVar {
				return info.Defs[name]
			}
		}
	}
	return nil
}

func unexplainedKeyUses(fset *token.FileSet, decl ast.Decl, info *types.Info, param types.Object, allowed map[*ast.Ident]bool) []keyCall {
	var misuses []keyCall
	ast.Inspect(decl, func(node ast.Node) bool {
		ident, ok := node.(*ast.Ident)
		if ok && ident.Name == keyVar && !allowed[ident] && info.Defs[ident] != param {
			misuses = append(misuses, keyCall{where: fset.Position(ident.Pos()), name: keyVar, misuse: true})
		}
		return true
	})
	return misuses
}

func relayKeyIndex(call *ast.CallExpr, info *types.Info) (int, bool) {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return 0, false
	}
	method, ok := info.Uses[selector.Sel].(*types.Func)
	if !ok {
		return 0, false
	}
	switch qualifiedMethod(method) {
	case gatewayPkg + ".messages.say", contractsPkg + ".LeafNode.Help", catalogPkg + ".Catalog.Has":
		return 0, true
	case gatewayPkg + ".messages.sayIn", gatewayPkg + ".messages.catalogText", gatewayPkg + ".messages.failed",
		contractsPkg + ".LeafNode.Param", contractsPkg + ".LeafNode.ValueParam", catalogPkg + ".Catalog.Message":
		return 1, true
	}
	return 0, false
}

func isFunnel(method *types.Func) bool {
	switch qualifiedMethod(method) {
	case gatewayPkg + ".messages.say", gatewayPkg + ".messages.sayIn", gatewayPkg + ".messages.catalogText":
		return true
	}
	return false
}

func qualifiedMethod(method *types.Func) string {
	sig, ok := method.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return ""
	}
	recv := sig.Recv().Type()
	if ptr, isPtr := recv.(*types.Pointer); isPtr {
		recv = ptr.Elem()
	}
	named, ok := recv.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return ""
	}
	return named.Obj().Pkg().Path() + "." + named.Obj().Name() + "." + method.Name()
}

func declaredTextFindings(fset *token.FileSet, info *types.Info, lit *ast.CompositeLit) []keyCall {
	texts := textFields(info.Types[lit].Type)
	var findings []keyCall
	for _, elt := range lit.Elts {
		field, isField := elt.(*ast.KeyValueExpr)
		if !isField || !slices.ContainsFunc(texts, func(name string) bool { return isIdentNamed(field.Key, name) }) {
			continue
		}
		key, literal := constantKey(field.Value, info)
		findings = append(findings, keyCall{where: fset.Position(field.Pos()), name: "a declared text", key: key, literal: literal})
	}
	return findings
}

func textFields(t types.Type) []string {
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != contractsPkg {
		return nil
	}
	switch named.Obj().Name() {
	case "Setting":
		return []string{"Help"}
	case "SetupDeclaration":
		return []string{"About"}
	case "SetupScreen":
		return []string{"Title", "Intro"}
	case "SetupMode", "SetupField":
		return []string{"Label", "Hint", "Action"}
	case "SetupMessage":
		return []string{"Key"}
	}
	return nil
}

func isIdentNamed(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}

func keyCallOfArg(fset *token.FileSet, call *ast.CallExpr, arg ast.Expr, info *types.Info) keyCall {
	key, literal := constantKey(arg, info)
	return keyCall{where: fset.Position(call.Pos()), name: calleeName(call), key: key, literal: literal}
}

func constantKey(expr ast.Expr, info *types.Info) (string, bool) {
	ident, isIdent := expr.(*ast.Ident)
	if !isIdent {
		return stringLiteral(expr)
	}
	c, ok := info.Uses[ident].(*types.Const)
	if !ok || c.Pkg() == nil || c.Parent() != c.Pkg().Scope() || c.Val().Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(c.Val()), true
}

func calleeName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name
	case *ast.Ident:
		return fn.Name
	}
	return ""
}

func stringLiteral(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return value, err == nil
}

func TestNoticeRendersInEachLanguage(t *testing.T) {
	msgs := testMessages()
	notice := contracts.Notice{Code: contracts.CodeSessionCreated, Args: []contracts.Arg{contracts.Text("Name", "alpha")}}
	tests := []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, "session alpha created"},
		{i18n.French, "session « alpha » créée"},
	}
	for _, tc := range tests {
		got, err := msgs.notice(tc.lang, notice)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.lang, got, tc.want)
		}
	}
}

func TestRefArgumentIsRefusedForATextParameter(t *testing.T) {
	msgs := testMessages()
	notice := contracts.Notice{Code: contracts.CodeSessionCreated, Args: []contracts.Arg{contracts.Ref("Name", "123")}}
	if got, err := msgs.notice(i18n.English, notice); !errors.Is(err, contracts.ErrNoticeArgs) {
		t.Fatalf("notice returned %q, %v, want ErrNoticeArgs: a ref is not a text", got, err)
	}
	f := &fakeClient{}
	g := NewGateway(f, testRun(), msgs, testLog())
	_, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, notice)
	if !errors.Is(err, contracts.ErrNoticeFallbackPosted) || !errors.Is(err, contracts.ErrNoticeArgs) {
		t.Fatalf("Notify returned %v, want ErrNoticeFallbackPosted wrapping ErrNoticeArgs", err)
	}
	if len(f.sent) != 1 || !strings.HasPrefix(f.sent[0].content, englishHead(headFail)+" ") {
		t.Fatalf("sent %+v, want the fallback under the failure emoji", f.sent)
	}
}

func TestRefArgumentIsNeutralisedBeforeItIsRendered(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeSessionCreated, Args: []contracts.Arg{contracts.Ref("Name", "@everyone")}}
	if got := noticeParams(i18n.English, notice)["Name"]; got != "@\u200beveryone" {
		t.Errorf("ref value %q, want the mention neutralised", got)
	}
}

func TestUnexpectedDetailIsShownInANeutralisedCodeBlock(t *testing.T) {
	msgs := testMessages()
	notice := contracts.NoticeOf(testError("boom ``` @everyone"))
	got, err := msgs.notice(i18n.French, notice)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got, "```"); n != 2 {
		t.Errorf("got %d code fences in %q, want the opening and closing pair", n, got)
	}
	if strings.Contains(got, "@everyone") {
		t.Errorf("raw mention survives in %q", got)
	}
	if !strings.Contains(got, "@\u200beveryone") {
		t.Errorf("mention not neutralised in %q", got)
	}
	if !strings.HasPrefix(got, "une erreur interne s'est produite") {
		t.Errorf("intro not translated in %q", got)
	}
}

func TestUnexpectedDetailIsNotTranslated(t *testing.T) {
	msgs := testMessages()
	notice := contracts.NoticeOf(testError("connection refused"))
	got, err := msgs.notice(i18n.French, notice)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "```\nconnection refused\n```") {
		t.Errorf("detail not shown verbatim in a code block: %q", got)
	}
}

type testError string

func (e testError) Error() string { return string(e) }

func TestMessageFallsBackToEnglishWhenLanguageLacksKey(t *testing.T) {
	catalog, err := i18n.NewCatalog(testLog(), fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"discord.progress.done","other":"done"}]`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	msgs := messages{catalog: catalog, lang: i18n.French, log: testLog()}
	if got := msgs.say("discord.progress.done", nil); got != "done" {
		t.Errorf("got %q, want the English text", got)
	}
}

func TestPluralFormFollowsCount(t *testing.T) {
	msgs := testMessages()
	tests := []struct {
		lang  i18n.Language
		count int
		want  string
	}{
		{i18n.English, 1, "1 action"},
		{i18n.English, 3, "3 actions"},
		{i18n.French, 1, "1 action"},
		{i18n.French, 3, "3 actions"},
	}
	for _, tc := range tests {
		got := msgs.sayIn(tc.lang, "discord.progress.actions", map[string]any{"Count": tc.count})
		if got != tc.want {
			t.Errorf("%s %d: got %q, want %q", tc.lang, tc.count, got, tc.want)
		}
	}
}

func TestZeroLanguageResolvesToOperatorDefault(t *testing.T) {
	msgs, err := newMessages(i18n.French, testLog())
	if err != nil {
		t.Fatal(err)
	}
	if got := msgs.resolve(0); got != i18n.French {
		t.Errorf("resolve(0) = %s, want the operator default fr", got)
	}
	if got := msgs.resolve(i18n.English); got != i18n.English {
		t.Errorf("resolve(en) = %s, want en", got)
	}
	if got := msgs.say("discord.progress.done", nil); got != "terminé" {
		t.Errorf("default rendering = %q, want the French text", got)
	}
}

func TestNotifyPostsTheNoticeInTheGivenLanguage(t *testing.T) {
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	notice := contracts.Notice{Code: contracts.CodeSessionCreated, Args: []contracts.Arg{contracts.Text("Name", "alpha")}}
	if _, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.French, notice); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 || f.sent[0].content != "✅ session « alpha » créée" {
		t.Fatalf("sent %+v, want one French notice", f.sent)
	}
}

func runText(ctx context.Context, cmd contracts.MountedLeaf, in contracts.Input) (string, error) {
	res, err := cmd.Exec(ctx, in)
	if err != nil {
		return "", err
	}
	text, ok := res.Data().(string)
	if !ok {
		return "", fmt.Errorf("result data is %T, want a string", res.Data())
	}
	return text, nil
}

func TestOperatorLanguageComesFromHerrscherLang(t *testing.T) {
	tests := []struct {
		value  string
		want   i18n.Language
		warned bool
	}{
		{"", i18n.English, false},
		{"en", i18n.English, false},
		{"fr", i18n.French, false},
		{"fr_FR.UTF-8", i18n.French, false},
		{"de", i18n.English, true},
	}
	for _, tc := range tests {
		var logs bytes.Buffer
		t.Setenv(operatorLanguageEnv, tc.value)
		msgs, err := messagesFromEnv(slog.New(slog.NewTextHandler(&logs, nil)))
		if err != nil {
			t.Fatal(err)
		}
		if msgs.lang != tc.want {
			t.Errorf("HERRSCHER_LANG=%q: lang %s, want %s", tc.value, msgs.lang, tc.want)
		}
		wantWarnings := 0
		if tc.warned {
			wantWarnings = 1
		}
		if got := strings.Count(logs.String(), operatorLanguageEnv); got != wantWarnings {
			t.Errorf("HERRSCHER_LANG=%q: %d warnings, want %d in %q", tc.value, got, wantWarnings, logs.String())
		}
	}
}

func TestNotifyPostsFallbackAndReturnsRenderError(t *testing.T) {
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	notice := contracts.Notice{Code: contracts.Code(9999)}
	_, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, notice)
	if !errors.Is(err, contracts.ErrUnknownCode) {
		t.Fatalf("Notify returned %v, want the render error", err)
	}
	if !errors.Is(err, contracts.ErrNoticeFallbackPosted) {
		t.Fatalf("Notify returned %v, want ErrNoticeFallbackPosted so the host never retries", err)
	}
	if want := g.msgs.catalogText(i18n.English, renderFailedKey); len(f.sent) != 1 || !strings.Contains(f.sent[0].content, want) {
		t.Fatalf("sent %+v, want the localized failure text %q", f.sent, want)
	}
}

func TestNotifyReturnsPostErrorWithoutFallbackSentinel(t *testing.T) {
	postErr := errors.New("discord unreachable")
	f := &fakeClient{sendErr: postErr}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	notice := contracts.Notice{Code: contracts.Code(9999)}
	_, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, notice)
	if !errors.Is(err, postErr) {
		t.Fatalf("Notify returned %v, want the Post error", err)
	}
	if errors.Is(err, contracts.ErrNoticeFallbackPosted) {
		t.Fatalf("Notify returned %v with ErrNoticeFallbackPosted, but no fallback reached the channel", err)
	}
}

func TestNewNoticeCodesRenderInFrenchAndEnglish(t *testing.T) {
	tests := []struct {
		name    string
		notice  contracts.Notice
		emoji   string
		french  string
		english string
	}{
		{
			name:    "setting invalid",
			notice:  contracts.Notice{Code: contracts.CodeSettingInvalid, Args: []contracts.Arg{contracts.Text("Setting", "mode"), contracts.Text("Value", "loud")}},
			emoji:   englishHead(headFail),
			french:  "valeur invalide loud pour le réglage mode",
			english: "invalid value loud for setting mode",
		},
		{
			name:    "setting missing",
			notice:  contracts.Notice{Code: contracts.CodeSettingMissing, Args: []contracts.Arg{contracts.Text("Settings", "token, guild")}},
			emoji:   englishHead(headFail),
			french:  "ces réglages doivent être définis : token, guild",
			english: "these settings must be set: token, guild",
		},
		{
			name:    "node merged",
			notice:  contracts.Notice{Code: contracts.CodeNodeMerged},
			emoji:   englishHead(headFail),
			french:  "ce nœud est replié dans un regroupement ; pour le détacher, restaurez-le en forçant l'opération",
			english: "this node is folded into an umbrella; restore it with force to detach it",
		},
		{
			name:    "compact unavailable",
			notice:  contracts.Notice{Code: contracts.CodeCompactUnavailable, Args: []contracts.Arg{contracts.Text("Reason", "no model")}},
			emoji:   englishHead(headFail),
			french:  "compaction du contexte indisponible : no model",
			english: "context compaction unavailable: no model",
		},
		{
			name:    "compacted",
			notice:  contracts.Notice{Code: contracts.CodeCompacted},
			emoji:   englishHead(headDone),
			french:  "contexte compacté",
			english: "context compacted",
		},
		{
			name:    "address plaintext refused",
			notice:  contracts.Notice{Code: contracts.CodeAddressPlaintextRefused, Args: []contracts.Arg{contracts.Text("Address", "10.0.0.2:4000")}},
			emoji:   englishHead(headFail),
			french:  "connexion en clair vers 10.0.0.2:4000 refusée : le TLS est requis hors boucle locale",
			english: "plaintext connection to 10.0.0.2:4000 refused: TLS is required outside loopback",
		},
		{
			name:    "discord.notice.agent.vendor_down",
			notice:  contracts.Notice{Code: contracts.CodeAgentVendorDown, Args: []contracts.Arg{contracts.Text("Vendor", "anthropic"), contracts.Text("Model", "haiku")}},
			emoji:   "🔀",
			french:  "le fournisseur anthropic est indisponible : une nouvelle session de cet agent démarre sur son modèle de secours haiku",
			english: "the provider anthropic is down: a new session of this agent starts on its fallback model haiku",
		},
		{
			name:    "discord.notice.agent.fallback_down",
			notice:  contracts.Notice{Code: contracts.CodeAgentFallbackDown, Args: []contracts.Arg{contracts.Text("Vendor", "anthropic"), contracts.Text("FallbackVendor", "openai")}},
			emoji:   "⚠️",
			french:  "les fournisseurs anthropic et openai sont indisponibles : la nouvelle session garde le modèle de son agent",
			english: "the providers anthropic and openai are down: the new session keeps the model of its agent",
		},
		{
			name:    "discord.notice.health.interface_declaration",
			notice:  contracts.Notice{Code: contracts.CodeHealthInterfaceDeclaration},
			emoji:   englishHead(headFail),
			french:  "interface de plugin écartée : sa déclaration ui.json n'est pas valide",
			english: "plugin interface left out: its ui.json is not a valid declaration",
		},
		{
			name:    "discord.notice.health.interface_icon",
			notice:  contracts.Notice{Code: contracts.CodeHealthInterfaceIcon},
			emoji:   englishHead(headFail),
			french:  "interface de plugin écartée : une de ses icônes n'est pas une icône vérifiée du plugin",
			english: "plugin interface left out: one of its icons is not a checked icon of the plugin",
		},
		{
			name:    "discord.notice.health.interface_text",
			notice:  contracts.Notice{Code: contracts.CodeHealthInterfaceText},
			emoji:   englishHead(headFail),
			french:  "interface de plugin écartée : un de ses textes n'est pas une clé du catalogue du plugin",
			english: "plugin interface left out: one of its texts is not a key of the plugin catalog",
		},
		{
			name:    "discord.notice.health.interface_catalog",
			notice:  contracts.Notice{Code: contracts.CodeHealthInterfaceCatalog},
			emoji:   englishHead(headFail),
			french:  "interface de plugin écartée : le catalogue du plugin est illisible ou trop volumineux",
			english: "plugin interface left out: the plugin catalog is unreadable or too large",
		},
		{
			name:    "discord.notice.health.interface_verb",
			notice:  contracts.Notice{Code: contracts.CodeHealthInterfaceVerb},
			emoji:   englishHead(headFail),
			french:  "interface de plugin écartée : elle lance ou lit un verbe non déclaré, ou que son plugin n'a pas le droit d'utiliser",
			english: "plugin interface left out: it runs or reads a verb that is not declared or that its plugin may not use",
		},
	}
	for _, tc := range tests {
		for _, lang := range []struct {
			name string
			id   i18n.Language
			want string
		}{
			{"fr", i18n.French, tc.french},
			{"en", i18n.English, tc.english},
		} {
			t.Run(tc.name+"/"+lang.name, func(t *testing.T) {
				f := &fakeClient{}
				g := NewGateway(f, testRun(), testMessages(), testLog())
				if _, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, lang.id, tc.notice); err != nil {
					t.Fatal(err)
				}
				want := tc.emoji + " " + lang.want
				if len(f.sent) != 1 || f.sent[0].content != want {
					t.Fatalf("sent %+v, want %q", f.sent, want)
				}
			})
		}
	}
}

func TestNewNoticeTextArgumentIsNeutralised(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeAddressPlaintextRefused, Args: []contracts.Arg{contracts.Text("Address", "@everyone*x")}}
	got, err := testMessages().notice(i18n.English, notice)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "@everyone") || !strings.Contains(got, `\*x`) {
		t.Errorf("text argument not neutralised in %q", got)
	}
}

func TestUndeclaredKeyIsNeverRenderedRaw(t *testing.T) {
	msgs := testMessages()
	got := msgs.say("no.such.key", nil)
	if want := msgs.catalogText(i18n.English, failedKey); got != want {
		t.Errorf("got %q, want the generic line %q", got, want)
	}
	if strings.Contains(got, "no.such.key") {
		t.Errorf("the undeclared key leaks into %q", got)
	}
}

func TestTextArgumentCannotPingLinkOrFormat(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeSessionCreated, Args: []contracts.Arg{contracts.Text("Name", "@everyone `x` [a](https://evil.example) **b**")}}
	got, err := testMessages().notice(i18n.English, notice)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"@everyone", "`x`", "[a](", "**b**"} {
		if strings.Contains(got, raw) {
			t.Errorf("raw %q survives in %q", raw, got)
		}
	}
}

func TestNeutraliseDefusesMentionsAndMarkdown(t *testing.T) {
	tests := map[string]string{
		"@everyone":           "@\u200beveryone",
		"`code`":              "`\u200bcode`\u200b",
		"[masked](https://e)": "\\[masked\\]\\(https://e\\)",
		"**bold** ~~x~~ _y_":  "\\*\\*bold\\*\\* \\~\\~x\\~\\~ \\_y\\_",
		"# heading | spoiler": "\\# heading \\| spoiler",
	}
	for in, want := range tests {
		if got := neutralise(in); got != want {
			t.Errorf("neutralise(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBindFailureIsShownAsNeutralisedBlock(t *testing.T) {
	err := contracts.NoticeOf(testError("boom ``` @everyone [a](https://e.example)"))
	got := testMessages().noticeText(i18n.English, err)
	if n := strings.Count(got, "```"); n != 2 {
		t.Errorf("got %d code fences in %q, want one block", n, got)
	}
	if strings.Contains(got, "@everyone") {
		t.Errorf("raw mention survives in %q", got)
	}
}

func TestUnexpectedWithoutDetailHasExplicitFallback(t *testing.T) {
	got, err := testMessages().notice(i18n.English, contracts.Notice{Code: contracts.CodeUnexpected})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "```") || !strings.Contains(got, "the error carries no detail") {
		t.Errorf("got %q, want the explicit no-detail fallback", got)
	}
}

func TestEmptyChannelRefRendersAsUnknownChannel(t *testing.T) {
	if got := testMessages().channelRef(i18n.English, ""); got != "an unknown channel" {
		t.Errorf("got %q", got)
	}
}

func TestCapLimitUsesTheCeilingGiven(t *testing.T) {
	if got := capLimit("500", readCap); got != readCap {
		t.Errorf("above the cap: got %d, want %d", got, readCap)
	}
	if got := capLimit("7", readCap); got != 7 {
		t.Errorf("within the cap: got %d, want 7", got)
	}
	if got := capLimit("7", 5); got != 5 {
		t.Errorf("ceiling 5: got %d, want 5", got)
	}
}

func TestNoticeHeadPerCode(t *testing.T) {
	tests := []struct {
		code  contracts.Code
		class headKey
	}{
		{contracts.CodeSessionNotFound, headFail},
		{contracts.CodeSessionExists, headFail},
		{contracts.CodeUnknownAgent, headFail},
		{contracts.CodeSessionCreated, headDone},
		{contracts.CodeSessionClosed, headStop},
		{contracts.CodeUnexpected, headFail},
		{contracts.CodeSettingInvalid, headFail},
		{contracts.CodeSettingMissing, headFail},
		{contracts.CodeNodeMerged, headFail},
		{contracts.CodeCompactUnavailable, headFail},
		{contracts.CodeCompacted, headDone},
		{contracts.CodeAddressPlaintextRefused, headFail},
	}
	msgs := testMessages()
	for _, tc := range tests {
		t.Run(tc.code.Key(), func(t *testing.T) {
			got := msgs.headIn(i18n.English, noticeHead(tc.code))
			if want := msgs.headIn(i18n.English, tc.class); got != want {
				t.Errorf("head of %s = %q, want the %s head %q", tc.code.Key(), got, tc.class, want)
			}
		})
	}
}

func TestCompactedNoticeIsPostedAsASuccess(t *testing.T) {
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	if _, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, contracts.Notice{Code: contracts.CodeCompacted}); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 || f.sent[0].content != "✅ context compacted" {
		t.Fatalf("sent %+v, want the compaction as a success", f.sent)
	}
}

func TestWithEmojiLeavesTextAloneWithoutEmoji(t *testing.T) {
	if got := withEmoji("", "x"); got != "x" {
		t.Errorf("withEmoji without emoji = %q, want the text alone", got)
	}
	if got := withEmoji(englishHead(headDone), "x"); got != "✅ x" {
		t.Errorf("withEmoji with emoji = %q, want the emoji then the text", got)
	}
}

func TestUnknownCodeNoticeIsPostedAsAFailure(t *testing.T) {
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	_, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, contracts.Notice{Code: contracts.Code(9999)})
	if !errors.Is(err, contracts.ErrNoticeFallbackPosted) {
		t.Fatalf("Notify returned %v, want ErrNoticeFallbackPosted", err)
	}
	if len(f.sent) != 1 || !strings.HasPrefix(f.sent[0].content, englishHead(headFail)+" ") {
		t.Fatalf("sent %+v, want the fallback under %s", f.sent, englishHead(headFail))
	}
}

func TestLocaleRootIsAFileSystem(t *testing.T) {
	if err := fstest.TestFS(localeRoot{}, "en.json", "fr.json"); err != nil {
		t.Fatal(err)
	}
}

func TestLocaleRootRejectsPathsOutsideTheLocales(t *testing.T) {
	for _, name := range []string{"../text.go", "/en.json", "locales/../../text.go"} {
		_, err := localeRoot{}.Open(name)
		if !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("Open(%q) error = %v, want fs.ErrInvalid", name, err)
		}
	}
}

func TestRenderFailureShowsLocalizedTextAndJournalsTheError(t *testing.T) {
	var logged bytes.Buffer
	msgs := testMessages()
	msgs.log = bufferLog(&logged)
	const goError = "template: notice:1:2: executing \"notice\" at <.Missing>: can't evaluate field Missing"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		got := msgs.renderFailed(lang, contracts.Notice{Code: contracts.CodeSessionBannerShared}, errors.New(goError))
		if strings.Contains(got, goError) || strings.Contains(got, "template:") {
			t.Errorf("%v: the Go error must not reach the channel, got %q", lang, got)
		}
		if want := msgs.catalogText(lang, renderFailedKey); got != want {
			t.Errorf("%v: got %q, want the localized failure text %q", lang, got, want)
		}
	}
	journal := logged.String()
	if !strings.Contains(journal, "err.types=") {
		t.Errorf("the render error type must be journaled, got %q", journal)
	}
	if strings.Contains(journal, "Missing") || strings.Contains(journal, "template:") {
		t.Errorf("the render error text must not be journaled, got %q", journal)
	}
}

func TestARenderFailureOnTheNoticePathJournalsItsTypeNotItsText(t *testing.T) {
	var logs bytes.Buffer
	msgs := testMessages()
	msgs.log = bufferLog(&logs)
	msgs.noticeText(i18n.English, contracts.Notice{Code: contracts.CodeSessionNotFound})
	journal := logs.String()
	for _, want := range []string{"code=session.not_found", "err.types="} {
		if !strings.Contains(journal, want) {
			t.Fatalf("journal = %q, want %q", journal, want)
		}
	}
	if strings.Contains(journal, "notice arguments do not match the code") {
		t.Fatalf("journal = %q, want no renderer error text", journal)
	}
}

func TestAMessageThatCannotRenderShowsTheGenericLineNotItsKey(t *testing.T) {
	const key = "discord.does.not.exist"
	msgs := testMessages()
	got := msgs.sayIn(i18n.French, key, nil)
	if want := msgs.catalogText(i18n.French, failedKey); got != want {
		t.Fatalf("sayIn = %q, want the generic line %q", got, want)
	}
	if strings.Contains(got, key) {
		t.Fatalf("sayIn = %q, want no key or error text", got)
	}
}
