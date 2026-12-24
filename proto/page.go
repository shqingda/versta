package proto

// PageAsk has the window do something in the page an agent looks at. Each
// session has one of its own, apart from the user's tabs.
type PageAsk struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	PageStep
}

// PageStep is what an agent asks for, as its tool takes it.
type PageStep struct {
	Action string `json:"action"`           // one of PageActions
	Target string `json:"target,omitempty"` // open: an HTML file of the folder, or an address on this machine
	Ref    int    `json:"ref,omitempty"`    // click, type: the number of what is on the page
	Text   string `json:"text,omitempty"`   // type: the new value; press: the key
	Width  int    `json:"width,omitempty"`  // of the window from now on, in points
	Dark   *bool  `json:"dark,omitempty"`   // the look from now on
}

// What PageStep.Action may be.
const (
	PageOpen       = "open"
	PageRead       = "read"
	PageClick      = "click"
	PageType       = "type"
	PagePress      = "press"
	PageScreenshot = "screenshot"
)

// PageActions are the actions there are.
func PageActions() []string {
	return []string{PageOpen, PageRead, PageClick, PageType, PagePress, PageScreenshot}
}

// PageAnswer says what came of a PageAsk.
type PageAnswer struct {
	ID    string `json:"id"`
	Text  string `json:"text,omitempty"`
	Image []byte `json:"image,omitempty"` // JPEG
	Error string `json:"error,omitempty"`
}
