package rank

import (
	"fmt"

	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/pkg/redisx"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

const (
	TypeGrabs = "grabs"
	TypeWins  = "wins"
)

type Entry struct {
	Rank     int    `json:"rank"`
	PlayerID string `json:"player_id"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
	Score    int64  `json:"score"`
}

type Board struct {
	Type    string  `json:"type"`
	Entries []Entry `json:"entries"`
	MyRank  int     `json:"my_rank,omitempty"`
	MyScore int64  `json:"my_score,omitempty"`
}

func keyFor(typ string) (string, error) {
	switch typ {
	case TypeGrabs:
		return redisx.KeyRankGrabs, nil
	case TypeWins:
		return redisx.KeyRankWins, nil
	default:
		return "", fmt.Errorf("invalid leaderboard type")
	}
}

func IncrGrab(rdb *redis.Redis, playerID string) error {
	if rdb == nil || playerID == "" {
		return nil
	}
	_, err := rdb.Zincrby(redisx.KeyRankGrabs, 1, playerID)
	return err
}

func IncrWin(rdb *redis.Redis, playerID string) error {
	if rdb == nil || playerID == "" {
		return nil
	}
	_, err := rdb.Zincrby(redisx.KeyRankWins, 1, playerID)
	return err
}

func GetBoard(rdb *redis.Redis, typ string, limit int, viewerID string) (*Board, error) {
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	key, err := keyFor(typ)
	if err != nil {
		return nil, err
	}
	pairs, err := rdb.ZRevRangeWithScores(key, 0, int64(limit-1))
	if err != nil {
		return nil, err
	}
	board := &Board{Type: typ, Entries: make([]Entry, 0, len(pairs))}
	for i, p := range pairs {
		char := loadCharacter(rdb, p.Key)
		board.Entries = append(board.Entries, Entry{
			Rank:     i + 1,
			PlayerID: p.Key,
			Nickname: char.Nickname,
			Avatar:   char.Avatar,
			Score:    p.Score,
		})
	}
	if viewerID != "" {
		if score, ok, err := redisx.ZScoreInt(rdb, key, viewerID); err == nil && ok {
			board.MyScore = score
			if rev, err := rdb.Zrevrank(key, viewerID); err == nil {
				board.MyRank = int(rev) + 1
			}
		}
	}
	return board, nil
}

func loadCharacter(rdb *redis.Redis, playerID string) protocol.Character {
	char, err := redisstore.GetCharacter(rdb, playerID)
	if err != nil || char == nil {
		return protocol.Character{PlayerID: playerID, Nickname: "玩家", Avatar: "avatar1"}
	}
	if char.Nickname == "" {
		char.Nickname = "玩家"
	}
	if char.Avatar == "" {
		char.Avatar = "avatar1"
	}
	return *char
}
