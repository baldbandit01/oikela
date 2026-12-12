// Package brand contains the assets required by the controller.
package brand

import "embed"

//go:embed dist/css/tokens.css dist/fonts/outfit.woff2 dist/fonts/dm-sans.woff2 dist/fonts/outfit-OFL.txt dist/fonts/dm-sans-OFL.txt dist/logos/horizontal-color.svg dist/logos/horizontal-dark.svg
var ControllerAssets embed.FS
