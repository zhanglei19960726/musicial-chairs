package handler

import (
	"net/http"

	"github.com/zeromicro/go-zero/rest/httpx"
	"musical-chairs/app/gateway-api/internal/logic"
	"musical-chairs/app/gateway-api/internal/svc"
	"musical-chairs/app/gateway-api/internal/types"
)

func CreateCharacterHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.CreateCharReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}
		l := logic.NewCreateCharacterLogic(r.Context(), svcCtx).WithToken(r.Header.Get("Authorization"))
		resp, err := l.CreateCharacter(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
