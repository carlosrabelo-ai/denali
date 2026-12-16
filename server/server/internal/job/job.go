// Package job describes one document waiting in a print queue.
package job

// Win32 JOB_STATUS bits used by the hold policy.
const (
	// StatusPaused means the spooler will not send the job to the printer.
	StatusPaused uint32 = 0x00000001
	// StatusSpooling means the client is still writing the document.
	StatusSpooling uint32 = 0x00000008
)

// Win32 JOB_CONTROL commands for SetJob.
const (
	// ControlPause holds a job.
	ControlPause uint32 = 1
	// ControlResume lets a paused job print.
	ControlResume uint32 = 2
	// ControlCancel removes a job that has not started printing.
	ControlCancel uint32 = 3
	// ControlDelete removes a job even when it is already paused or printing.
	ControlDelete uint32 = 5
)

// Job is one document waiting in a print queue.
type Job struct {
	// ID is the spooler job identifier.
	ID uint32
	// Printer is the virtual queue that holds this job.
	Printer string
	// User is the account that submitted the document.
	User string
	// Machine is the computer that submitted the document.
	Machine string
	// Document is the name shown by the spooler.
	Document string
	// TotalPages is the page count reported by the spooler. It stays zero while the job is still spooling.
	TotalPages uint32
	// PagesPrinted is how many pages have already been sent to the printer.
	PagesPrinted uint32
	// Status is the raw JOB_STATUS bit field.
	Status uint32
}

// Paused reports whether the spooler has the job on hold.
func (j Job) Paused() bool {
	return j.Status&StatusPaused != 0
}

// Spooling reports whether the client is still sending the document.
func (j Job) Spooling() bool {
	return j.Status&StatusSpooling != 0
}
