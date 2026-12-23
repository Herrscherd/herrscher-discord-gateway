package discord

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func (m messages) noticeIn(lang i18n.Language, notice contracts.Notice) (string, bool) {
	params := noticeParams(lang, notice)
	switch notice.Code {
	case contracts.CodeSessionNotFound:
		return m.sayIn(lang, "discord.notice.session.not_found", params), true
	case contracts.CodeSessionExists:
		return m.sayIn(lang, "discord.notice.session.exists", params), true
	case contracts.CodeUnknownAgent:
		return m.sayIn(lang, "discord.notice.agent.unknown", params), true
	case contracts.CodeSessionCreated:
		return m.sayIn(lang, "discord.notice.session.created", params), true
	case contracts.CodeSessionClosed:
		return m.sayIn(lang, "discord.notice.session.closed", params), true
	case contracts.CodeSettingInvalid:
		return m.sayIn(lang, "discord.notice.setting.invalid", params), true
	case contracts.CodeSettingMissing:
		return m.sayIn(lang, "discord.notice.setting.missing", params), true
	case contracts.CodeNodeMerged:
		return m.sayIn(lang, "discord.notice.node.merged", params), true
	case contracts.CodeCompactUnavailable:
		return m.sayIn(lang, "discord.notice.compact.unavailable", params), true
	case contracts.CodeCompacted:
		return m.sayIn(lang, "discord.notice.compaction.done", params), true
	case contracts.CodeAddressPlaintextRefused:
		return m.sayIn(lang, "discord.notice.address.plaintext_refused", params), true
	case contracts.CodeCompactTimeoutInvalid:
		return m.sayIn(lang, "discord.notice.compact.timeout_invalid", params), true
	case contracts.CodeCompactInstructionRefused:
		return m.sayIn(lang, "discord.notice.compact.instruction_refused", params), true
	case contracts.CodeCompactNoThread:
		return m.sayIn(lang, "discord.notice.compact.no_thread", params), true
	case contracts.CodeSessionLimit:
		return m.sayIn(lang, "discord.notice.session.limit", params), true
	case contracts.CodeNoHome:
		return m.sayIn(lang, "discord.notice.home.missing", params), true
	case contracts.CodeNoHostRegistered:
		return m.sayIn(lang, "discord.notice.host.none_registered", params), true
	case contracts.CodeServiceControlUnavailable:
		return m.sayIn(lang, "discord.notice.service.control_unavailable", params), true
	case contracts.CodeModelRequired:
		return m.sayIn(lang, "discord.notice.model.required", params), true
	case contracts.CodeExplicitCmdRefused:
		return m.sayIn(lang, "discord.notice.cmd.explicit_refused", params), true
	case contracts.CodeInvalidValue:
		return m.sayIn(lang, "discord.notice.value.invalid", params), true
	case contracts.CodeSharedAgent:
		return m.sayIn(lang, "discord.notice.agent.shared_refused", params), true
	case contracts.CodeUnknownApprovalMode:
		return m.sayIn(lang, "discord.notice.approval.mode_unknown", params), true
	case contracts.CodeAgentExists:
		return m.sayIn(lang, "discord.notice.agent.exists", params), true
	case contracts.CodeAgentInvalidName:
		return m.sayIn(lang, "discord.notice.agent.invalid_name", params), true
	case contracts.CodeAgentNotFound:
		return m.sayIn(lang, "discord.notice.agent.not_found", params), true
	case contracts.CodeUnsupportedHomeType:
		return m.sayIn(lang, "discord.notice.home.type_unsupported", params), true
	case contracts.CodeEntityNotFound:
		return m.sayIn(lang, "discord.notice.entity.not_found", params), true
	case contracts.CodeEntityUnknown:
		return m.sayIn(lang, "discord.notice.entity.unknown", params), true
	case contracts.CodeScheduleNotFound:
		return m.sayIn(lang, "discord.notice.schedule.not_found", params), true
	case contracts.CodeChannelKindUnder:
		return m.sayIn(lang, "discord.notice.channel.kind_under", params), true
	case contracts.CodeChannelKindHome:
		return m.sayIn(lang, "discord.notice.channel.kind_home", params), true
	case contracts.CodeInvalidValueHint:
		return m.sayIn(lang, "discord.notice.value.invalid_hint", params), true
	case contracts.CodeSessionCloseDirty:
		return m.sayIn(lang, "discord.notice.session.close_dirty", params), true
	case contracts.CodeHealthConnected:
		return m.sayIn(lang, "discord.notice.health.connected", params), true
	case contracts.CodeHealthSignedInAs:
		return m.sayIn(lang, "discord.notice.health.signed_in_as", params), true
	case contracts.CodeHealthNotLoggedIn:
		return m.sayIn(lang, "discord.notice.health.not_logged_in", params), true
	case contracts.CodeHealthRateLimited:
		return m.sayIn(lang, "discord.notice.health.rate_limited", params), true
	case contracts.CodeHealthCredentialsRefused:
		return m.sayIn(lang, "discord.notice.health.credentials_refused", params), true
	case contracts.CodeHealthUnreachable:
		return m.sayIn(lang, "discord.notice.health.unreachable", params), true
	case contracts.CodeHealthEnvMissing:
		return m.sayIn(lang, "discord.notice.health.env_missing", params), true
	case contracts.CodeHealthRemedyRun:
		return m.sayIn(lang, "discord.notice.health.remedy_run", params), true
	case contracts.CodeHealthRemedyEnvRestart:
		return m.sayIn(lang, "discord.notice.health.remedy_env_restart", params), true
	case contracts.CodeAccountFallback:
		return m.sayIn(lang, "discord.notice.account.fallback", params), true
	case contracts.CodeAccountNoQuota:
		return m.sayIn(lang, "discord.notice.account.no_quota", params), true
	case contracts.CodeTurnInterrupted:
		return m.sayIn(lang, "discord.notice.turn.interrupted", params), true
	case contracts.CodeResumeLost:
		return m.sayIn(lang, "discord.notice.session.resume_lost", params), true
	case contracts.CodeHealthRepoAccessUnreadable:
		return m.sayIn(lang, "discord.notice.health.repo_access_unreadable", params), true
	case contracts.CodeProjectNotFound:
		return m.sayIn(lang, "discord.notice.project.not_found", params), true
	case contracts.CodeProjectExists:
		return m.sayIn(lang, "discord.notice.project.exists", params), true
	case contracts.CodeRepoNotInProject:
		return m.sayIn(lang, "discord.notice.repo.not_in_project", params), true
	case contracts.CodeRepoAmbiguous:
		return m.sayIn(lang, "discord.notice.repo.ambiguous", params), true
	case contracts.CodeRepoNotFound:
		return m.sayIn(lang, "discord.notice.repo.not_found", params), true
	case contracts.CodeMCPSignInRequired:
		return m.sayIn(lang, "discord.notice.turn.mcp_signin_required", params), true
	case contracts.CodeMCPSignInExpired:
		return m.sayIn(lang, "discord.notice.turn.mcp_signin_expired", params), true
	case contracts.CodeTurnTokenCeiling:
		return m.sayIn(lang, "discord.notice.turn.token_ceiling", params), true
	case contracts.CodeConnectorSignIn:
		return m.sayIn(lang, "discord.notice.connector.sign_in", params), true
	case contracts.CodeConnectorSignInOAuth:
		return m.sayIn(lang, "discord.notice.connector.sign_in_oauth", params), true
	case contracts.CodeConnectorSignInLinkStays:
		return m.sayIn(lang, "discord.notice.connector.sign_in_link_stays", params), true
	case contracts.CodeConnectorReconnect:
		return m.sayIn(lang, "discord.notice.connector.reconnect", params), true
	case contracts.CodeConnectorAddRequested:
		return m.sayIn(lang, "discord.notice.connector.add_requested", params), true
	case contracts.CodeDaemonEnvRequested:
		return m.sayIn(lang, "discord.notice.daemon.env_requested", params), true
	case contracts.CodeSelfToolsFailedAsked:
		return m.sayIn(lang, "discord.notice.selftools.failed_asked", params), true
	case contracts.CodeSelfToolsFailedDirect:
		return m.sayIn(lang, "discord.notice.selftools.failed_direct", params), true
	case contracts.CodeSelfToolsFailedSteward:
		return m.sayIn(lang, "discord.notice.selftools.failed_steward", params), true
	case contracts.CodeOperatorLedgerUnreadable:
		return m.sayIn(lang, "discord.notice.operator.ledger_unreadable", params), true
	case contracts.CodeConnectorNotice:
		return m.sayIn(lang, "discord.notice.connector.notice", params), true
	case contracts.CodeConnectorWithdrawStuck:
		return m.sayIn(lang, "discord.notice.connector.withdraw_stuck", params), true
	case contracts.CodeOperatorPostUndrawn:
		return m.sayIn(lang, "discord.notice.operator.post_undrawn", params), true
	case contracts.CodeConnectorLinkUnrecorded:
		return m.sayIn(lang, "discord.notice.connector.link_unrecorded", params), true
	case contracts.CodeSelfToolsRanAsked:
		return m.sayIn(lang, "discord.notice.selftools.ran_asked", params), true
	case contracts.CodeSelfToolsRanDirect:
		return m.sayIn(lang, "discord.notice.selftools.ran_direct", params), true
	case contracts.CodeSelfToolsRanSteward:
		return m.sayIn(lang, "discord.notice.selftools.ran_steward", params), true
	case contracts.CodeSelfToolsRefused:
		return m.sayIn(lang, "discord.notice.selftools.refused", params), true
	case contracts.CodeDaemonRestartResumed:
		return m.sayIn(lang, "discord.notice.daemon.restart_resumed", params), true
	case contracts.CodeSessionBannerNotGit:
		return m.sayIn(lang, "discord.notice.session.banner.not_git", params), true
	case contracts.CodeSessionBannerNotGitModel:
		return m.sayIn(lang, "discord.notice.session.banner.not_git_model", params), true
	case contracts.CodeSessionBannerShared:
		return m.sayIn(lang, "discord.notice.session.banner.shared", params), true
	case contracts.CodeSessionBannerSharedModel:
		return m.sayIn(lang, "discord.notice.session.banner.shared_model", params), true
	case contracts.CodeSessionBannerWorktree:
		return m.sayIn(lang, "discord.notice.session.banner.worktree", params), true
	case contracts.CodeSessionBannerWorktreeModel:
		return m.sayIn(lang, "discord.notice.session.banner.worktree_model", params), true
	case contracts.CodeSessionBannerNoRepoWorktree:
		return m.sayIn(lang, "discord.notice.session.banner.no_repo_worktree", params), true
	case contracts.CodeSessionBannerNoRepoWorktreeModel:
		return m.sayIn(lang, "discord.notice.session.banner.no_repo_worktree_model", params), true
	case contracts.CodeSessionBannerNoRepoShared:
		return m.sayIn(lang, "discord.notice.session.banner.no_repo_shared", params), true
	case contracts.CodeSessionBannerNoRepoSharedModel:
		return m.sayIn(lang, "discord.notice.session.banner.no_repo_shared_model", params), true
	case contracts.CodeSessionBannerNoRepoNotGit:
		return m.sayIn(lang, "discord.notice.session.banner.no_repo_not_git", params), true
	case contracts.CodeSessionBannerNoRepoNotGitModel:
		return m.sayIn(lang, "discord.notice.session.banner.no_repo_not_git_model", params), true
	case contracts.CodeSessionBaseIgnored:
		return m.sayIn(lang, "discord.notice.session.base_ignored", params), true
	case contracts.CodeSessionBaseIgnoredShared:
		return m.sayIn(lang, "discord.notice.session.base_ignored_shared", params), true
	case contracts.CodeSessionLaunchFailed:
		return m.sayIn(lang, "discord.notice.session.launch_failed", params), true
	case contracts.CodeSessionMCPProfile:
		return m.sayIn(lang, "discord.notice.session.mcp_profile", params), true
	case contracts.CodeSessionMCPProfileDroppedNone:
		return m.sayIn(lang, "discord.notice.session.mcp_profile.dropped_none", params), true
	case contracts.CodeSessionMCPProfileKeptNone:
		return m.sayIn(lang, "discord.notice.session.mcp_profile.kept_none", params), true
	case contracts.CodeSessionMCPProfileNone:
		return m.sayIn(lang, "discord.notice.session.mcp_profile.none", params), true
	case contracts.CodeSessionPRClosed:
		return m.sayIn(lang, "discord.notice.session.pr_closed", params), true
	case contracts.CodeSessionPrepareFailed:
		return m.sayIn(lang, "discord.notice.session.prepare_failed", params), true
	case contracts.CodeSessionPRMerged:
		return m.sayIn(lang, "discord.notice.session.pr_merged", params), true
	case contracts.CodeSessionWorkdirGone:
		return m.sayIn(lang, "discord.notice.session.workdir_gone", params), true
	case contracts.CodeMemoryRestored:
		return m.sayIn(lang, "discord.notice.memory.restored", params), true
	case contracts.CodeSkillApproved:
		return m.sayIn(lang, "discord.notice.skill.approved", params), true
	case contracts.CodeSkillRevoked:
		return m.sayIn(lang, "discord.notice.skill.revoked", params), true
	case contracts.CodeProjectNoRepo:
		return m.sayIn(lang, "discord.notice.project.no_repo", params), true
	case contracts.CodeSessionProjectSet:
		return m.sayIn(lang, "discord.notice.session.project_set", params), true
	case contracts.CodeAccessRefused:
		return m.sayIn(lang, "discord.notice.session.access_refused", params), true
	case contracts.CodeAgentVendorDown:
		return m.sayIn(lang, "discord.notice.agent.vendor_down", params), true
	case contracts.CodeAgentFallbackDown:
		return m.sayIn(lang, "discord.notice.agent.fallback_down", params), true
	case contracts.CodeHealthInterfaceDeclaration:
		return m.sayIn(lang, "discord.notice.health.interface_declaration", params), true
	case contracts.CodeHealthInterfaceIcon:
		return m.sayIn(lang, "discord.notice.health.interface_icon", params), true
	case contracts.CodeHealthInterfaceText:
		return m.sayIn(lang, "discord.notice.health.interface_text", params), true
	case contracts.CodeHealthInterfaceCatalog:
		return m.sayIn(lang, "discord.notice.health.interface_catalog", params), true
	case contracts.CodeHealthInterfaceVerb:
		return m.sayIn(lang, "discord.notice.health.interface_verb", params), true
	case contracts.CodeRequestNotWaiting:
		return m.sayIn(lang, "discord.notice.approval.request_not_waiting", params), true
	case contracts.CodeChoiceRefused:
		return m.sayIn(lang, "discord.notice.session.choice_refused", params), true
	case contracts.CodeApprovalPickMalformed:
		return m.sayIn(lang, "discord.notice.approval.pick_malformed", params), true
	case contracts.CodeApprovalPickNotOwned:
		return m.sayIn(lang, "discord.notice.approval.pick_not_owned", params), true
	case contracts.CodeApproveAskUnauthenticated:
		return m.sayIn(lang, "discord.notice.approve.ask_unauthenticated", params), true
	case contracts.CodeMCPHeaderUnauthenticated:
		return m.sayIn(lang, "discord.notice.mcp.header_unauthenticated", params), true
	case contracts.CodeMCPHeaderNotYours:
		return m.sayIn(lang, "discord.notice.mcp.header_not_yours", params), true
	case contracts.CodeMCPHeaderUnavailable:
		return m.sayIn(lang, "discord.notice.mcp.header_unavailable", params), true
	case contracts.CodeMCPHeaderInsecure:
		return m.sayIn(lang, "discord.notice.mcp.header_insecure", params), true
	case contracts.CodeAccountTokenRefused:
		return m.sayIn(lang, "discord.notice.account.token_refused", params), true
	case contracts.CodeAccountTokenExhausted:
		return m.sayIn(lang, "discord.notice.account.token_exhausted", params), true
	case contracts.CodeSessionNotCheckpointable:
		return m.sayIn(lang, "discord.notice.session.not_checkpointable", params), true
	case contracts.CodeHostOffline:
		return m.sayIn(lang, "discord.notice.host.offline", params), true
	case contracts.CodeHostExists:
		return m.sayIn(lang, "discord.notice.host.exists", params), true
	case contracts.CodeHostKeyMismatch:
		return m.sayIn(lang, "discord.notice.host.key_mismatch", params), true
	case contracts.CodeHostKeyWeak:
		return m.sayIn(lang, "discord.notice.host.key_weak", params), true
	case contracts.CodeHostProvisionFailed:
		return m.sayIn(lang, "discord.notice.host.provision_failed", params), true
	case contracts.CodeHostKeyStoreFailed:
		return m.sayIn(lang, "discord.notice.host.key_store_failed", params), true
	case contracts.CodeHostRegisterFailed:
		return m.sayIn(lang, "discord.notice.host.register_failed", params), true
	case contracts.CodeQuotaLow:
		return m.sayIn(lang, "discord.notice.quota.low", params), true
	case contracts.CodeSkillPending:
		return m.sayIn(lang, "discord.notice.skill.pending", params), true
	case contracts.CodeSessionChecksRed:
		return m.sayIn(lang, "discord.notice.session.checks_red", params), true
	case contracts.CodeMCPImportTracked:
		return m.sayIn(lang, "discord.notice.mcp.import_tracked", params), true
	case contracts.CodeApprovalReminder:
		return m.sayIn(lang, "discord.notice.approval.reminder", params), true
	case contracts.CodeMemoryCeiling:
		return m.sayIn(lang, "discord.notice.memory.ceiling", params), true
	case contracts.CodeMemoryCeilingLimit:
		return m.sayIn(lang, "discord.notice.memory.ceiling_limit", params), true
	case contracts.CodeHeldNoticesLost:
		return m.sayIn(lang, "discord.notice.notices.held_lost", params), true
	case contracts.CodeIssueTaskUndelivered:
		return m.sayIn(lang, "discord.notice.issue.task_undelivered", params), true
	case contracts.CodeNoticesUndelivered:
		return m.sayIn(lang, "discord.notice.notices.undelivered", params), true
	case contracts.CodeUnexpected:
		return "", false
	}
	return "", false
}
