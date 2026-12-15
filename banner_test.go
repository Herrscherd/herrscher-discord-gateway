package discord

import (
	"bytes"
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	bannerRepoPath    = "/srv/work/herrscher"
	bannerWorktree    = "/srv/work/herrscher/.wt/alpha"
	bannerBranch      = "herrscher/alpha"
	bannerCommand     = "claude --resume-secret"
	bannerModel       = "claude-opus-5-5"
	bannerSessionName = "alpha"
	bannerProject     = "herrscher"
)

func bannerSecrets() []string {
	return []string{bannerRepoPath, bannerWorktree, bannerBranch, "--resume-secret", bannerModel}
}

func worktreeBanner() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSessionBannerWorktreeModel, Args: []contracts.Arg{
		contracts.Text("Name", bannerSessionName),
		contracts.Text("Project", bannerProject),
		contracts.Text("Repo", " ("+bannerRepoPath+")"),
		contracts.Text("Path", bannerWorktree),
		contracts.Text("Branch", bannerBranch),
		contracts.Text("Command", bannerCommand),
		contracts.Text("Model", bannerModel),
	}}
}

func noRepoWorktreeBanner() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSessionBannerNoRepoWorktreeModel, Args: []contracts.Arg{
		contracts.Text("Name", bannerSessionName),
		contracts.Text("Path", bannerWorktree),
		contracts.Text("Branch", bannerBranch),
		contracts.Text("Command", bannerCommand),
		contracts.Text("Model", bannerModel),
	}}
}

func postBanner(t *testing.T, g *Gateway, notice contracts.Notice) string {
	t.Helper()
	f, ok := g.c.(*fakeClient)
	if !ok {
		t.Fatal("gateway client is not a fakeClient")
	}
	if _, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, notice); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sent %d messages, want 1", len(f.sent))
	}
	return f.sent[0].content
}

func TestShortBannerShowsOnlyTheNameAndTheProject(t *testing.T) {
	g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
	content := postBanner(t, g, worktreeBanner())
	for _, want := range []string{bannerSessionName, bannerProject} {
		if !strings.Contains(content, want) {
			t.Errorf("short banner %q lacks %q", content, want)
		}
	}
	for _, secret := range bannerSecrets() {
		if strings.Contains(content, secret) {
			t.Errorf("short banner %q leaks %q", content, secret)
		}
	}
}

func TestShortBannerWithoutProjectShowsOnlyTheName(t *testing.T) {
	g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
	content := postBanner(t, g, noRepoWorktreeBanner())
	if !strings.Contains(content, bannerSessionName) {
		t.Errorf("short banner %q lacks the session name", content)
	}
	for _, secret := range bannerSecrets() {
		if strings.Contains(content, secret) {
			t.Errorf("short banner %q leaks %q", content, secret)
		}
	}
}

func TestFullBannerKeepsEveryDetail(t *testing.T) {
	g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
	g.banner = bannerFull
	content := postBanner(t, g, worktreeBanner())
	for _, want := range append([]string{bannerSessionName, bannerProject}, bannerSecrets()...) {
		if !strings.Contains(content, want) {
			t.Errorf("full banner %q lacks %q", content, want)
		}
	}
}

func TestOffPublishesNoSessionBanner(t *testing.T) {
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	g.banner = bannerOff
	for _, notice := range []contracts.Notice{worktreeBanner(), noRepoWorktreeBanner()} {
		if _, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, notice); err != nil {
			t.Fatalf("Notify %s: %v", notice.Code.Key(), err)
		}
	}
	if len(f.sent) != 0 {
		t.Fatalf("off posted %d messages for session banners, want none", len(f.sent))
	}
	if _, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, contracts.Notice{Code: contracts.CodeCompacted}); err != nil {
		t.Fatalf("Notify compacted: %v", err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("off posted %d messages for a non-banner notice, want 1", len(f.sent))
	}
}

func TestBannerSettingReadsTheThreeStyles(t *testing.T) {
	tests := []struct {
		raw     string
		want    bannerStyle
		warning bool
	}{
		{"", bannerShort, false},
		{"short", bannerShort, false},
		{"full", bannerFull, false},
		{" Full ", bannerFull, false},
		{"off", bannerOff, false},
		{"verbose", bannerShort, true},
	}
	for _, tc := range tests {
		var logs bytes.Buffer
		if got := bannerSetting(tc.raw, bufferLog(&logs)); got != tc.want {
			t.Errorf("bannerSetting(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if warned := strings.Contains(logs.String(), bannerSettingEnv); warned != tc.warning {
			t.Errorf("bannerSetting(%q) warned %t, want %t: %q", tc.raw, warned, tc.warning, logs.String())
		}
	}
}

func baseIgnoredNotices() []contracts.Notice {
	return []contracts.Notice{
		{Code: contracts.CodeSessionBaseIgnored, Args: []contracts.Arg{contracts.Text("Ref", bannerBranch)}},
		{Code: contracts.CodeSessionBaseIgnoredShared, Args: []contracts.Arg{contracts.Text("Ref", bannerBranch)}},
	}
}

func TestShortBannerKeepsTheIgnoredBaseOutOfTheChannel(t *testing.T) {
	for _, notice := range baseIgnoredNotices() {
		g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
		content := postBanner(t, g, notice)
		if strings.Contains(content, bannerBranch) {
			t.Errorf("%s under short posted %q, which names the requested base", notice.Code.Key(), content)
		}
	}
}

func TestOffPublishesNoIgnoredBaseNotice(t *testing.T) {
	f := &fakeClient{}
	g := NewGateway(f, testRun(), testMessages(), testLog())
	g.banner = bannerOff
	for _, notice := range baseIgnoredNotices() {
		if _, err := g.Notify(context.Background(), contracts.Conversation{Gateway: gatewayKind, ID: "c1"}, i18n.English, notice); err != nil {
			t.Fatalf("Notify %s: %v", notice.Code.Key(), err)
		}
	}
	if len(f.sent) != 0 {
		t.Fatalf("off posted %d ignored base notices, want none", len(f.sent))
	}
}

func TestFullBannerNamesTheIgnoredBase(t *testing.T) {
	g := NewGateway(&fakeClient{}, testRun(), testMessages(), testLog())
	g.banner = bannerFull
	if content := postBanner(t, g, baseIgnoredNotices()[0]); !strings.Contains(content, bannerBranch) {
		t.Errorf("full posted %q, want the requested base named", content)
	}
}

func TestFullBannerShowsNoDetailOfAnUnexpectedNotice(t *testing.T) {
	const detail = "core-socket-42 refused"
	msgs := testMessages()
	notice := contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", detail)}}
	got, err := bannerFull.render(msgs, i18n.French, notice)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(got, detail) {
		t.Fatalf("full banner = %q, want no host detail", got)
	}
	if want := msgs.catalogText(i18n.French, failedKey); !strings.Contains(got, want) {
		t.Fatalf("full banner = %q, want the localized generic line %q", got, want)
	}
}
