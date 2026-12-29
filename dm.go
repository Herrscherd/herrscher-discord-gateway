package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
)

const (
	dmChannelsPath    = "/users/@me/channels"
	sessionPrincipal  = "session:"
	operatorPrincipal = "local"
	dmResponseMaxLen  = 64 << 10
	dmRequestTimeout  = 15 * time.Second
	dmMaxRetryAfter   = 5 * time.Second
	dmRetryCeiling    = 3600.0
	dmRetryUnknown    = time.Duration(math.MaxInt64)
	dmTurnLimit       = 3
)

var (
	errDMOpen           = errors.New("discord open dm")
	errDMClosed         = errors.New("discord open dm: the user accepts no direct messages from the bot")
	errDMRateLimited    = errors.New("discord open dm: rate limited")
	errDMNoChannel      = errors.New("discord open dm: the channel has no id")
	errDMNoOpener       = errors.New("discord user dm: no direct message opener is wired")
	errDMNoUser         = errors.New("discord user dm: no user id was given")
	errQuietUnwired     = errors.New("discord turn quiet: no sink is wired")
	errDMCapUnwired     = errors.New("discord user dm: no turn book is wired")
	errDMRecipientLimit = errors.New("discord user dm: the recipient already got a direct message this turn")
	errDMTurnLimit      = errors.New("discord user dm: the turn reached its direct message limit")
)

type dmOpener interface {
	OpenDM(ctx context.Context, userID string) (string, error)
}

type dmRateLimitError struct {
	retryAfter time.Duration
}

func (e dmRateLimitError) Error() string { return errDMRateLimited.Error() }

func (e dmRateLimitError) Unwrap() error { return errDMRateLimited }

type dmChannels struct {
	token   string
	baseURL string
	client  *http.Client

	mu    sync.Mutex
	cache map[string]string
}

func newDMChannels(token, baseURL string, client *http.Client) *dmChannels {
	return &dmChannels{token: token, baseURL: baseURL, client: client, cache: make(map[string]string)}
}

func (d *dmChannels) OpenDM(ctx context.Context, userID string) (string, error) {
	d.mu.Lock()
	cached := d.cache[userID]
	d.mu.Unlock()
	if cached != "" {
		return cached, nil
	}
	channelID, err := d.open(ctx, userID)
	if err != nil {
		return "", err
	}
	d.mu.Lock()
	d.cache[userID] = channelID
	d.mu.Unlock()
	return channelID, nil
}

func (d *dmChannels) open(ctx context.Context, userID string) (string, error) {
	channelID, err := d.openOnce(ctx, userID)
	limit, limited := errors.AsType[dmRateLimitError](err)
	if !limited || limit.retryAfter > dmMaxRetryAfter {
		return channelID, err
	}
	if waitErr := sleepContext(ctx, limit.retryAfter); waitErr != nil {
		return "", fmt.Errorf("discord open dm: %w", waitErr)
	}
	return d.openOnce(ctx, userID)
}

func (d *dmChannels) openOnce(ctx context.Context, userID string) (string, error) {
	body, err := json.Marshal(struct {
		RecipientID string `json:"recipient_id"`
	}{RecipientID: userID})
	if err != nil {
		return "", fmt.Errorf("discord open dm: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL+dmChannelsPath, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("discord open dm: %w", err)
	}
	req.Header.Set("Authorization", "Bot "+d.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", botUserAgent)
	resp, err := d.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("discord open dm: %w", err)
	}
	channelID, err := readDMChannel(resp)
	return channelID, errors.Join(err, resp.Body.Close())
}

func readDMChannel(resp *http.Response) (string, error) {
	switch {
	case resp.StatusCode == http.StatusForbidden:
		return "", errDMClosed
	case resp.StatusCode == http.StatusTooManyRequests:
		return "", dmRateLimitError{retryAfter: retryAfterOf(resp)}
	case resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices:
		return "", fmt.Errorf("%w: http %d", errDMOpen, resp.StatusCode)
	}
	var channel struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, dmResponseMaxLen)).Decode(&channel); err != nil {
		return "", fmt.Errorf("discord open dm: %w", err)
	}
	if channel.ID == "" {
		return "", errDMNoChannel
	}
	return channel.ID, nil
}

func retryAfterOf(resp *http.Response) time.Duration {
	seconds, err := strconv.ParseFloat(resp.Header.Get("Retry-After"), 64)
	if err != nil || math.IsNaN(seconds) || seconds < 0 {
		return dmRetryUnknown
	}
	return time.Duration(min(seconds, dmRetryCeiling) * float64(time.Second))
}

func sleepContext(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (g *Gateway) dmUser(ctx context.Context, input command.Input) (contracts.Result, error) {
	userID := input.Args["user"]
	if err := g.authorizeDM(ctx, userID); err != nil {
		return contracts.Result{}, err
	}
	release, err := g.admitDM(ctx, userID)
	if err != nil {
		return contracts.Result{}, err
	}
	if g.dms == nil {
		release()
		return contracts.Result{}, errDMNoOpener
	}
	channelID, err := g.dms.OpenDM(ctx, userID)
	if err != nil {
		release()
		return contracts.Result{}, g.dmOpenFailure(err)
	}
	sent, err := g.Post(ctx, contracts.Conversation{ID: channelID}, input.Args["text"])
	if err != nil {
		if sent == "" {
			release()
		}
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.dm_sent", map[string]any{idArg: string(sent)})), nil
}

func (g *Gateway) admitDM(ctx context.Context, userID string) (func(), error) {
	session, isSession := strings.CutPrefix(contracts.PrincipalFrom(ctx), sessionPrincipal)
	if !isSession {
		return func() {}, nil
	}
	if g.sinks == nil {
		return nil, errDMCapUnwired
	}
	budget, err := g.sinks.turns.reserveDM(session, userID)
	switch {
	case err == nil:
		return func() { g.sinks.turns.releaseDM(session, userID, budget) }, nil
	case errors.Is(err, errDMRecipientLimit):
		return nil, contracts.AccessRefused(g.msgs.say("discord.dm.recipient_limit", nil))
	case errors.Is(err, errDMTurnLimit):
		return nil, contracts.AccessRefused(g.msgs.say("discord.dm.turn_limit", map[string]any{"Limit": dmTurnLimit}))
	}
	return nil, err
}

func (g *Gateway) dmOpenFailure(err error) error {
	switch {
	case errors.Is(err, errDMClosed):
		return contracts.AccessRefused(g.msgs.say("discord.dm.closed", nil))
	case errors.Is(err, errDMRateLimited):
		return fmt.Errorf("%w: %s", errDMRateLimited, g.msgs.say("discord.dm.rate_limited", nil))
	}
	return err
}

func (g *Gateway) authorizeDM(ctx context.Context, userID string) error {
	principal := contracts.PrincipalFrom(ctx)
	if principal == operatorPrincipal {
		if userID == "" {
			return fmt.Errorf("%w: %s", errDMNoUser, g.msgs.say("discord.dm.no_user", nil))
		}
		return nil
	}
	session, isSession := strings.CutPrefix(principal, sessionPrincipal)
	if !isSession || session == "" || userID == "" {
		return g.refuseDM()
	}
	if g.mayReceiveDM(session, userID) {
		return nil
	}
	return g.refuseDM()
}

func (g *Gateway) mayReceiveDM(session, userID string) bool {
	if g.slash == nil || g.slash.binds == nil {
		return false
	}
	return g.slash.binds.Opener(session, g.incarnationOf(session)) == userID || g.slash.binds.Participant(session, userID)
}

func (g *Gateway) refuseDM() error {
	return contracts.AccessRefused(g.msgs.say("discord.dm.refused", nil))
}

func (g *Gateway) incarnationOf(session string) string {
	if session == "" || g.slash == nil || g.slash.ctrl == nil {
		return ""
	}
	sessions := g.slash.ctrl.Sessions()
	for index := range sessions {
		if sessions[index].Name == session {
			return sessions[index].Incarnation
		}
	}
	return ""
}

func (g *Gateway) sessionNameOf(incarnation string) string {
	if incarnation == "" || g.slash == nil || g.slash.ctrl == nil {
		return ""
	}
	return g.incarnations.nameOf(incarnation, g.slash.ctrl.Sessions)
}

func (g *Gateway) silenceTurn(ctx context.Context, _ command.Input) (contracts.Result, error) {
	session, isSession := strings.CutPrefix(contracts.PrincipalFrom(ctx), sessionPrincipal)
	if !isSession || session == "" {
		return contracts.Result{}, contracts.AccessRefused(g.msgs.say("discord.turn.quiet_refused", nil))
	}
	if g.sinks == nil {
		return contracts.Result{}, errQuietUnwired
	}
	if !g.sinks.turns.silence(session) {
		return contracts.Result{}, contracts.AccessRefused(g.msgs.say("discord.turn.quiet_refused", nil))
	}
	return contracts.DataResult(g.msgs.say("discord.result.turn_quiet", nil)), nil
}
