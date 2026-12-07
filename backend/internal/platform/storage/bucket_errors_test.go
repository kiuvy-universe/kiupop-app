package storage

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/oauth2"
)

type failingTokens struct{}

func (failingTokens) Token() (*oauth2.Token, error) { return nil, errors.New("no credentials") }

func TestGCSTokenSizeAndNetworkErrors(t *testing.T) {
	_, g := newFake(t)
	ctx := context.Background()
	name := PrefixImages + "6f1d2c3b-4a59-4e8f-9a0b-1c2d3e4f5a6b.png"
	if err := g.Put(ctx, name, []byte("0123456789"), "image/png"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Get(ctx, name, 4); err == nil {
		t.Fatal("an object over max must be refused")
	}
	noTok := GCS{Bucket: g.Bucket, Tokens: failingTokens{}, Endpoint: g.Endpoint}
	if err := noTok.Put(ctx, name, []byte("a"), "image/png"); err == nil {
		t.Fatal("missing credentials must fail")
	}
	down := GCS{Bucket: g.Bucket, Tokens: g.Tokens, Endpoint: "http://127.0.0.1:1"}
	if _, err := down.Get(ctx, name, 10); err == nil {
		t.Fatal("unreachable get")
	}
	if err := down.Delete(ctx, name); err == nil {
		t.Fatal("unreachable delete")
	}
}
