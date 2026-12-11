package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/pings"
)

func registerPingRoutes(api huma.API, service *pings.Service) {
	huma.Register(api, huma.Operation{
		OperationID:   "ping-member",
		Method:        http.MethodPost,
		Path:          "/members/{studentId}/ping",
		Tags:          []string{"Members"},
		Summary:       "Ping a member",
		Description:   "As the signed-in member. Needs core:member:ping. The pinged member is notified.",
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, input *StudentIDPath) (*struct{}, error) {
		if err := service.Ping(ctx, input.StudentID); err != nil {
			return nil, humaServiceError(err)
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "send-birthday-wish",
		Method:      http.MethodPost,
		Path:        "/members/{studentId}/birthday-wish",
		Tags:        []string{"Members"},
		Summary:     "Wish a member a happy birthday",
		Description: "As the signed-in member. Needs core:member:ping. Only on the member's " +
			"birthday (Swedish time), and not to yourself (422). The member is notified " +
			"under their ping setting, at most once per sender and year: a repeat " +
			"answers sent false and notifies nobody.",
	}, func(ctx context.Context, input *StudentIDPath) (*birthdayWishOutput, error) {
		result, err := service.SendBirthdayWish(ctx, input.StudentID)
		if err != nil {
			return nil, humaServiceError(err)
		}
		return &birthdayWishOutput{Body: *result}, nil
	})
}

type birthdayWishOutput struct {
	Body pings.BirthdayWishResult
}
