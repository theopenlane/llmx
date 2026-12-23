package modelarmor

import "errors"

var (
	// ErrTemplateInvalid is returned when the template is not a full resource name
	ErrTemplateInvalid = errors.New("modelarmor: template must be projects/<project>/locations/<location>/templates/<template>")
	// ErrSanitizeFailed is returned when the sanitize request itself failed
	ErrSanitizeFailed = errors.New("modelarmor: sanitize request failed")
	// ErrScreenIncomplete is returned when Model Armor's run failed or no blocking filter ran, so the part is not screened
	ErrScreenIncomplete = errors.New("modelarmor: screening did not complete")
)
