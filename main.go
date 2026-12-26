// hostq-panel is the hostQ hosting panel: the web panel itself, and the commands
// of `hostq`. The program is in internal/panel, docs/STRUCTURE.md shows the way.
package main

import "github.com/DreamyMonk/hostQ/internal/panel"

func main() { panel.Main(panelVersion) }
