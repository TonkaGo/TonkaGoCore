package form

import "embed"

// Assets holds forms.js and forms.css, served by the host under
// AssetBase + ".js" / ".css".
//
//go:embed assets/forms.js assets/forms.css
var Assets embed.FS
