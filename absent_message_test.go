package discord

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Herrscherd/dctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

type deleteOutcomes struct {
	*fakeClient

	outcomes map[string]error
}

func (d deleteOutcomes) DeleteMessage(_ context.Context, _, messageID string) error {
	return d.outcomes[messageID]
}

func gatewayDeleting(outcomes map[string]error) *Gateway {
	return NewGateway(deleteOutcomes{fakeClient: &fakeClient{}, outcomes: outcomes}, testRun(), testMessages(), testLog())
}

func answeringDiscord(status int, body string) *dctl.Client {
	return dctl.New("token", "c1", dctl.WithHTTPClient(&http.Client{Transport: answersWith(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}))
}

type answersWith func(*http.Request) (*http.Response, error)

func (f answersWith) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAWithdrawalOfAnAbsentPostReportsItAsAbsent(t *testing.T) {
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "c1"}
	g := gatewayDeleting(map[string]error{"p1": gateway.ErrMessageAbsent, "p2": gateway.ErrMessageAbsent})
	err := g.WithdrawForOperator(context.Background(), conv, "p1"+operatorPartSeparator+"p2")
	if !errors.Is(err, gateway.ErrMessageAbsent) {
		t.Fatalf("WithdrawForOperator = %v, want ErrMessageAbsent when every part is already gone", err)
	}
}

func TestAWithdrawalWithPartsRemovedAndGoneIsNotAbsent(t *testing.T) {
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "c1"}
	g := gatewayDeleting(map[string]error{"p1": gateway.ErrMessageAbsent, "p2": nil})
	if err := g.WithdrawForOperator(context.Background(), conv, "p1"+operatorPartSeparator+"p2"); err != nil {
		t.Fatalf("WithdrawForOperator = %v, want nil when the other part was removed", err)
	}
}

func TestAPartThatCannotBeDeletedKeepsTheWithdrawalFailed(t *testing.T) {
	refused := errors.New("discord 403: missing access")
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "c1"}
	g := gatewayDeleting(map[string]error{"p1": gateway.ErrMessageAbsent, "p2": refused})
	err := g.WithdrawForOperator(context.Background(), conv, "p1"+operatorPartSeparator+"p2")
	if !errors.Is(err, refused) {
		t.Fatalf("WithdrawForOperator = %v, want the refusal of p2", err)
	}
	if errors.Is(err, gateway.ErrMessageAbsent) {
		t.Fatalf("WithdrawForOperator = %v, a refused part must not read as absent", err)
	}
}

func TestDiscordUnknownMessageIsMappedToAbsent(t *testing.T) {
	gone := discordClient{answeringDiscord(http.StatusNotFound, `{"message": "Unknown Message", "code": 10008}`)}
	if err := gone.DeleteMessage(context.Background(), "c1", "m1"); !errors.Is(err, gateway.ErrMessageAbsent) {
		t.Fatalf("DeleteMessage on an unknown message = %v, want ErrMessageAbsent", err)
	}
}

func TestDiscordRefusalOtherThanUnknownMessageIsNotAbsent(t *testing.T) {
	refused := discordClient{answeringDiscord(http.StatusForbidden, `{"message": "Missing Permissions", "code": 50013}`)}
	err := refused.DeleteMessage(context.Background(), "c1", "m1")
	if err == nil {
		t.Fatal("DeleteMessage on a refusal = nil, want the refusal")
	}
	if errors.Is(err, gateway.ErrMessageAbsent) {
		t.Fatalf("DeleteMessage = %v, a refusal other than 10008 must not read as absent", err)
	}
}
