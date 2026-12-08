package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/medals"
	"github.com/dsek-lth/web/apps/api/internal/semesters"
)

type semesterInput struct {
	Semester string `query:"semester" doc:"VT (spring) or HT (fall) and a year, e.g. \"VT 2026\". Defaults to the current semester."`
}

func parseSemesterParam(raw string) (semesters.Semester, error) {
	if raw == "" {
		return semesters.FromDate(time.Now()), nil
	}
	return semesters.Parse(raw)
}

func registerMedalRoutes(api huma.API, service *medals.Service) {
	tags := []string{"Medals"}

	huma.Register(api, huma.Operation{
		OperationID: "list-member-medals",
		Method:      http.MethodGet,
		Path:        "/members/{studentId}/medals",
		Tags:        tags,
		Summary:     "List a member's medals",
		Description: "Every medal the member had earned by the end of last semester.",
	}, func(ctx context.Context, input *StudentIDPath) (*struct{ Body []medals.MemberMedal }, error) {
		items, err := service.MemberMedals(ctx, input.StudentID, semesters.FromDate(time.Now())-1)
		if err != nil {
			return nil, humaServiceError(err)
		}
		return &struct{ Body []medals.MemberMedal }{Body: items}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-medal-recipients",
		Method:      http.MethodGet,
		Path:        "/medals",
		Tags:        tags,
		Summary:     "List medal recipients",
		Description: "Who earned which medal after the given semester, from VT 1982 to the current one. Signed-in members only.",
	}, func(ctx context.Context, input *semesterInput) (*struct{ Body []medals.MedalRecipients }, error) {
		recipients, err := medalRecipients(ctx, service.MedalRecipients, input.Semester)
		if err != nil {
			return nil, err
		}
		return &struct{ Body []medals.MedalRecipients }{Body: recipients}, nil
	})

	// Proxied by SvelteKit's /medals/download-csv.
	huma.Register(api, huma.Operation{
		OperationID: "get-medal-recipients-csv",
		Method:      http.MethodGet,
		Path:        "/medals.csv",
		Tags:        tags,
		Summary:     "Medal recipients as CSV",
		Description: "The same list as GET /medals, one row per member and medal: Namn,StilID,Medalj. Needs medals:manage.",
		Responses:   rawResponses("text/csv", "A CSV file."),
	}, func(ctx context.Context, input *semesterInput) (*rawOutput, error) {
		recipients, err := medalRecipients(ctx, service.ExportMedalRecipients, input.Semester)
		if err != nil {
			return nil, err
		}
		var builder strings.Builder
		builder.WriteString("Namn,StilID,Medalj\n")
		for _, rec := range recipients {
			for _, m := range rec.Recipients {
				name := strings.ReplaceAll(
					fmt.Sprintf("%s %s", derefOr(m.FirstName, ""), derefOr(m.LastName, "")),
					",", "",
				)
				fmt.Fprintf(&builder, "%s,%s,%s\n", name, derefOr(m.StudentID, ""), rec.Medal)
			}
		}
		semester, _ := parseSemesterParam(input.Semester)
		filename := strings.ReplaceAll(semesters.String(semester), " ", "-")
		return &rawOutput{
			ContentType:        "text/csv",
			ContentDisposition: fmt.Sprintf("attachment; filename=medals-%s.csv", filename),
			Body:               []byte(builder.String()),
		}, nil
	})
}

func medalRecipients(
	ctx context.Context,
	list func(context.Context, semesters.Semester) ([]medals.MedalRecipients, error),
	rawSemester string,
) ([]medals.MedalRecipients, error) {
	semester, err := parseSemesterParam(rawSemester)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	recipients, err := list(ctx, semester)
	if err != nil {
		return nil, humaServiceError(err)
	}
	return recipients, nil
}

func derefOr(s *string, fallback string) string {
	if s == nil {
		return fallback
	}
	return *s
}
