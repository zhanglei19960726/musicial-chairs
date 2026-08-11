package logic

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/app/user-rpc/internal/svc"
	"musical-chairs/rpc/pb"

	"github.com/google/uuid"
)

type UserLogic struct {
	svc *svc.ServiceContext
}

func NewUserLogic(svcCtx *svc.ServiceContext) *UserLogic {
	return &UserLogic{svc: svcCtx}
}

func (l *UserLogic) Login(req protocol.LoginReq) (*protocol.LoginRsp, error) {
	if req.Username == "" || req.Password == "" {
		return nil, fmt.Errorf("username/password required")
	}
	rec, err := redisstore.GetAccount(l.svc.Redis, req.Username)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		pid := uuid.NewString()
		rec = &pb.AccountRecord{PlayerId: pid, Password: req.Password}
		if err := redisstore.SetAccount(l.svc.Redis, req.Username, rec); err != nil {
			return nil, err
		}
		token, err := l.issueToken(pid)
		if err != nil {
			return nil, err
		}
		return &protocol.LoginRsp{Token: token, PlayerID: pid, HasCharacter: false}, nil
	}
	if rec.Password != req.Password {
		return nil, fmt.Errorf("invalid credentials")
	}
	token, err := l.issueToken(rec.PlayerId)
	if err != nil {
		return nil, err
	}
	char, _ := l.GetCharacter(rec.PlayerId)
	rsp := &protocol.LoginRsp{Token: token, PlayerID: rec.PlayerId, HasCharacter: char != nil}
	if char != nil {
		rsp.Nickname = char.Nickname
		rsp.Avatar = char.Avatar
	}
	return rsp, nil
}

func (l *UserLogic) issueToken(playerID string) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	if err := redisstore.SetToken(l.svc.Redis, token, playerID, 86400); err != nil {
		return "", err
	}
	return token, nil
}

func (l *UserLogic) CreateCharacter(playerID string, req protocol.CreateCharReq) (*protocol.Character, error) {
	if playerID == "" {
		return nil, fmt.Errorf("unauthorized")
	}
	if req.Nickname == "" {
		return nil, fmt.Errorf("nickname required")
	}
	if req.Avatar == "" {
		req.Avatar = "avatar1"
	}
	char := protocol.Character{
		PlayerID: playerID,
		Nickname: req.Nickname,
		Avatar:   req.Avatar,
	}
	if err := redisstore.SetCharacter(l.svc.Redis, playerID, char); err != nil {
		return nil, err
	}
	return &char, nil
}

func (l *UserLogic) GetCharacter(playerID string) (*protocol.Character, error) {
	return redisstore.GetCharacter(l.svc.Redis, playerID)
}

func (l *UserLogic) ResolveToken(token string) (string, error) {
	pid, err := redisstore.GetTokenPlayerID(l.svc.Redis, token)
	if err != nil {
		return "", err
	}
	if pid == "" {
		return "", fmt.Errorf("invalid token")
	}
	return pid, nil
}

func (l *UserLogic) RevokeToken(token string) error {
	return redisstore.DelToken(l.svc.Redis, token)
}
