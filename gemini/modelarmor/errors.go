package modelarmor

import "errors"

var (
	// ErrTemplateInvalid is returned when the template is not a full resource name
	ErrTemplateInvalid = errors.New("modelarmor: template must be projects/<project>/locations/<location>/templates/<template>")
	// ErrSanitizeFailed is returned when the sanitize request itself failed
	ErrSanitizeFailed = errors.New("modelarmor: sanitize request failed")
	// ErrScreenIncomplete is returned when Model Armor did not report a successful run of every filter, so the part is not screened
	ErrScreenIncomplete = errors.New("modelarmor: screening did not complete")
)
