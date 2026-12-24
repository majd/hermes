package profile

import _ "embed"

//go:generate go run ../profilegen/cmd -output ./data

//go:embed data/generatedMetadata.zst
var generatedMetadata []byte

//go:embed data/generatedPages.zst
var generatedPages []byte

//go:embed data/generatedPlugin.zst
var generatedPlugin []byte
