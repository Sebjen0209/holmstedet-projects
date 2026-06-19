package types

// DiagramNode is a single box in the architecture diagram. Accent is one of
// "cyan" | "violet" | "orange" | "pink" (drives the box colour on the frontend).
type DiagramNode struct {
	Label  string `json:"label"`
	Sub    string `json:"sub,omitempty"`
	Accent string `json:"accent,omitempty"`
}

// DiagramLayer is a horizontal band (e.g. "Edge", "Services", "Data").
type DiagramLayer struct {
	Label string        `json:"label"`
	Nodes []DiagramNode `json:"nodes,omitempty"`
}

type Diagram struct {
	Caption string         `json:"caption,omitempty"`
	Layers  []DiagramLayer `json:"layers,omitempty"`
}

type Highlight struct {
	K string `json:"k"`
	V string `json:"v"`
}

type Decision struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type Link struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}

// CaseStudy is the optional rich "deep dive" content shown on a project's
// detail page. It mirrors the CaseStudy interface on the frontend; everything
// is optional so a project can have as much or as little write-up as you want.
type CaseStudy struct {
	Role       string      `json:"role,omitempty"`
	Year       string      `json:"year,omitempty"`
	Summary    string      `json:"summary,omitempty"`
	Overview   []string    `json:"overview,omitempty"`
	Diagram    *Diagram    `json:"diagram,omitempty"`
	Highlights []Highlight `json:"highlights,omitempty"`
	Decisions  []Decision  `json:"decisions,omitempty"`
	Stack      []string    `json:"stack,omitempty"`
	Links      []Link      `json:"links,omitempty"`
}

type Project struct {
	ProjectID   string     `json:"projectID"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Repo        string     `json:"repo"`
	CaseStudy   *CaseStudy `json:"caseStudy,omitempty"`
}

type RegisterProject struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Repo        string     `json:"repo"`
	CaseStudy   *CaseStudy `json:"caseStudy,omitempty"`
}
