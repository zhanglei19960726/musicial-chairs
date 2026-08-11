package gameconf

import (
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

type GameConfig struct {
	RoomSize          int  `yaml:"room_size" json:"room_size"`
	RoundCountdownSec int  `yaml:"round_countdown_sec" json:"round_countdown_sec"`
	GrabWindowSec     int  `yaml:"grab_window_sec" json:"grab_window_sec"`
	MatchTimeoutSec   int  `yaml:"match_timeout_sec" json:"match_timeout_sec"`
	FillBots          bool `yaml:"fill_bots" json:"fill_bots"`
	BotFillAfterSec   int  `yaml:"bot_fill_after_sec" json:"bot_fill_after_sec"`
	BotJoinIntervalSec int `yaml:"bot_join_interval_sec" json:"bot_join_interval_sec"`
	BotGrabDelayMs    int  `yaml:"bot_grab_delay_ms" json:"bot_grab_delay_ms"`
}

func Default() GameConfig {
	return GameConfig{
		RoomSize:          4,
		RoundCountdownSec: 3,
		GrabWindowSec:     5,
		MatchTimeoutSec:   60,
		FillBots:          true,
		BotFillAfterSec:   5,
		BotJoinIntervalSec: 3,
		BotGrabDelayMs:    800,
	}
}

type Store struct {
	v atomic.Value // GameConfig
}

func NewStore() *Store {
	s := &Store{}
	s.v.Store(Default())
	return s
}

func (s *Store) Get() GameConfig {
	return s.v.Load().(GameConfig)
}

func (s *Store) ApplyYAML(data []byte) error {
	wrap := struct {
		Game GameConfig `yaml:"game"`
	}{Game: Default()}
	if err := yaml.Unmarshal(data, &wrap); err != nil {
		return err
	}
	cfg := wrap.Game
	if cfg.RoomSize < 2 {
		cfg.RoomSize = 2
	}
	if cfg.RoundCountdownSec < 1 {
		cfg.RoundCountdownSec = 1
	}
	if cfg.GrabWindowSec < 1 {
		cfg.GrabWindowSec = 1
	}
	if cfg.BotFillAfterSec < 1 {
		cfg.BotFillAfterSec = 1
	}
	if cfg.BotJoinIntervalSec < 1 {
		cfg.BotJoinIntervalSec = 1
	}
	if cfg.BotGrabDelayMs < 100 {
		cfg.BotGrabDelayMs = 100
	}
	s.v.Store(cfg)
	return nil
}
