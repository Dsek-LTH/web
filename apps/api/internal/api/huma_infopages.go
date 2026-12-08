package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/infopages"
)

type SectionPageSlug struct {
	Slug string `path:"slug" doc:"The page's slug or one of its aliases, e.g. for-foretag."`
}

type sectionPageOutput struct {
	Body infopages.InfoSectionPage
}

// registerInfoPageRoutes serves the section-based pages at /info/{slug}.
// The older /info-pages/{slug} are named markdown documents.
func registerInfoPageRoutes(api huma.API, service *infopages.Service) {
	tags := []string{"Info pages"}

	huma.Register(api, huma.Operation{
		OperationID: "get-section-page",
		Method:      http.MethodGet,
		Path:        "/pages/{slug}",
		Tags:        tags,
		Summary:     "Get a page",
		Description: "A section-based page with its sections in order, found by its slug or an alias. Public.",
	}, func(ctx context.Context, input *SectionPageSlug) (*sectionPageOutput, error) {
		page, err := service.Get(ctx, input.Slug)
		if err != nil {
			return nil, humaServiceError(err)
		}
		return &sectionPageOutput{Body: *page}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-section-page",
		Method:        http.MethodPost,
		Path:          "/pages",
		Tags:          tags,
		Summary:       "Create a page",
		Description:   "Starts with an empty hero. Needs info:page:create; the creator is granted info:page:<slug>:update for it. 409 if the slug is taken.",
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, input *struct {
		Body infopages.InfoSectionPageCreateInput
	},
	) (*sectionPageOutput, error) {
		page, err := service.Create(ctx, input.Body)
		if err != nil {
			return nil, humaServiceError(err)
		}
		return &sectionPageOutput{Body: *page}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "replace-section-page",
		Method:      http.MethodPut,
		Path:        "/pages/{slug}",
		Tags:        tags,
		Summary:     "Replace a page",
		Description: "The title, aliases and every section at once. 409 if the page was saved since the given " +
			"version, or an alias is another page's. Needs info:page:update, or info:page:<slug>:update for this page.",
	}, func(ctx context.Context, input *struct {
		SectionPageSlug
		Body infopages.InfoSectionPageInput
	},
	) (*sectionPageOutput, error) {
		page, err := service.Replace(ctx, input.Slug, input.Body)
		if err != nil {
			return nil, humaServiceError(err)
		}
		return &sectionPageOutput{Body: *page}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-section-page",
		Method:        http.MethodDelete,
		Path:          "/pages/{slug}",
		Tags:          tags,
		Summary:       "Delete a page",
		Description:   "With its sections. Needs info:page:delete.",
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, input *SectionPageSlug) (*struct{}, error) {
		if err := service.Delete(ctx, input.Slug); err != nil {
			return nil, humaServiceError(err)
		}
		return nil, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "upload-section-page-image",
		Method:      http.MethodPost,
		Path:        "/pages/{slug}/images",
		Tags:        tags,
		Summary:     "Upload an image for a page",
		Description: "A JPEG, PNG, WebP or GIF of at most 15 MB, turned upright, scaled down to at most 1920 pixels " +
			"wide and stored in the files bucket. Needs the same as saving the page.",
		DefaultStatus: http.StatusCreated,
		MaxBodyBytes:  infopages.MaxImageSize + multipartSlack,
	}, func(ctx context.Context, input *struct {
		SectionPageSlug
		RawBody huma.MultipartFormFiles[struct {
			File huma.FormFile `form:"file" required:"true" doc:"The image."`
		}]
	},
	) (*struct{ Body UploadedImage }, error) {
		url, err := service.UploadImage(ctx, input.Slug, input.RawBody.Data().File)
		if err != nil {
			return nil, humaServiceError(err)
		}
		return &struct{ Body UploadedImage }{Body: UploadedImage{URL: url}}, nil
	})
}
