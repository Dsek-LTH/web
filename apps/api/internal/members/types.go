package members

import "github.com/dsek-lth/web/apps/api/internal/apitypes"

type Mandate = apitypes.Mandate

// MemberProfile is a member's whole profile, for the directory and the
// profile page; apitypes.Member is the short form other responses use.
type MemberProfile struct {
	ID                  string             `json:"id"`
	StudentID           *string            `json:"studentId,omitempty"`
	FirstName           *string            `json:"firstName,omitempty"`
	Nickname            *string            `json:"nickname,omitempty"        doc:"Only for signed-in members."`
	LastName            *string            `json:"lastName,omitempty"`
	PicturePath         *string            `json:"picturePath,omitempty"     doc:"Public URL of the profile picture."`
	ClassProgramme      *string            `json:"classProgramme,omitempty"  doc:"Programme code, e.g. D or C."`
	ClassYear           *int32             `json:"classYear,omitempty"       doc:"Year the member started."`
	Visible             bool               `json:"visible"`
	FoodPreference      *string            `json:"foodPreference,omitempty"  doc:"Free text, e.g. allergies. Only for the member themselves or core:member:update."`
	Bio                 *string            `json:"bio,omitempty"             doc:"HTML, sanitized on save."`
	GraduationYear      *int32             `json:"graduationYear,omitempty"`
	Language            *apitypes.Language `json:"language,omitempty"        doc:"Preferred UI language."`
	Email               *string            `json:"email,omitempty"           doc:"Only for the member themselves, or with member:see_email."`
	BirthDate           *string            `json:"birthDate,omitempty"       doc:"YYYY-MM-DD. Only for the member themselves, or with member:user."`
	BirthdayToday       bool               `json:"birthdayToday"             doc:"Whether it's the member's birthday today (Swedish time). False when birthDate is hidden."`
	CanSendBirthdayWish bool               `json:"canSendBirthdayWish"       doc:"Whether the caller may send the member a birthday wish now (POST /members/{studentId}/birthday-wish): core:member:ping, not themselves, on the member's birthday. Only on GET /members/{studentId}."`
	NollningGroupID     *string            `json:"nollningGroupId,omitempty" doc:"The phadder group the member is a nolla in. Only for the member themselves or nollning:phaddrar:groups:manage."`
	Mandates            []Mandate          `json:"mandates,omitempty"        doc:"Every mandate the member has held, each with its position and committee. Only on GET /members/{studentId}."`
	NollaIn             *MemberNollaGroup  `json:"nollaIn,omitempty"         doc:"The phadder group the member was a nolla in, in any season. Only on GET /members/{studentId}."`
}

// MemberNollaGroup is the phadder group a member was a nolla in.
type MemberNollaGroup struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	ImageURL *string `json:"imageUrl,omitempty"`
	Year     int32   `json:"year"               doc:"The year of the group's nollning season."`
}

// ProfileInput is PUT /members/{studentId}'s body; it replaces every
// field.
type ProfileInput struct {
	FirstName      string             `json:"firstName"`
	LastName       string             `json:"lastName"`
	Nickname       *string            `json:"nickname,omitempty"       doc:"Only for signed-in members."`
	ClassProgramme *string            `json:"classProgramme,omitempty"`
	ClassYear      *int32             `json:"classYear,omitempty"`
	GraduationYear *int32             `json:"graduationYear,omitempty"`
	Language       *apitypes.Language `json:"language,omitempty"`
	Bio            *string            `json:"bio,omitempty"            doc:"HTML, sanitized on save."`
	BirthDate      *string            `json:"birthDate,omitempty"      doc:"YYYY-MM-DD. Omit to clear it."`
}

// FoodPreferenceInput replaces a member's food preference.
type FoodPreferenceInput struct {
	FoodPreference *string `json:"foodPreference,omitempty" doc:"Free text. Omit to clear it."`
}

// LanguageInput sets a member's UI language.
type LanguageInput struct {
	Language apitypes.Language `json:"language"`
}

// MemberPicture is where a newly uploaded profile picture is.
type MemberPicture struct {
	PicturePath string `json:"picturePath" doc:"Public URL of the new picture."`
}
