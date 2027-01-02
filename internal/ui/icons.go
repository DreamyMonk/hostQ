package ui

import "html/template"

// Icon returns the small line icon with this name, from Lucide. They are part of
// the program, so no page needs another server.
func Icon(name string) template.HTML {
	if brandIcons[name] != "" { // a real product keeps its own logo
		return brandSVG(name, "18")
	}
	if svg, ok := lucideIcons[name]; ok {
		return template.HTML(svg)
	}
	return template.HTML(lucideIcons["circle"])
}

// ToolIcon draws a 24x24 two-tone icon in the current text colour. Shapes with
// class "o" are the lighter tone and "k" is cut out in the card colour.
func ToolIcon(name string) template.HTML {
	if brandIcons[name] != "" {
		return brandSVG(name, "30")
	}
	return template.HTML(`<svg class="tico" viewBox="0 0 24 24" width="34" height="34" fill="currentColor" aria-hidden="true">` + toolIcons[name] + `</svg>`)
}

// IsBrand tells whether there is a logo of this product.
func IsBrand(name string) bool { return brandIcons[name] != "" }

// HasIcon and HasToolIcon tell whether Icon and ToolIcon know the name.
func HasIcon(name string) bool     { return lucideIcons[name] != "" || IsBrand(name) }
func HasToolIcon(name string) bool { return toolIcons[name] != "" || IsBrand(name) }

var toolIcons = map[string]string{
	"files":     `<path class="o" d="M3 6.5A1.5 1.5 0 0 1 4.5 5h4.6l2 2.2h8.4A1.5 1.5 0 0 1 21 8.7V13H3z"/><path d="M2.2 10.5h19.6l-1.5 8.2a1.5 1.5 0 0 1-1.5 1.3H5.2a1.5 1.5 0 0 1-1.5-1.3z"/>`,
	"database":  `<path class="o" d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6z"/><ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 10.4V13c0 1.7 3.6 3 8 3s8-1.3 8-3v-2.6c0 1.7-3.6 3-8 3s-8-1.3-8-3z"/>`,
	"ssl":       `<path class="o l" d="M7.6 11V7.8a4.4 4.4 0 0 1 8.8 0V11"/><rect x="4" y="10.5" width="16" height="11" rx="2"/><path class="k" d="M12 14v3.6"/>`,
	"backup":    `<rect class="o" x="2.5" y="3" width="19" height="6" rx="1.5"/><path d="M4 10.3h16V19a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/><path class="k" d="M12 12.6v5M9.6 15.4l2.4 2.4 2.4-2.4"/>`,
	"domains":   `<circle class="o" cx="12" cy="12" r="10"/><path class="l" d="M2.6 12h18.8M12 2.4c5 5.6 5 13.6 0 19.2M12 2.4c-5 5.6-5 13.6 0 19.2"/>`,
	"cache":     `<circle class="o" cx="12" cy="12" r="10"/><path d="M13.4 3.6 6.4 13.4h4.5l-.9 7 7.4-10.2h-4.7z"/>`,
	"doctor":    `<rect class="o" x="2.5" y="3.5" width="19" height="17" rx="2.5"/><path class="l" d="M2.8 12.2h4.6l2.2-5 4 10 2.3-5h5.3"/>`,
	"alerts":    `<rect class="o" x="2.5" y="4.5" width="19" height="15" rx="2.5"/><path class="l" d="m4.5 8 7.5 5.4L19.5 8"/>`,
	"adverts":   `<path class="o" d="M9.5 7.2 20 2.8v16.4L9.5 14.8z"/><path d="M4.6 7.2h4.9v7.6H4.6A2.6 2.6 0 0 1 2 12.2V9.8a2.6 2.6 0 0 1 2.6-2.6zM5.4 16.2h3.4l1 4.6a.9.9 0 0 1-.9 1.1H7.4a.9.9 0 0 1-.9-.7z"/>`,
	"usage":     `<rect class="o" x="2.5" y="3" width="19" height="18" rx="2"/><path class="l" d="M5.8 15.4 10 10.6l3.4 3.2 4.8-5.6"/>`,
	"logs":      `<path class="o" d="M4.5 3.8A1.8 1.8 0 0 1 6.3 2h8.2l5 5v13.2a1.8 1.8 0 0 1-1.8 1.8H6.3a1.8 1.8 0 0 1-1.8-1.8z"/><path d="M14.5 2l5 5h-3.6a1.4 1.4 0 0 1-1.4-1.4z"/><path class="l" d="M8 11.5h8M8 15h8M8 18.4h4.6" style="stroke-width:1.7"/>`,
	"analytics": `<rect class="o" x="3" y="12" width="4.8" height="9" rx="1"/><rect x="9.6" y="7.5" width="4.8" height="13.5" rx="1"/><rect class="o" x="16.2" y="3" width="4.8" height="18" rx="1"/>`,
	"scan":      `<path class="o" d="M12 1.8 3.8 4.9v6.4c0 6 5.2 9.6 8.2 10.9 3-1.3 8.2-4.9 8.2-10.9V4.9z"/><path class="l" d="M8.2 12.2l2.7 2.7 5-5.4"/>`,
}

// Lucide-licensed SVG paths (ISC). 18x18, stroke=currentColor, strokeWidth=2.
var lucideIcons = map[string]string{
	"layout":     svg(`<rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 9h18"/><path d="M9 21V9"/>`),
	"globe":      svg(`<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>`),
	"folder":     svg(`<path d="M4 5a2 2 0 0 1 2-2h4l2 3h6a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/>`),
	"folderOpen": svg(`<path d="M3 7a2 2 0 0 1 2-2h4l2 3h8a2 2 0 0 1 2 2v1H5a2 2 0 0 0-2 2z"/><path d="M3 13l1.5 6a1 1 0 0 0 1 .8h13a1 1 0 0 0 1-.8L21 13z"/>`),
	"file":       svg(`<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/>`),
	"database":   svg(`<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v6c0 1.7 4 3 9 3s9-1.3 9-3V5"/><path d="M3 11v6c0 1.7 4 3 9 3s9-1.3 9-3v-6"/>`),
	"shield":     svg(`<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>`),
	"cpu":        svg(`<rect x="4" y="4" width="16" height="16" rx="2"/><rect x="9" y="9" width="6" height="6"/><path d="M9 1v3M15 1v3M9 20v3M15 20v3M1 9h3M1 15h3M20 9h3M20 15h3"/>`),
	"clock":      svg(`<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>`),
	"settings":   svg(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9c.36.16.65.46.81.79.16.33.21.7.13 1.06"/>`),
	"server":     svg(`<rect x="2" y="3" width="20" height="8" rx="2"/><rect x="2" y="13" width="20" height="8" rx="2"/><path d="M6 7h.01M6 17h.01"/>`),
	"archive":    svg(`<rect x="2" y="3" width="20" height="5" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`),
	"users":      svg(`<path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M23 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/>`),
	"logout":     svg(`<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="M16 17l5-5-5-5"/><path d="M21 12H9"/>`),
	"plus":       svg(`<path d="M12 5v14M5 12h14"/>`),
	"trash":      svg(`<polyline points="3 6 5 6 21 6"/><path d="M19 6l-2 14a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2L5 6"/><path d="M10 11v6M14 11v6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/>`),
	"edit":       svg(`<path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 1 1 3 3L7 19l-4 1 1-4z"/>`),
	"bell":       svg(`<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>`),
	"copy":       svg(`<rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`),
	"move":       svg(`<path d="M5 9l-3 3 3 3M9 5l3-3 3 3M15 19l-3 3-3-3M19 9l3 3-3 3M2 12h20M12 2v20"/>`),
	"download":   svg(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><path d="M12 15V3"/>`),
	"branch":     svg(`<line x1="6" y1="3" x2="6" y2="15"/><circle cx="18" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M18 9a9 9 0 0 1-9 9"/>`),
	"upload":     svg(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><path d="M12 3v12"/>`),
	"refresh":    svg(`<polyline points="23 4 23 10 17 10"/><polyline points="1 20 1 14 7 14"/><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15"/>`),
	"check":      svg(`<polyline points="20 6 9 17 4 12"/>`),
	"x":          svg(`<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>`),
	"chevronUp":  svg(`<polyline points="18 15 12 9 6 15"/>`),
	"chevron":    svg(`<polyline points="9 18 15 12 9 6"/>`),
	"home":       svg(`<path d="M3 9l9-7 9 7v11a2 2 0 0 1-2 2h-4v-7h-6v7H5a2 2 0 0 1-2-2z"/>`),
	"key":        svg(`<path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.778 7.778 5.5 5.5 0 0 1 7.777-7.777zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4"/>`),
	"info":       svg(`<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>`),
	"alert":      svg(`<path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><path d="M12 9v4M12 17h.01"/>`),
	"power":      svg(`<path d="M18.36 6.64a9 9 0 1 1-12.73 0"/><line x1="12" y1="2" x2="12" y2="12"/>`),
	"play":       svg(`<polygon points="5 3 19 12 5 21 5 3"/>`),
	"stop":       svg(`<rect x="6" y="6" width="12" height="12" rx="1"/>`),
	"terminal":   svg(`<polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/>`),
	"mail":       svg(`<rect x="2" y="4" width="20" height="16" rx="2"/><path d="m22 7-10 6L2 7"/>`),
	"box":        svg(`<path d="M21 16V8l-9-5-9 5v8l9 5z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/>`),
	"hardDrive":  svg(`<line x1="22" y1="12" x2="2" y2="12"/><path d="M5.45 5.11L2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><line x1="6" y1="16" x2="6.01" y2="16"/>`),
	"doctor":     svg(`<path d="M11 2v2"/><path d="M5 2v2"/><path d="M5 3H4a2 2 0 0 0-2 2v4a6 6 0 0 0 12 0V5a2 2 0 0 0-2-2h-1"/><path d="M8 15a6 6 0 0 0 12 0v-3"/><circle cx="20" cy="10" r="2"/>`),
	"activity":   svg(`<polyline points="22 12 18 12 15 21 9 3 6 12 2 12"/>`),
	"circle":     svg(`<circle cx="12" cy="12" r="9"/>`),
	"code":       svg(`<polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/>`),
	"layers":     svg(`<polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/>`),
	"search":     svg(`<circle cx="11" cy="11" r="8"/><path d="M21 21l-4.35-4.35"/>`),
	"external":   svg(`<path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><polyline points="15 3 21 3 21 9"/><line x1="10" y1="14" x2="21" y2="3"/>`),
	"lock":       svg(`<rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>`),
	"bar":        svg(`<path d="M12 20V10M18 20V4M6 20v-4"/>`),
	"sliders":    svg(`<path d="M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6"/>`),
	"moon":       svg(`<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>`),
	"menu":       svg(`<path d="M4 6h16M4 12h16M4 18h16"/>`),
	"more":       svg(`<circle cx="12" cy="5" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="12" cy="19" r="1"/>`),
	"collapse":   svg(`<path d="M11 17l-5-5 5-5M18 17l-5-5 5-5"/>`),
}

func svg(inner string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + inner + `</svg>`
}
