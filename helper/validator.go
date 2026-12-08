package helper

import (
	"reflect"

	"github.com/go-playground/validator/v10"
)

// init register custom validator tag "quota" (range 1..10).
// Dipakai DTO UpdateQuotaRequest (MD §10). `validate` berasal dari helper/request.go
// (package-scope). Jika gagal, field VALIDATION_FAILED (422) dikembalikan.
//
// Tag range dibatasi 1..10 sesuai const service.MaxQuota = 10 (MD §9).
// Nilai di luar jangkauan → validator gagal → helper.NewValidationError (422).
func init() {
	_ = validate.RegisterValidation("quota", validateQuotaTag)
}

// validateQuotaTag menerima int atau *int. Pointer nil → gagal (ditangkap juga
// oleh `required` pada tag DTO).
func validateQuotaTag(fl validator.FieldLevel) bool {
	field := fl.Field()
	if field.Kind() == reflect.Ptr {
		if field.IsNil() {
			return false
		}
		field = field.Elem()
	}
	switch field.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v := field.Int()
		return v >= 1 && v <= 10
	}
	return false
}
