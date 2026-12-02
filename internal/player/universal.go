package player

import (
	"errors"
	"mygo-music/internal/music"
	"mygo-music/internal/vlc"
	"time"
)

func (p *Player) Universal() vlc.Engine { return p.universal }
func (p *Player) loadUniversal(gen int, t music.Track, src music.Source, at, skipped, dir int, from time.Duration) {
	go func() {
		info, err := src.Stream(t.ID, "")
		p.post(func() {
			if gen != p.gen {
				return
			}
			p.loading = false
			if err == nil && (info == nil || info.URL == "") {
				err = errors.New("source returned no media URL")
			}
			if err != nil {
				p.loadFailed(t.Source, err, at, skipped, dir)
				return
			}
			engine, err := vlc.New()
			if err == nil {
				err = engine.Open(info.URL, info.Headers, p.pending, p.universalHardware)
			}
			if err != nil {
				if engine != nil {
					engine.Close()
				}
				p.loadFailed(t.Source, err, at, skipped, dir)
				return
			}
			p.universal, p.info = engine, info
			engine.Volume(p.volume)
			engine.Play(p.playing)
			if p.pending != from {
				engine.Seek(p.pending)
			}
			p.record()
			p.sync()
			p.pollUniversal(engine)
		})
	}()
}
func (p *Player) pollUniversal(engine vlc.Engine) {
	time.AfterFunc(200*time.Millisecond, func() {
		p.post(func() {
			if p.universal != engine {
				return
			}
			switch engine.State() {
			case 7:
				p.err = "libVLC could not decode this media"
				p.playing = false
				p.sync()
				return
			case 6:
				if p.repeat == RepeatOne {
					engine.Seek(0)
					engine.Play(p.playing)
				} else {
					p.ended()
					return
				}
			}
			p.sync()
			p.pollUniversal(engine)
		})
	})
}

func (p *Player) SetUniversalHardware(enabled bool) {
	p.universalHardware = enabled
	if p.universal != nil {
		position, intent := p.Position(), p.Playing()
		p.loadSkipping(p.at, 0, stay, intent, position)
	}
}
