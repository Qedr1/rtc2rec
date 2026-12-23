package www

import "embed"

//go:embed *.html
//go:embed *.js
//go:embed *.json
//go:embed assets icons favicon.ico webtorrent
var Static embed.FS
