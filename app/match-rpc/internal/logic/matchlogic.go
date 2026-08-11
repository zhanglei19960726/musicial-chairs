package logic

import (
	"fmt"

	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/app/match-rpc/internal/svc"
)

type MatchLogic struct {
	svc *svc.ServiceContext
}

func NewMatchLogic(s *svc.ServiceContext) *MatchLogic {
	return &MatchLogic{svc: s}
}

func (l *MatchLogic) StartMatch(playerID string) error {
	if playerID == "" {
		return fmt.Errorf("unauthorized")
	}
	char, err := redisstore.GetCharacter(l.svc.Redis, playerID)
	if err != nil {
		return err
	}
	if char == nil {
		return fmt.Errorf("create character first")
	}
	return l.svc.Matcher.Enqueue(protocol.PlayerInfo{
		PlayerID: char.PlayerID,
		Nickname: char.Nickname,
		Avatar:   char.Avatar,
		IsBot:    false,
	})
}

func (l *MatchLogic) CancelMatch(playerID string) error {
	if playerID == "" {
		return fmt.Errorf("unauthorized")
	}
	char, err := redisstore.GetCharacter(l.svc.Redis, playerID)
	if err != nil {
		return err
	}
	if char == nil {
		return l.svc.Matcher.Cancel(protocol.PlayerInfo{PlayerID: playerID})
	}
	return l.svc.Matcher.Cancel(protocol.PlayerInfo{
		PlayerID: char.PlayerID,
		Nickname: char.Nickname,
		Avatar:   char.Avatar,
		IsBot:    false,
	})
}
