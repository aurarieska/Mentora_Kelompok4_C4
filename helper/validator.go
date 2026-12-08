package helper

import (
	"reflect"

	"github.com/go-playground/validator/v10"
)

func init() {
	// Registrasi default agar unit test paket tetap berjalan;
	// main.go memanggil RegisterIntRange("quota", 1, service.MaxQuota) secara eksplisit.
	_ = RegisterIntRange("quota", 1, 10)
}

// RegisterIntRange mendaftarkan validator custom bertipe int/*int dengan batas [min, max].
func RegisterIntRange(tag string, min, max int) error {
	return validate.RegisterValidation(tag, func(fl validator.FieldLevel) bool {
		field := fl.Field()
		if field.Kind() == reflect.Ptr {
			if field.IsNil() {
				return false
			}
			field = field.Elem()
		}
		switch field.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			v := int(field.Int())
			return v >= min && v <= max
		default:
			return false
		}
	})
}
