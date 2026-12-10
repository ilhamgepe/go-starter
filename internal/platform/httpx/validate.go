package httpx

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/go-playground/validator/v10/non-standard/validators"
	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/errs"
)

// validate is shared: validator.Validate is safe for concurrent use and caches
// struct metadata, so it must be built once.
var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	// Report errors under the JSON name (author_id), the same key the client
	// sent and the same key errs.ValidationError uses everywhere else.
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		if name == "" {
			name, _, _ = strings.Cut(f.Tag.Get("query"), ",")
		}
		return name
	})
	// notblank is not baked in: it rejects whitespace-only strings, which the
	// service would otherwise trim to empty after validation has passed.
	if err := v.RegisterValidation("notblank", validators.NotBlank); err != nil {
		panic(err) // fixed tag name and function: only a programming error
	}
	return v
}

// BindValid binds the request like c.Bind and then checks the `validate` tags
// of dst. It is for cheap shape rules only (required, length, format); rules
// that need business knowledge or I/O stay in the service.
//
// Tag failures come back as *errs.ValidationError, the same type the services
// return, so the client sees one error shape whichever layer rejected the input.
func BindValid(c *echo.Context, dst any) error {
	if err := c.Bind(dst); err != nil {
		return err
	}
	return Validate(dst)
}

// Validate checks the `validate` tags of s. See BindValid.
func Validate(s any) error {
	err := validate.Struct(s)
	if err == nil {
		return nil
	}
	verrs, ok := errors.AsType[validator.ValidationErrors](err)
	if !ok {
		// Not a client problem (bad tag, non-struct argument): a programming error.
		return fmt.Errorf("httpx.Validate: %w", err)
	}

	var v errs.ValidationError
	for _, fe := range verrs {
		field := fieldKey(fe)
		if v.Has(field) { // at most one message per field
			continue
		}
		v.Add(field, message(fe))
	}
	return v.Err()
}

// fieldKey is the path of the failing field as the client sent it, without
// the root struct name: "items[0].name" rather than "createRequest.items[0].name".
// Using the full path keeps nested and dive-d fields apart, where fe.Field()
// alone would collapse every item's "name" into one key.
func fieldKey(fe validator.FieldError) string {
	if _, path, ok := strings.Cut(fe.Namespace(), "."); ok && path != "" {
		return path
	}
	return fe.Field()
}

// message maps a failed tag to the project's message style: a lowercase phrase
// without the field name. What a size means depends on the kind of value:
// characters for strings, items for collections, the value itself for numbers.
func message(fe validator.FieldError) string {
	p := fe.Param()
	size := func(text, items, num string) string {
		switch fe.Kind() {
		case reflect.String:
			return fmt.Sprintf(text, p)
		case reflect.Slice, reflect.Array, reflect.Map:
			return fmt.Sprintf(items, p)
		default:
			return fmt.Sprintf(num, p)
		}
	}

	switch fe.Tag() {
	case "required", "notblank", "required_with", "required_with_all",
		"required_without", "required_without_all", "required_if", "required_unless":
		return "is required"

	// Size and range.
	case "min", "gte":
		return size("must be at least %s characters", "must have at least %s items", "must be at least %s")
	case "max", "lte":
		return size("must be at most %s characters", "must have at most %s items", "must be at most %s")
	case "len":
		return size("must be exactly %s characters", "must have exactly %s items", "must be exactly %s")
	case "gt":
		if p == "0" && fe.Kind() != reflect.String && fe.Kind() != reflect.Slice && fe.Kind() != reflect.Map {
			return "must be positive"
		}
		return size("must be longer than %s characters", "must have more than %s items", "must be greater than %s")
	case "lt":
		if p == "0" && fe.Kind() != reflect.String && fe.Kind() != reflect.Slice && fe.Kind() != reflect.Map {
			return "must be negative"
		}
		return size("must be shorter than %s characters", "must have fewer than %s items", "must be less than %s")
	case "eq":
		return fmt.Sprintf("must be %s", p)
	case "ne":
		return fmt.Sprintf("must not be %s", p)
	case "oneof":
		return "must be one of: " + strings.ReplaceAll(p, " ", ", ")
	case "unique":
		return "must not contain duplicates"

	// Comparison with another field.
	case "eqfield", "eqcsfield":
		return "must match " + otherField(p)
	case "nefield", "necsfield":
		return "must differ from " + otherField(p)
	case "gtfield", "gtcsfield":
		return "must be greater than " + otherField(p)
	case "gtefield", "gtecsfield":
		return "must be at least " + otherField(p)
	case "ltfield", "ltcsfield":
		return "must be less than " + otherField(p)
	case "ltefield", "ltecsfield":
		return "must be at most " + otherField(p)

	// Formats.
	case "email":
		return "must be a valid email address"
	case "url", "http_url", "uri":
		return "must be a valid URL"
	case "uuid", "uuid3", "uuid4", "uuid5", "uuid_rfc4122":
		return "must be a valid UUID"
	case "ip", "ipv4", "ipv6":
		return "must be a valid IP address"
	case "hostname", "hostname_rfc1123", "fqdn":
		return "must be a valid hostname"
	case "e164":
		return "must be a valid phone number in E.164 format"
	case "datetime":
		return "must be a valid date or time in the format " + p
	case "json":
		return "must be valid JSON"
	case "base64", "base64url":
		return "must be valid base64"
	case "hexadecimal":
		return "must be hexadecimal"
	case "alpha":
		return "must contain only letters"
	case "alphanum":
		return "must contain only letters and digits"
	case "numeric", "number":
		return "must be a number"
	case "lowercase":
		return "must be lowercase"
	case "uppercase":
		return "must be uppercase"
	case "ascii", "printascii":
		return "must contain only ASCII characters"
	case "contains":
		return fmt.Sprintf("must contain %q", p)
	case "excludes":
		return fmt.Sprintf("must not contain %q", p)
	case "startswith":
		return fmt.Sprintf("must start with %q", p)
	case "endswith":
		return fmt.Sprintf("must end with %q", p)

	default:
		return "is invalid"
	}
}

// otherField turns a tag parameter (a Go field name) into a name for the
// message. The client-facing JSON name is not available from the parameter, so
// the lowercased Go name is the best approximation.
func otherField(param string) string { return strings.ToLower(param) }
