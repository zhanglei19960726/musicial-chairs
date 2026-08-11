package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	ccmd "musical-chairs/pkg/cmd"
	"musical-chairs/pkg/protocol"
	"musical-chairs/pkg/rank"
	"musical-chairs/pkg/redisstore"
	"musical-chairs/app/gateway-api/internal/logic"
	"musical-chairs/app/gateway-api/internal/svc"
	"musical-chairs/rpc/pb"

	"github.com/zeromicro/go-zero/rest"
)

func RegisterHandlers(server *rest.Server, ctx *svc.ServiceContext) {
	server.AddRoutes([]rest.Route{
		{Method: http.MethodPost, Path: "/api/v1/login", Handler: loginHandler(ctx)},
		{Method: http.MethodPost, Path: "/api/v1/logout", Handler: logoutHandler(ctx)},
		{Method: http.MethodPost, Path: "/api/v1/character", Handler: createCharHandler(ctx)},
		{Method: http.MethodGet, Path: "/api/v1/leaderboard", Handler: leaderboardHandler(ctx)},
		{Method: http.MethodPost, Path: "/api/v1/dispatch", Handler: dispatchHandler(ctx)},
		{Method: http.MethodGet, Path: "/ws", Handler: ctx.Hub.ServeWS},
		{Method: http.MethodGet, Path: "/healthz", Handler: func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}},
	})
}

func loginHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req protocol.LoginReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]any{"code": 400, "msg": "bad request"})
			return
		}
		raw, _ := json.Marshal(req)
		rsp, err := ctx.Clients.User.DispatchJSON(r.Context(), &pb.DispatchJSONReq{
			Cmd: pb.CMD_LOGIN_REQ, DataJson: raw,
		})
		if err != nil {
			writeJSON(w, 500, map[string]any{"code": 500, "msg": err.Error()})
			return
		}
		var data any
		_ = json.Unmarshal(rsp.DataJson, &data)
		writeJSON(w, httpStatus(rsp.Code), map[string]any{
			"cmd": int32(rsp.Cmd), "code": rsp.Code, "msg": rsp.Msg, "data": data,
		})
	}
}

func logoutHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logic.NewLogoutLogic(r.Context(), ctx).WithToken(r.Header.Get("Authorization"))
		resp, err := l.Logout()
		if err != nil {
			writeJSON(w, 500, map[string]any{"code": 500, "msg": err.Error()})
			return
		}
		writeJSON(w, httpStatus(resp.Code), map[string]any{
			"code": resp.Code, "msg": resp.Msg, "data": resp.Data,
		})
	}
}

func leaderboardHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		typ := r.URL.Query().Get("type")
		if typ == "" {
			typ = rank.TypeGrabs
		}
		limit := logic.ParseLeaderboardLimit(r.URL.Query().Get("limit"))
		pid := playerFromAuth(ctx, r)
		l := logic.NewLeaderboardLogic(r.Context(), ctx)
		board, err := l.Get(typ, limit, pid)
		if err != nil {
			writeJSON(w, 400, map[string]any{"code": 400, "msg": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"code": 0, "msg": "ok", "data": board})
	}
}

func createCharHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pid := playerFromAuth(ctx, r)
		if pid == "" {
			writeJSON(w, 401, map[string]any{"code": 401, "msg": "unauthorized"})
			return
		}
		var req protocol.CreateCharReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]any{"code": 400, "msg": "bad request"})
			return
		}
		raw, _ := json.Marshal(req)
		rsp, err := ctx.Clients.User.DispatchJSON(r.Context(), &pb.DispatchJSONReq{
			Cmd: pb.CMD_CREATE_CHAR_REQ, DataJson: raw, PlayerId: pid,
		})
		if err != nil {
			writeJSON(w, 500, map[string]any{"code": 500, "msg": err.Error()})
			return
		}
		var data any
		_ = json.Unmarshal(rsp.DataJson, &data)
		writeJSON(w, httpStatus(rsp.Code), map[string]any{
			"cmd": int32(rsp.Cmd), "code": rsp.Code, "msg": rsp.Msg, "data": data,
		})
	}
}

func dispatchHandler(ctx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, 400, map[string]any{"code": 400, "msg": "bad body"})
			return
		}
		var env protocol.Envelope
		if err := json.Unmarshal(body, &env); err != nil {
			writeJSON(w, 400, map[string]any{"code": 400, "msg": "bad envelope"})
			return
		}
		pid := playerFromAuth(ctx, r)
		svcName := ""
		for _, route := range ctx.Config.CmdRoutes {
			if env.Cmd >= route.Min && env.Cmd <= route.Max {
				svcName = route.Service
				break
			}
		}
		if svcName == "" {
			svcName = ccmd.ServiceFor(env.Cmd)
		}
		rsp, err := ctx.Clients.Dispatch(r.Context(), svcName, &pb.DispatchJSONReq{
			Cmd: pb.CMD(env.Cmd), Seq: env.Seq, DataJson: env.Data, PlayerId: pid,
		})
		if err != nil {
			writeJSON(w, 500, map[string]any{"code": 500, "msg": err.Error()})
			return
		}
		var data any
		_ = json.Unmarshal(rsp.DataJson, &data)
		writeJSON(w, httpStatus(rsp.Code), map[string]any{
			"cmd": int32(rsp.Cmd), "seq": rsp.Seq, "code": rsp.Code, "msg": rsp.Msg, "data": data,
		})
	}
}

func playerFromAuth(ctx *svc.ServiceContext, r *http.Request) string {
	h := r.Header.Get("Authorization")
	token := strings.TrimPrefix(h, "Bearer ")
	if token == "" || token == h {
		token = r.URL.Query().Get("token")
	}
	if token == "" {
		return ""
	}
	pid, err := redisstore.GetTokenPlayerID(ctx.Redis, token)
	if err != nil {
		return ""
	}
	return pid
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func httpStatus(code int32) int {
	if code == 0 {
		return 200
	}
	if code == 401 {
		return 401
	}
	if code == 404 {
		return 404
	}
	return 400
}
