package controller

import (
	"errors"
	"net/http"

	"goyave.dev/goyave/v5"
	"goyave.dev/goyave/v5/util/typeutil"

	"nuitdelinfo/backend/internal/service"
)

type base struct {
	goyave.Component
	Svc *service.Service
}

func renderError(response *goyave.Response, err error) {
	var se *service.Error
	if !errors.As(err, &se) {
		response.Error(err)
		return
	}
	code := http.StatusInternalServerError
	switch se.Kind {
	case service.KindNotFound:
		code = http.StatusNotFound
	case service.KindConflict:
		code = http.StatusConflict
	case service.KindInvalid:
		code = http.StatusUnprocessableEntity
	}
	body := map[string]any{"error": se.Message}
	if se.Details != nil {
		body["details"] = se.Details
	}
	response.JSON(code, body)
}

func bind[T any](request *goyave.Request) T {
	if request.Data == nil {
		var zero T
		return zero
	}
	return typeutil.MustConvert[T](request.Data)
}
