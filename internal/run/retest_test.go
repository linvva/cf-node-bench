package run

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/linvva/cf-node-bench/internal/model"
)

func TestRetestNodeMeasuresTCPHTTPSAndBandwidth(t *testing.T) {
	candidate := model.Candidate{IP: "192.0.2.1", Port: 443, Country: "JP"}
	engine, settings := cancellationFixture(false, nil)
	settings.AllowedCountries = []string{"US"}
	var stages []string
	result, err := engine.RetestNode(t.Context(), settings, candidate, func(stage string) { stages = append(stages, stage) })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stages, []string{StageTCP, StageHTTPS, StageBandwidth}) ||
		result.Candidate != candidate || result.TCP.P95MS != 10 || result.HTTPS.P95MS != 20 || result.Bandwidth.Mbps != 100 {
		t.Fatalf("stages=%v result=%+v", stages, result)
	}
}

func TestRetestNodeResolvesH3DomainAgainAndChecksAllEndpoints(t *testing.T) {
	candidate := model.Candidate{AddressType: model.AddressDomain, Host: "pool.test", Port: 443}
	engine, settings, resolver, quic, http3, bandwidth := h3Fixture(nil)
	result, err := engine.RetestNode(t.Context(), settings, candidate, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Endpoints) != 2 || result.Mode != model.ModeH3 || result.Bandwidth.Mbps != 50 || result.ResolvedAt.IsZero() {
		t.Fatalf("incorrect H3 result: %+v", result)
	}
	for _, calls := range []map[string]int{quic.calls, http3.calls, bandwidth.calls} {
		if len(calls) != 2 || calls["192.0.2.1:443"] != 1 || calls["192.0.2.2:443"] != 1 {
			t.Fatalf("each endpoint should be measured once at each stage: %v", calls)
		}
	}

	resolver.records[candidate.Host] = []string{"192.0.2.3"}
	bandwidth.failures["192.0.2.3:443"] = true
	_, err = engine.RetestNode(t.Context(), settings, candidate, nil)
	var failure *NodeRetestFailure
	if !errors.As(err, &failure) || failure.Stage != StageBandwidth || failure.Failures[model.FailureDownload] != 1 ||
		resolver.calls[candidate.Host] != 2 || bandwidth.calls["192.0.2.3:443"] != 1 {
		t.Fatalf("retest should report failed bandwidth on the new address: err=%v, details=%+v", err, failure)
	}
}

func TestRetestNodeStopsAfterConnectionFailureOrCancellation(t *testing.T) {
	candidate := model.Candidate{IP: "192.0.2.1", Port: 443}
	engine, settings := cancellationFixture(false, nil)
	engine.Dependencies.TCP = timeoutTCP{}
	var stages []string
	_, err := engine.RetestNode(t.Context(), settings, candidate, func(stage string) { stages = append(stages, stage) })
	var failure *NodeRetestFailure
	if !errors.As(err, &failure) || failure.Stage != StageTCP || !slices.Equal(stages, []string{StageTCP}) {
		t.Fatalf("failed connection should stop before HTTPS: stages=%v err=%v", stages, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	_, err = engine.RetestNode(ctx, settings, candidate, func(string) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context cancellation", err)
	}
}
