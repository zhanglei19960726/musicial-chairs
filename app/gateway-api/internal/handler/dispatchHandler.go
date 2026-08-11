package handler

import (
	"encoding/json"
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	"musical-chairs/pkg/protocol"
	"musical-chairs/app/gateway-api/internal/logic"
	"musical-chairs/app/gateway-api/internal/svc"
)

func DispatchHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var env protocol.Envelope
		if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		l := logic.NewDispatchLogic(r.Context(), svcCtx).WithToken(r.Header.Get("Authorization"))
		resp, err := l.Dispatch(&env)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
