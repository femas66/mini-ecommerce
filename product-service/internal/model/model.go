package model

import "github.com/femas66/mini-ecommerce/pkg/response"

// WebResponse aliases the shared response.WebResponse envelope.
type WebResponse[T any] = response.WebResponse[T]

// PageResponse aliases the shared response.PageResponse envelope.
type PageResponse[T any] = response.PageResponse[T]

// PageMetadata aliases the shared response.PageMetadata struct.
type PageMetadata = response.PageMetadata
