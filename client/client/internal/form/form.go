// Package form displays native connect, status, notice, and alert dialogs.
package form

const (
	// ActionStation is returned by ShowStatus when the user asks to open the release station.
	ActionStation = "station"
	// ActionLeave is returned by ShowStatus when the user signs out from the tray status dialog.
	ActionLeave = "leave"
)

// Values holds workstation connection credentials entered in Show.
type Values struct {
	Server   string
	User     string
	Password string
}

// Fields configures the labels and initial values for the workstation sign-in dialog.
type Fields struct {
	Title    string
	Text     string
	Server   string
	User     string
	Password string
	OK       string
	Cancel   string
	Values   Values
}

// Line describes one recent print row shown inside Status.
type Line struct {
	When     string
	Document string
	Printer  string
	Pages    string
}

// Status configures the localized text and print history shown in ShowStatus.
type Status struct {
	Title       string
	Text        string
	Online      string
	User        string
	PagesLabel  string
	Pages       string
	LimitLabel  string
	Limit       string
	PrintsLabel string
	Empty       string
	Prints      []Line
	Station     string
	Leave       string
	Close       string
}

// Show displays a native sign-in form and reports submitted values and confirmation state.
func Show(f Fields) (Values, bool, error) {
	return show(f)
}

// ShowStatus displays the current session status dialog and returns the selected action.
func ShowStatus(s Status) (string, error) {
	return showStatus(s)
}

// Alert displays an error or warning message box to the user.
func Alert(title, text string) error {
	return alert(title, text)
}

// Notice displays an informational message box with a custom confirmation button label.
func Notice(title, text, ok string) error {
	return notice(title, text, ok)
}
