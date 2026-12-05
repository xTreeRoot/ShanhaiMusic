package plugin

import (
	"context"
	"errors"
	"strings"
	"testing"

	"mygo-music/internal/cenc"
	"mygo-music/internal/music"
)

func TestCENCAudioOnlyAdvertisedByAnImplementedHost(t *testing.T) {
	p := load(t, `{"id":"cenc-policy","permissions":{"network":["audio.example.test"]}}`, `
 export function account(){return {id:String(host.capabilities.cencAudio===true)}}
 export function stream(){return {url:'https://audio.example.test/owned',type:'m4a',encryption:{scheme:'cenc',key:'00112233445566778899aabbccddeeff'}}}`)
	account, err := p.Account()
	if err != nil || account.ID != "false" {
		t.Fatal("ordinary desktop host falsely advertised preparation", err)
	}
	if _, err := p.Stream("owned", "high"); !errors.Is(err, music.ErrUnsupported) {
		t.Fatal("ordinary host silently ignored encryption", err)
	}
	p.Close() // The capability is snapshotted when a runtime starts.
	var calls int
	p.OnCENCAudio(func(ctx context.Context, input *music.Stream) (*music.Stream, error) {
		calls++
		if input.Encryption == nil || input.Encryption.Scheme != "cenc" {
			t.Fatal("authorization was discarded")
		}
		return &music.Stream{URL: "shanhai-prepared-audio://host-only", Type: "m4a"}, nil
	})
	account, err = p.Account()
	if err != nil || account.ID != "true" {
		t.Fatal("implemented host not advertised", err)
	}
	out, err := p.Stream("owned", "high")
	if err != nil || out.Encryption != nil || out.URL != "shanhai-prepared-audio://host-only" || calls != 1 {
		t.Fatal("host did not consume authorization", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = p.StreamContext(ctx, "owned", "high"); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("canceled request entered plugin preparation", err)
	}
}

func TestCENCRejectsInvalidDeclarationsBeforePreparation(t *testing.T) {
	for name, raw := range map[string]string{
		"unknown-scheme":     `{url:'https://audio.example.test/a',type:'m4a',encryption:{scheme:'cbcs',key:'00112233445566778899aabbccddeeff'}}`,
		"wrong-type":         `{url:'https://audio.example.test/a',type:'mp3',encryption:{scheme:'cenc',key:'00112233445566778899aabbccddeeff'}}`,
		"wrong-key":          `{url:'https://audio.example.test/a',type:'m4a',encryption:{scheme:'cenc',key:'never-log-this'}}`,
		"plain-http":         `{url:'http://audio.example.test/a',type:'m4a',encryption:{scheme:'cenc',key:'00112233445566778899aabbccddeeff'}}`,
		"credentials":        `{url:'https://user:never-log-this@audio.example.test/a',type:'m4a',encryption:{scheme:'cenc',key:'00112233445566778899aabbccddeeff'}}`,
		"forged-host-handle": `{url:'shanhai-prepared-audio://forged',type:'m4a'}`,
	} {
		t.Run(name, func(t *testing.T) {
			p := load(t, `{"id":"bad-cenc","permissions":{"network":["audio.example.test"]}}`, `export function stream(){return `+raw+`}`)
			called := false
			p.OnCENCAudio(func(context.Context, *music.Stream) (*music.Stream, error) {
				called = true
				return nil, cenc.ErrInvalid
			})
			_, err := p.Stream("owned", "high")
			if err == nil || called || strings.Contains(err.Error(), "never-log-this") {
				t.Fatal("unsafe declaration reached preparation or leaked secret", err)
			}
		})
	}
}
