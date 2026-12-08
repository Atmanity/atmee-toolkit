// Package revisionapi is the client of an avatar's change history (its
// revisions and restores), generated from the Avatar API spec copy in
// ../avatarapi; never edit it by hand.
package revisionapi

//go:generate go tool oapi-codegen -config config.yaml ../avatarapi/openapi.yaml

// The spec's restore description has a blank line inside a list, which gofmt
// rewrites in a doc comment; format the output so `make check` passes it.
//go:generate gofmt -w revisionapi.gen.go
