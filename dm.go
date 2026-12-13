package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	dmChannelsPath    = "/users/@me/channels"
	sessionPrincipal  = "session:"
	operatorPrincipal = "local"
	dmResponseMaxLen  = 64 << 10
)

var (
	errDMOpen      = errors.New("discord open dm")
	errDMNoChannel = errors.New("discord open dm: the channel has no id")
	errDMNoOpener  = errors.New("discord user dm: no direct message opener is wired")
	errDMNoConv    = errors.New("discord turn quiet: the session has no conversation")
)

type dmOpener interface {
	OpenDM(ctx context.Context, userID string) (string, error)
}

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
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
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

func (g *Gateway) dmUser(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	userID := input.Args["user"]
	if err := g.authorizeDM(ctx, userID); err != nil {
		return contracts.Result{}, err
	}
	if g.dms == nil {
		return contracts.Result{}, errDMNoOpener
	}
	channelID, err := g.dms.OpenDM(ctx, userID)
	if err != nil {
		return contracts.Result{}, err
	}
	sent, err := g.Post(ctx, contracts.Conversation{ID: channelID}, input.Args["text"])
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(g.msgs.say("discord.result.dm_sent", map[string]any{idArg: string(sent)})), nil
}

func (g *Gateway) authorizeDM(ctx context.Context, userID string) error {
	principal := contracts.PrincipalFrom(ctx)
	if principal == operatorPrincipal {
		return nil
	}
	session, isSession := strings.CutPrefix(principal, sessionPrincipal)
	if !isSession || session == "" || userID == "" {
		return g.refuseDM()
	}
	if g.openerOf(session) == userID {
		return nil
	}
	if conv, found := g.conversationOf(session); found {
		if turn := g.turnOf(conv); turn != nil && turn.speaks(userID) {
			return nil
		}
	}
	return g.refuseDM()
}

func (g *Gateway) openerOf(session string) string {
	if g.slash == nil || g.slash.binds == nil {
		return ""
	}
	return g.slash.binds.Opener(session)
}

func (g *Gateway) turnOf(conv string) *turnState {
	if g.sinks == nil {
		return nil
	}
	return &g.sinks.at(conv).turn
}

func (g *Gateway) refuseDM() error {
	return contracts.AccessRefused(g.msgs.say("discord.dm.refused", nil))
}

func (g *Gateway) conversationOf(session string) (string, bool) {
	if g.slash == nil || g.slash.ctrl == nil {
		return "", false
	}
	sessions := g.slash.ctrl.Sessions()
	for index := range sessions {
		if sessions[index].Name == session && sessions[index].ChannelID != "" {
			return sessions[index].ChannelID, true
		}
	}
	return "", false
}

func (g *Gateway) silenceTurn(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	session, isSession := strings.CutPrefix(contracts.PrincipalFrom(ctx), sessionPrincipal)
	if !isSession || session == "" {
		return contracts.Result{}, g.refuseDM()
	}
	conv, found := g.conversationOf(session)
	turn := g.turnOf(conv)
	if !found || turn == nil {
		return contracts.Result{}, errDMNoConv
	}
	turn.silence()
	return contracts.DataResult(g.msgs.say("discord.result.turn_quiet", nil)), nil
}
